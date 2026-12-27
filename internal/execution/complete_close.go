package execution

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"time"

	"github.com/hambosto/chronos/internal/persistence"
)

// ApplyUnhandledClosing fails a closing workflow task with
// UnhandledCommand when a signal buffered during the task
// (section 7.2.6/7.6): the commands are not applied, buffered
// events flush in arrival order, and a fresh task is scheduled
// at attempt+1 with ClosingRetry set (signals arriving during
// the retry are BusyWorkflow until it runs). Runs validate-first
// already done by the caller; the whole transaction completes
// here — events append, mutable state folds, catalog syncs and
// pollers notify.
func (s *Service) ApplyUnhandledClosing(ctx context.Context, txn *Transaction, row *Execution, mutable *MutableState, decoded WorkflowTaskToken, state WorkflowTaskState, now time.Time) error {
	failedData, err := json.Marshal(map[string]any{
		ScheduledEventIDKey:  decoded.ScheduledEventID,
		StartedEventIDKey:    state.StartedEventID,
		AttemptKey:           decoded.Attempt,
		CauseKey:             UnhandledCommandCause,
		FailureKey:           nil,
		IdentityKey:          mutable.Identity,
		"base_run_id":        nil,
		NewRunIDKey:          nil,
		"fork_event_version": nil,
	}, json.Deterministic(true))
	if err != nil {
		return fmt.Errorf("execution: unhandled data: %w", err)
	}
	batch := []Event{{
		NamespaceID: decoded.NamespaceID,
		WorkflowID:  decoded.WorkflowID,
		RunID:       decoded.RunID,
		EventID:     row.NextEventID,
		Type:        EventWorkflowTaskFailed,
		Timestamp:   now,
		Data:        failedData,
	}}
	nextID := row.NextEventID + 1
	historyLen := row.HistoryLength + 1
	historyBytes := row.HistoryBytes + int64(len(failedData))
	for _, entry := range mutable.BufferedEvents {
		data := entry.Data
		if len(data) == 0 {
			data = []byte("null")
		}
		if entry.Type == EventExecutionSignaled {
			var signalData map[string]any
			if jsonErr := json.Unmarshal(data, &signalData); jsonErr == nil {
				if name, nameOK := signalData["name"].(string); nameOK {
					mutable.Signals = append(mutable.Signals, name)
				}
				if reqID, idOK := signalData["request_id"].(string); idOK && reqID != "" {
					mutable.SignalRequestIDs = append(mutable.SignalRequestIDs, reqID)
				}
			}
		}
		batch = append(batch, Event{
			NamespaceID: decoded.NamespaceID,
			WorkflowID:  decoded.WorkflowID,
			RunID:       decoded.RunID,
			EventID:     nextID,
			Type:        entry.Type,
			Timestamp:   now,
			Data:        data,
		})
		nextID++
		historyLen++
		historyBytes += int64(len(data))
	}
	batch = append(batch, Event{
		NamespaceID: decoded.NamespaceID,
		WorkflowID:  decoded.WorkflowID,
		RunID:       decoded.RunID,
		EventID:     nextID,
		Type:        EventWorkflowTaskScheduled,
		Timestamp:   now,
		Data:        []byte(`{}`),
	})
	scheduledID := nextID
	nextID++
	historyLen++
	historyBytes += 2
	if err := txn.WorkflowTasks.InsertQueueTask(ctx, &QueueTask{
		NamespaceID:      decoded.NamespaceID,
		Queue:            row.TaskQueue,
		Kind:             KindWorkflow,
		WorkflowID:       decoded.WorkflowID,
		RunID:            decoded.RunID,
		ScheduledEventID: scheduledID,
		Attempt:          state.Attempt + 1,
		Priority:         DefaultTaskPriority,
		FairnessWeight:   1,
		Vtime:            0,
		VisibleAt:        now,
	}); err != nil {
		return fmt.Errorf("apply unhandled closing: %w", err)
	}
	if err := txn.Observer.RecordQueueEvent(ctx, &QueueEvent{
		NamespaceID: decoded.NamespaceID,
		Queue:       row.TaskQueue,
		Kind:        KindWorkflow,
		Event:       QueueEventAdd,
		At:          now,
	}); err != nil {
		return fmt.Errorf("apply unhandled closing: %w", err)
	}
	if err := txn.Timers.DeleteTimerByScheduledKind(ctx, Key{
		NamespaceID: decoded.NamespaceID,
		WorkflowID:  decoded.WorkflowID,
		RunID:       decoded.RunID,
	}, decoded.ScheduledEventID, TimerWorkflowTaskTimeout); err != nil {
		return fmt.Errorf("apply unhandled closing: %w", err)
	}
	if err := txn.History.AppendEvents(ctx, batch); err != nil {
		return fmt.Errorf("apply unhandled closing: %w", err)
	}
	previousVersion := row.DBVersion
	row.DBVersion++
	row.NextEventID = nextID
	row.HistoryLength = historyLen
	row.HistoryBytes = historyBytes
	mutable.BufferedEvents = nil
	mutable.WorkflowTask = nil
	mutable.ClosingRetry = true
	mutable.CompletedCleanly = false
	mutable.FailedAttempt = state.Attempt
	for i := range batch {
		mutable.AppendEventRef(batch[i].EventID, batch[i].Type)
	}
	encoded, err := mutable.Encode()
	if err != nil {
		return err
	}
	row.MutableState = encoded
	if err := txn.Rows.UpdateExecution(ctx, &Write{
		Row:               row,
		ExpectedDBVersion: previousVersion,
	}); err != nil {
		return fmt.Errorf("apply unhandled closing: %w", err)
	}
	if err := s.SyncCatalog(ctx, txn.Catalog, CatalogKey{
		NamespaceID: decoded.NamespaceID,
		RunID:       decoded.RunID,
	}, historyLen, historyBytes, "", nil); err != nil {
		return err
	}
	if err := txn.History.NotifyTasks(ctx, row.TaskQueue); err != nil {
		return fmt.Errorf("execution: notify tasks: %w", err)
	}
	return nil
}

