package execution

import (
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/hambosto/chronos/internal/persistence"
	"github.com/hambosto/chronos/internal/settings"
)

// ErrNoWorkflowTask reports a buffered-event append with no
// outstanding workflow task (section 7.2.5 mechanism precondition).
var ErrNoWorkflowTask = errors.New("execution: no outstanding workflow task")

// ErrWorkflowTaskAttemptDropped reports a workflow-task failure on
// attempt > 1 with a cause other than UnhandledCommand: nothing is
// recorded and the task times out instead (section 7.2.6).
var ErrWorkflowTaskAttemptDropped = errors.New("execution: workflow task failure dropped on later attempt")

// ErrInvalidCommand reports a command kind outside the M2.2 core
// set or with invalid attributes (Appendix D.2 Bad* cause family);
// the whole completion aborts before appending.
var ErrInvalidCommand = errors.New("execution: invalid workflow task command")

// CompleteRequest carries one workflow-task completion: a token
// (section 7.2 step 4 / I6), optional expected db_version CAS, and
// ordered commands returning from the worker.
type CompleteRequest struct {
	Token             []byte
	Commands          []Command
	ExpectedDBVersion int64
}

// Command is one worker command in a completion batch (Appendix
// D.1). Kinds outside the M2.2 core set fail the whole completion
// with their Bad* cause before any event is appended.
type Command struct {
	Kind     string
	UpdateID string
	Outcome  string
	Result   jsontext.Value
	Failure  jsontext.Value
}

// CommandResponse is one validated update response held
// for the apply phase (section 7.6).
type CommandResponse struct {
	Outcome string
	Result  jsontext.Value
	Failure jsontext.Value
}

