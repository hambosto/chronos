package execution

import (
	"context"
	"encoding/json/v2"
	"fmt"
	"uuid"

	"github.com/hambosto/chronos/internal/persistence"
)

// CancelActivityRequest carries one cancellation request by
// task token (section 7.4): the boolean wait option decides
// whether the workflow waits for acknowledgement (DECISIONS
// §69 — no try/wait/abandon type list for activities).
type CancelActivityRequest struct {
	Token               []byte
	WaitForCancellation bool
}

// CancelActivityByIDRequest carries one cancellation request
// addressed by workflow/activity ID (optional run ID).
type CancelActivityByIDRequest struct {
	WorkflowID          string
	ActivityID          string
	NamespaceID         uuid.UUID
	RunID               uuid.UUID
	WaitForCancellation bool
}

// RequestCancelActivityState records a cancellation request
// against one open activity in the caller's transaction
// (section 7.4): at most one ActivityCancelRequested event per
// activity; the flag rides the next heartbeat. When a workflow
// task is outstanding the event buffers behind its completion
// (section 7.2.5); otherwise it appends directly followed by
// a fresh workflow task. Returns changed=false when the
// request was already recorded (the duplicate appends
// nothing). The caller owns the execution lock; completedID is
// the workflow-task-completed event attributing the request
// (external requests pass the next event ID).
func (s *Service) RequestCancelActivityState(
	ctx context.Context,
	txn *Transaction,
	row *Execution,
	mutable *MutableState,
	act *ActivityState,
	completedID int64,
) (bool, error) {
	if act.CancelRequested {
		return false, nil
	}
	now := txn.Clock.Now()
	data, err := json.Marshal(map[string]any{
		ScheduledEventIDKey:             act.ScheduledEventID,
		WorkflowTaskCompletedEventIDKey: completedID,
	}, json.Deterministic(true))
	if err != nil {
		return false, fmt.Errorf("execution: cancel requested data: %w", err)
	}
	act.CancelRequested = true
	previousVersion := row.DBVersion
	row.DBVersion++
	if mutable.WorkflowTask != nil {
		// Buffered behind the outstanding task (section
		// 7.2.5): no dense ID is consumed until completion
		// flushes the buffer; the flag folds now so replay
		// and heartbeats see the request.
		mutable.BufferedEvents = append(mutable.BufferedEvents, BufferedEvent{
			Type: EventActivityCancelRequested,
			Data: data,
		})
		mutable.WorkflowTask.DBVersion = row.DBVersion
		encoded, err := mutable.Encode()
		if err != nil {
			return false, err
		}
		row.MutableState = encoded
		if err := txn.Rows.UpdateExecution(ctx, &Write{
			Row:               row,
			ExpectedDBVersion: previousVersion,
		}); err != nil {
			return false, fmt.Errorf("request cancel activity state: %w", err)
		}
		return true, nil
	}
	requestedID := row.NextEventID
	act.LatestCancelRequestedID = requestedID
	row.NextEventID = requestedID + 1
	row.HistoryLength++
	row.HistoryBytes += int64(len(data))
	mutable.AppendEventRef(requestedID, EventActivityCancelRequested)
	scheduledID := requestedID + 1
	batch := []persistence.Event{
		{
			NamespaceID: row.NamespaceID,
			WorkflowID:  row.WorkflowID,
			RunID:       row.RunID,
			EventID:     requestedID,
			Type:        EventActivityCancelRequested,
			Timestamp:   now,
			Data:        data,
		},
		{
			NamespaceID: row.NamespaceID,
			WorkflowID:  row.WorkflowID,
			RunID:       row.RunID,
			EventID:     scheduledID,
			Type:        EventWorkflowTaskScheduled,
			Timestamp:   now,
			Data:        []byte("{}"),
		},
	}
	if err := txn.History.AppendEvents(ctx, batch); err != nil {
		return false, fmt.Errorf("request cancel activity state: %w", err)
	}
	if err := txn.WorkflowTasks.InsertQueueTask(ctx, &QueueTask{
		NamespaceID:      row.NamespaceID,
		Queue:            row.TaskQueue,
		Kind:             KindWorkflow,
		WorkflowID:       row.WorkflowID,
		RunID:            row.RunID,
		ScheduledEventID: scheduledID,
		Attempt:          1,
		Priority:         DefaultTaskPriority,
		FairnessWeight:   1,
		Vtime:            0,
		VisibleAt:        now,
	}); err != nil {
		return false, fmt.Errorf("request cancel activity state: %w", err)
	}
	if err := txn.Observer.RecordQueueEvent(ctx, &QueueEvent{
		NamespaceID: row.NamespaceID,
		Queue:       row.TaskQueue,
		Kind:        KindWorkflow,
		Event:       QueueEventAdd,
		At:          now,
	}); err != nil {
		return false, fmt.Errorf("request cancel activity state: %w", err)
	}
	mutable.AppendEventRef(scheduledID, EventWorkflowTaskScheduled)
	row.NextEventID = scheduledID + 1
	row.HistoryLength++
	row.HistoryBytes += 2
	encoded, err := mutable.Encode()
	if err != nil {
		return false, err
	}
	row.MutableState = encoded
	if err := txn.Rows.UpdateExecution(ctx, &Write{
		Row:               row,
		ExpectedDBVersion: previousVersion,
	}); err != nil {
		return false, fmt.Errorf("request cancel activity state: %w", err)
	}
	if err := s.SyncCatalog(ctx, txn.Catalog, CatalogKey{
		NamespaceID: row.NamespaceID,
		RunID:       row.RunID,
	}, row.HistoryLength, row.HistoryBytes, "", nil); err != nil {
		return false, err
	}
	if err := txn.History.NotifyTasks(ctx, row.TaskQueue); err != nil {
		return false, fmt.Errorf("request cancel activity state: %w", err)
	}
	return true, nil
}