// ScheduleNextTask appends the next WorkflowTaskScheduled and
// its queue row when the completion owes a fresh task
// (section 7.2): immediately after a non-terminal completion
// that flushed buffered events or emitted commands (DECISIONS
// section 73(4) — a zero-command completion with nothing flushed
// parks idle instead of spinning), or when a buffered query /
// pending update needs a carrier task (section 7.6). A started
// timer blocks the workflow on its future unless a cancel in
// this batch must be delivered (section 7.5). Called inside the
// caller's transaction after commands apply.
func (s *Service) ScheduleNextTask(ctx context.Context, txn *Transaction, row *Execution, mutable *MutableState, decoded WorkflowTaskToken, state WorkflowTaskState, validated *ValidatedCommands, flushedCount, commandCount int, now time.Time, batch []Event, nextID, historyLen, historyBytes int64) (outBatch []Event, outNextID, outHistoryLen, outHistoryBytes int64, err error) {
	terminal := validated.Terminal
	scheduledAny := len(validated.Schedules) > 0 || len(validated.ChildStarts) > 0
	startedTimer := len(validated.Timers) > 0
	canceledTimer := len(validated.TimerCancels) > 0
	// A05 wait-for-cancellation: a RequestCancelActivity carrying
	// WaitForCancellation=true in this batch blocks the next
	// workflow task until the activity acknowledges
	// (ActivityCanceled). ApplyCommands already set CancelRequested
	// on the target record, so the pre-apply snapshot is unobservable
	// here; the wait is keyed on the batch's own cancel command —
	// the acknowledgment arrives as a terminal activity event on a
	// later task, so a wait=true cancel for an activity that is
	// still open (any open activity found by scheduled ID) blocks.
	waitingCancel := false
	for _, attrs := range validated.Cancels {
		if attrs.WaitForCancellation {
			if _, _, found := mutable.ActivityByScheduled(attrs.ScheduledEventID); found {
				waitingCancel = true
			}
		}
	}
	// len(commands) is the pre-split condition (DECISIONS
	// section 73(4)): any command at all — including one whose
	// validated attributes land in no map above (terminal kinds,
	// which are excluded by terminal == "") — reschedules.
	willReschedule := terminal == "" && !scheduledAny && (!startedTimer || canceledTimer) && !waitingCancel &&
		(flushedCount > 0 || commandCount > 0)
	carrier := terminal == "" && !scheduledAny && (mutable.BufferedQuery != nil || len(mutable.PendingUpdates) > 0)
	if !willReschedule && !carrier {
		return batch, nextID, historyLen, historyBytes, nil
	}
	attempt := state.Attempt + 1
	if carrier && !willReschedule {
		attempt = 1
	}
	batch = append(batch, Event{
		NamespaceID: decoded.NamespaceID,
		WorkflowID:  decoded.WorkflowID,
		RunID:       decoded.RunID,
		EventID:     nextID,
		Type:        EventWorkflowTaskScheduled,
		Timestamp:   now,
		Data:        []byte(`{}`),
	})
	scheduledID := nextID
	nextID++
	historyLen++
	historyBytes += 2
	if err := txn.WorkflowTasks.InsertQueueTask(ctx, &QueueTask{
		NamespaceID:      decoded.NamespaceID,
		Queue:            row.TaskQueue,
		Kind:             KindWorkflow,
		WorkflowID:       decoded.WorkflowID,
		RunID:            decoded.RunID,
		ScheduledEventID: scheduledID,
		Attempt:          attempt,
		Priority:         DefaultTaskPriority,
		FairnessWeight:   1,
		Vtime:            0,
		VisibleAt:        now,
	}); err != nil {
		return nil, 0, 0, 0, fmt.Errorf("schedule next task: %w", err)
	}
	if err := txn.Observer.RecordQueueEvent(ctx, &QueueEvent{
		NamespaceID: decoded.NamespaceID,
		Queue:       row.TaskQueue,
		Kind:        KindWorkflow,
		Event:       QueueEventAdd,
		At:          now,
	}); err != nil {
		return nil, 0, 0, 0, fmt.Errorf("schedule next task: %w", err)
	}
	return batch, nextID, historyLen, historyBytes, nil
}