// CompleteWorkflowTask applies one completion atomically (section
// 7.2 step 4 / I4): under the execution lock it checks the token
// identity and db_version (I6), appends WorkflowTaskCompleted,
// flushes buffered events in arrival order (DECISIONS section 65),
// then applies the commands in order. Terminal commands close the
// execution in this transaction; a non-terminal completion
// schedules the next workflow task immediately (I3). Any invalid
// command aborts the whole transaction before events append. The
// per-concern steps are exported Service methods called in this
// transaction, in this order: validate the batch, fail a closing
// task when a signal buffered (ApplyUnhandledClosing), apply
// commands (ApplyCommands), apply update responses
// (ApplyUpdateResponses), fold terminal cleanup into mutable state
// (ResolveAfterComplete), and schedule the next task when due
// (ScheduleNextTask).
func (s *Service) CompleteWorkflowTask(ctx context.Context, req CompleteRequest) error {
	if ctx == nil {
		return persistence.ErrNilContext
	}
	decoded, err := DecodeWorkflowTaskToken(req.Token)
	if err != nil {
		return err
	}
	// Update wakes fire only after the transaction commits
	// (section 7.6): a rolled-back completion must not deliver
	// outcomes for events that never landed, mirroring
	// CompleteQueryTask.
	var wakeIDs []string
	var wakeOutcomes []UpdateOutcome
	err = s.persistence.Transact(ctx, func(ctx context.Context, txn Transaction) error {
		row, err := txn.Rows.LockExecution(ctx, Key{
			NamespaceID: decoded.NamespaceID,
			WorkflowID:  decoded.WorkflowID,
			RunID:       decoded.RunID,
		})
		if err != nil {
			if errors.Is(err, persistence.ErrNoRows) {
				return ErrStaleToken
			}
			return fmt.Errorf("execution: lock execution: %w", err)
		}
		state, err := s.LockedWorkflowTask(&row)
		if err != nil {
			return err
		}
		if state.ScheduledEventID != decoded.ScheduledEventID ||
			state.Attempt != decoded.Attempt || row.DBVersion != state.DBVersion {
			return ErrStaleToken
		}
		if req.ExpectedDBVersion > 0 && req.ExpectedDBVersion != row.DBVersion {
			return ErrStaleToken
		}
		now := txn.Clock.Now()
		mutable, err := DecodeMutableState(row.MutableState)
		if err != nil {
			return err
		}
		// Validate the full command batch before appending any
		// event, so a bad command aborts with no partial history.
		validated, err := s.ValidateCommands(ctx, &txn, decoded.NamespaceID, req.Commands, &mutable)
		if err != nil {
			return err
		}
		terminal := validated.Terminal
		// Signal-while-closing (section 7.2.6/7.6): a signal
		// buffered during a task that closes the workflow
		// fails the task UnhandledCommand instead of applying
		// its commands. ApplyUnhandledClosing reports handled
		// when it took that path (transaction complete).
		bufferedSignal := slices.ContainsFunc(mutable.BufferedEvents, func(e BufferedEvent) bool {
			return e.Type == EventExecutionSignaled
		})
		if terminal != "" && bufferedSignal {
			return s.ApplyUnhandledClosing(ctx, &txn, &row, &mutable, decoded, state, now)
		}
		completedEventID := row.NextEventID
		completedData, err := json.Marshal(struct {
			ScheduledEventID int64 `json:"scheduled_event_id"`
		}{ScheduledEventID: decoded.ScheduledEventID}, json.Deterministic(true))
		if err != nil {
			return fmt.Errorf("execution: completed data: %w", err)
		}
		batch := []Event{{
			NamespaceID: decoded.NamespaceID,
			WorkflowID:  decoded.WorkflowID,
			RunID:       decoded.RunID,
			EventID:     row.NextEventID,
			Type:        EventWorkflowTaskCompleted,
			Timestamp:   now,
			Data:        completedData,
		}}
		nextID := row.NextEventID + 1
		historyLen := row.HistoryLength + 1
		historyBytes := row.HistoryBytes + int64(len(batch[0].Data))
		flushedCount := len(mutable.BufferedEvents)
		for _, entry := range mutable.BufferedEvents {
			eventType := entry.Type
			if eventType == "" {
				return fmt.Errorf("execution: buffered event type: %w", ErrStaleToken)
			}
			data := entry.Data
			if len(data) == 0 {
				data = []byte("null")
			}
			if eventType == EventExecutionSignaled {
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
				Type:        eventType,
				Timestamp:   now,
				Data:        data,
			})
			nextID++
			historyLen++
			historyBytes += int64(len(data))
		}
		var notifyQueues map[string]bool
		batch, nextID, historyLen, historyBytes, notifyQueues, err = s.ApplyCommands(ctx, &txn, &row, &mutable, req.Commands, &validated, batch, nextID, historyLen, historyBytes, now, completedEventID)
		if err != nil {
			return err
		}
		// UpdateResponse outcomes append after terminal events
		// (section 7.6): accepted appends UpdateAccepted and
		// records acceptance; completed appends UpdateCompleted
		// with its outcome; a rejection writes no event.
		batch, nextID, historyLen, historyBytes, err = s.ApplyUpdateResponses(&row, &mutable, &validated, batch, nextID, historyLen, historyBytes, now, completedEventID, &wakeIDs, &wakeOutcomes)
		if err != nil {
			return err
		}
		closeStatus := terminal
		// History-error checkpoint (section 7.9/§93(7)): at the
		// end of a growth transaction that crossed 51,200
		// events / 50 MiB, a still-open run closes with
		// ExecutionFailed{retry_state=history_error} in this
		// transaction; no new task schedules past it.
		checkpointLimits := settings.Defaults()
		if closeStatus == "" && checkpointLimits.HistoryErrorCheckpoint(historyLen, historyBytes) {
			failedData, merr := json.Marshal(map[string]any{
				FailureKey:    jsontext.Value([]byte(`{"type":"HistoryError","message":"history limit exceeded"}`)),
				RetryStateKey: HistoryErrorRetryState,
				NewRunIDKey:   nil,
			}, json.Deterministic(true))
			if merr != nil {
				return fmt.Errorf("execution: history error data: %w", merr)
			}
			batch = append(batch, Event{
				NamespaceID: decoded.NamespaceID,
				WorkflowID:  decoded.WorkflowID,
				RunID:       decoded.RunID,
				EventID:     nextID,
				Type:        EventExecutionFailed,
				Timestamp:   now,
				Data:        failedData,
			})
			nextID++
			historyLen++
			historyBytes += int64(len(failedData))
			closeStatus = StatusFailed
			validated.Terminal = StatusFailed
		}
		batch, nextID, historyLen, historyBytes, err = s.ScheduleNextTask(ctx, &txn, &row, &mutable, decoded, state, &validated, flushedCount, len(req.Commands), now, batch, nextID, historyLen, historyBytes)
		if err != nil {
			return err
		}
		if err := txn.Timers.DeleteTimerByScheduledKind(ctx, Key{
			NamespaceID: decoded.NamespaceID,
			WorkflowID:  decoded.WorkflowID,
			RunID:       decoded.RunID,
		}, decoded.ScheduledEventID, TimerWorkflowTaskTimeout); err != nil {
			return fmt.Errorf("complete workflow task: %w", err)
		}
		if err := txn.History.AppendEvents(ctx, batch); err != nil {
			return fmt.Errorf("complete workflow task: %w", err)
		}
		previousVersion := row.DBVersion
		row.DBVersion++
		row.NextEventID = nextID
		row.HistoryLength = historyLen
		row.HistoryBytes = historyBytes
		var closeTimePtr *time.Time
		if closeStatus != "" {
			row.State = StateClosed
			row.Status = closeStatus
			row.CloseTime = &now
			closeTimePtr = &now
		}
		mutable.BufferedEvents = nil
		mutable.WorkflowTask = nil
		mutable.ClosingRetry = false
		mutable.HasCompletedTask = true
		mutable.CompletedCleanly = true
		mutable.FailedAttempt = 0
		for i := range batch {
			mutable.AppendEventRef(batch[i].EventID, batch[i].Type)
		}
		encoded, err := mutable.Encode()
		if err != nil {
			return err
		}
		row.MutableState = encoded
		if err := txn.Rows.UpdateExecution(ctx, &Write{
			Row:               &row,
			ExpectedDBVersion: previousVersion,
		}); err != nil {
			return fmt.Errorf("complete workflow task: %w", err)
		}
		if err := s.SyncCatalog(ctx, txn.Catalog, CatalogKey{
			NamespaceID: decoded.NamespaceID,
			RunID:       decoded.RunID,
		}, historyLen, historyBytes, closeStatus, closeTimePtr); err != nil {
			return err
		}
		// Annotations/indexed attributes ride the same
		// transaction (section 7.6): rewrite the catalog
		// columns from mutable state when this batch touched
		// them (X07).
		if err := s.SyncCatalogAttributes(ctx, txn.Catalog, decoded.NamespaceID, decoded.RunID, &mutable, len(validated.AnnotationMods) > 0, len(validated.IndexedUpserts) > 0); err != nil {
			return err
		}
		if closeStatus != "" {
			// Terminal cleanup queues close outcomes for
			// accepted-but-open and pending updates
			// (section 7.6); wakes fire after commit.
			if err := s.ResolveAfterComplete(ctx, &txn, &row, &mutable, decoded, closeStatus, &wakeIDs, &wakeOutcomes); err != nil {
				return err
			}
			if err := s.NotifyParentOnComplete(ctx, &txn, &row, closeStatus, req.Commands); err != nil {
				return err
			}
			return nil
		}
		if err := txn.History.NotifyTasks(ctx, row.TaskQueue); err != nil {
			return fmt.Errorf("complete workflow task: %w", err)
		}
		for queue := range notifyQueues {
			if err := txn.History.NotifyTasks(ctx, queue); err != nil {
				return fmt.Errorf("complete workflow task: %w", err)
			}
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("complete workflow task: %w", err)
	}
	for index, updateID := range wakeIDs {
		s.WakeUpdate(updateID, &wakeOutcomes[index])
	}
	return nil
}