// ValidateCancelActivity checks one RequestCancelActivity
// command's target (section 7.4, Appendix D.2): it must
// resolve to an open activity by scheduled event ID or by
// activity ID, or to a schedule earlier in the same command
// batch. An unknown target aborts the whole completion with
// BadRequestCancelActivityAttributes before any event appends.
func (s *Service) ValidateCancelActivity(attrs CancelAttributes, mutable *MutableState, batch map[string]bool) error {
	if attrs.ScheduledEventID > 0 {
		if _, _, open := mutable.ActivityByScheduled(attrs.ScheduledEventID); open {
			return nil
		}
	}
	if attrs.ActivityID != "" {
		if _, ok := mutable.Activities[attrs.ActivityID]; ok {
			return nil
		}
		if batch[attrs.ActivityID] {
			return nil
		}
	}
	return fmt.Errorf("execution: %w: BadRequestCancelActivityAttributes: unknown activity %q scheduled event %d", ErrInvalidCommand, attrs.ActivityID, attrs.ScheduledEventID)
}

// CancelActivity requests cancellation for the token's open
// activity (section 7.4): recorded at most once per activity;
// the running attempt learns on its next heartbeat.
func (s *Service) CancelActivity(ctx context.Context, in CancelActivityRequest) error {
	if ctx == nil {
		return persistence.ErrNilContext
	}
	decoded, err := DecodeActivityTaskToken(in.Token)
	if err != nil {
		return err
	}
	if err := s.persistence.Transact(ctx, func(ctx context.Context, tx Transaction) error {
		row, act, mutable, _, err := s.LockedActivity(ctx, tx.Rows, decoded)
		if err != nil {
			return err
		}
		_, err = s.RequestCancelActivityState(ctx, &tx, &row, &mutable, act, row.NextEventID)
		return err
	}); err != nil {
		return fmt.Errorf("cancel activity: %w", err)
	}
	return nil
}

// CancelActivityByID requests cancellation for one open
// activity addressed by workflow/activity ID (optional run
// ID; empty resolves the current run).
func (s *Service) CancelActivityByID(ctx context.Context, in CancelActivityByIDRequest) error {
	if ctx == nil {
		return persistence.ErrNilContext
	}
	if err := s.persistence.Transact(ctx, func(ctx context.Context, tx Transaction) error {
		row, act, mutable, _, err := s.LockedActivityByID(ctx, &tx, in.NamespaceID, in.WorkflowID, in.ActivityID, in.RunID)
		if err != nil {
			return err
		}
		_, err = s.RequestCancelActivityState(ctx, &tx, &row, &mutable, act, row.NextEventID)
		return err
	}); err != nil {
		return fmt.Errorf("cancel activity by id: %w", err)
	}
	return nil
}