// ResolveAfterComplete performs terminal cleanup for a
// completion that closed the workflow (section 7.6): pending
// queue tasks deleted, current pointer closed when it still
// references this run, and update outcomes queued for
// post-commit delivery — accepted-but-open updates resolve
// AcceptedUpdateCompletedWorkflow, pending-unanswered updates
// resolve not-found. Called inside the caller's transaction
// after the execution row is written; wakes fire after commit
// (DECISIONS section 74).
func (s *Service) ResolveAfterComplete(ctx context.Context, txn *Transaction, row *Execution, mutable *MutableState, decoded WorkflowTaskToken, closeStatus string, wakeIDs *[]string, wakeOutcomes *[]UpdateOutcome) error {
	key := Key{
		NamespaceID: decoded.NamespaceID,
		WorkflowID:  decoded.WorkflowID,
		RunID:       decoded.RunID,
	}
	// Parent close policy (section 7.7): applied synchronously
	// in this parent-close transaction (DECISIONS §92/§93) —
	// open children close per their stored policy before the
	// parent close commits. This run's own parent notification
	// (with its terminal payload) is queued by
	// NotifyParentOnComplete after this step (section 7.7):
	// exactly one notification per close.
	if row != nil {
		if err := s.ApplyParentClose(ctx, txn, row, mutable); err != nil {
			return err
		}
	}
	if err := txn.WorkflowTasks.DeleteQueueTasksForRun(ctx, key); err != nil {
		return fmt.Errorf("resolve after complete: %w", err)
	}
	current, err := txn.Current.LockCurrent(ctx, CurrentKey{
		NamespaceID: decoded.NamespaceID,
		WorkflowID:  decoded.WorkflowID,
	})
	if err != nil && !errors.Is(err, persistence.ErrNoRows) {
		return fmt.Errorf("execution: lock current: %w", err)
	}
	if err == nil && current.RunID == decoded.RunID {
		if err := txn.Current.UpsertCurrent(ctx, &Current{
			NamespaceID: decoded.NamespaceID,
			WorkflowID:  decoded.WorkflowID,
			RunID:       decoded.RunID,
			State:       StateClosed,
			Status:      closeStatus,
		}); err != nil {
			return fmt.Errorf("resolve after complete: %w", err)
		}
	}
	for updateID := range mutable.AcceptedUpdates {
		*wakeIDs = append(*wakeIDs, updateID)
		*wakeOutcomes = append(*wakeOutcomes, UpdateOutcome{
			Stage:       UpdateStageCompleted,
			FailureData: []byte(`{"type":"AcceptedUpdateCompletedWorkflow","message":"workflow closed after update acceptance"}`),
		})
	}
	for _, pending := range mutable.PendingUpdates {
		*wakeIDs = append(*wakeIDs, pending.UpdateID)
		*wakeOutcomes = append(*wakeOutcomes, UpdateOutcome{
			Stage:        UpdateStageRejected,
			RejectReason: fmt.Sprintf("execution: %s", ErrUpdateNotFound),
		})
	}
	return nil
}
