package execution

import (
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"time"
	"uuid"

	"github.com/hambosto/chronos/internal/persistence"
)

// ErrChildNotStarted reports a child-start delivery whose
// parent no longer holds the open child (already closed by
// parent-close or completed): the delivery is a no-op success
// (section 7.7 idempotent outbox delivery).
var ErrChildNotStarted = errors.New("execution: child start already applied or parent closed")

// DeliverChildStart applies one leased child-start outbox row
// inside the caller's transaction (section 7.7): it creates
// the child execution idempotently, keyed by the initiating
// event — a retry after a committed apply finds the child row
// and appends nothing. A failed start (ID policy rejection)
// appends ChildWorkflowStartFailed to the parent and succeeds
// (the failure is durable in history, not retried forever).
func (s *Service) DeliverChildStart(ctx context.Context, txn *Transaction, row *OutboxRow) error {
	var payload ChildStartPayload
	if err := json.Unmarshal(row.Payload, &payload); err != nil {
		return fmt.Errorf("execution: decode child start payload: %w", err)
	}
	parentRunID, err := uuid.Parse(payload.ParentRunID)
	if err != nil {
		return fmt.Errorf("execution: decode parent run id: %w", err)
	}
	parentRow, err := txn.Rows.LockExecution(ctx, Key{
		NamespaceID: payload.NamespaceID,
		WorkflowID:  payload.ParentWorkflowID,
		RunID:       parentRunID,
	})
	if err != nil {
		if errors.Is(err, persistence.ErrNoRows) {
			return nil // parent gone (retention); delivery is done
		}
		return fmt.Errorf("execution: lock parent: %w", err)
	}
	if parentRow.State != StateRunning {
		return nil // parent closed: started children are handled by close policy
	}
	parentMutable, err := DecodeMutableState(parentRow.MutableState)
	if err != nil {
		return err
	}
	child, open := parentMutable.Children[payload.WorkflowID]
	if !open || child.InitiatedEventID != payload.InitiatedEventID {
		return nil // already folded (terminal) or superseded: idempotent no-op
	}
	if child.Status == ChildStatusStarted {
		return nil // re-delivery after committed apply: nothing to do
	}
	childRunID, err := uuid.Parse(payload.ChildRunID)
	if err != nil {
		return fmt.Errorf("execution: decode child run id: %w", err)
	}
	return s.StartChildExecution(ctx, txn, &parentRow, &parentMutable, &payload, child, childRunID)
}

// StartChildExecution creates the child execution and folds
// ChildWorkflowStarted into the parent (section 7.7): the
// child start runs the same reuse/conflict policy machinery
// as a client start (StartInTransaction semantics). A policy
// rejection folds ChildWorkflowStartFailed instead.
func (s *Service) StartChildExecution(ctx context.Context, txn *Transaction, parentRow *Execution, parentMutable *MutableState, payload *ChildStartPayload, child *ChildState, childRunID uuid.UUID) error {
	now := txn.Clock.Now()
	reuse := payload.IDReusePolicy
	if reuse == "" {
		reuse = ReuseAllowDuplicate
	}
	// Idempotency: a prior delivery that committed the child
	// row but crashed before the parent fold is indistinguishable
	// from a fresh start; the snapshot check below folds the
	// started event without a second execution insert.
	if _, err := txn.Rows.ExecutionSnapshot(ctx, Key{
		NamespaceID: payload.NamespaceID,
		WorkflowID:  payload.WorkflowID,
		RunID:       childRunID,
	}); err == nil {
		return s.FoldChildStarted(ctx, txn, parentRow, parentMutable, payload, child, childRunID, now)
	}
	// Conflict/reuse against the child's workflow ID (section 7.1
	// policies applied to child starts, section 7.7): a running
	// execution under the same ID fails the start with cause
	// WorkflowAlreadyExists; retained-closed reuse mirrors
	// StartInTransaction.
	if current, err := txn.Current.LockCurrent(ctx, CurrentKey{
		NamespaceID: payload.NamespaceID,
		WorkflowID:  payload.WorkflowID,
	}); err == nil {
		if existing, err := txn.Rows.ExecutionSnapshot(ctx, Key{
			NamespaceID: payload.NamespaceID,
			WorkflowID:  payload.WorkflowID,
			RunID:       current.RunID,
		}); err == nil && existing.State == StateRunning {
			return s.FoldChildStartFailed(ctx, txn, parentRow, parentMutable, payload, child, "WorkflowAlreadyExists", now)
		}
	}
	closed, err := txn.Rows.LockClosedExecutions(ctx, WorkflowKey{
		NamespaceID: payload.NamespaceID,
		WorkflowID:  payload.WorkflowID,
	})
	if err != nil {
		return fmt.Errorf("execution: lock closed child executions: %w", err)
	}
	switch reuse {
	case ReuseRejectDuplicate:
		if len(closed) > 0 {
			return s.FoldChildStartFailed(ctx, txn, parentRow, parentMutable, payload, child, "WorkflowAlreadyExists", now)
		}
	case ReuseAllowDuplicateFailedOnly:
		if len(closed) > 0 {
			latest := closed[0].Status
			failed := latest == StatusFailed || latest == StatusCanceled ||
				latest == StatusTimedOut || latest == StatusTerminated
			if !failed {
				return s.FoldChildStartFailed(ctx, txn, parentRow, parentMutable, payload, child, "WorkflowAlreadyExists", now)
			}
		}
	}
	return s.InsertChildExecution(ctx, txn, parentRow, parentMutable, payload, child, childRunID, now)
}

// FoldChildStarted folds ChildWorkflowStarted into the parent
// (section 7.7): the parent's next workflow task observes the
// started child. Buffered behind a started parent task or
// appended plus scheduled otherwise (section 7.2.5). A child
// already marked started appends nothing (idempotent retry).
func (s *Service) FoldChildStarted(ctx context.Context, txn *Transaction, parentRow *Execution, parentMutable *MutableState, payload *ChildStartPayload, child *ChildState, childRunID uuid.UUID, now time.Time) error {
	if child.Status == ChildStatusStarted {
		return nil
	}
	data, err := json.Marshal(struct {
		Header           map[string]string `json:"header,omitempty"`
		WorkflowID       string            `json:"workflow_id"`
		RunID            string            `json:"run_id"`
		WorkflowType     string            `json:"workflow_type"`
		InitiatedEventID int64             `json:"initiated_event_id"`
	}{
		InitiatedEventID: payload.InitiatedEventID,
		WorkflowID:       payload.WorkflowID,
		RunID:            childRunID.String(),
		WorkflowType:     payload.WorkflowType,
		Header:           payload.Headers,
	}, json.Deterministic(true))
	if err != nil {
		return fmt.Errorf("execution: child started data: %w", err)
	}
	child.Status = ChildStatusStarted
	child.RunID = childRunID.String()
	return s.DeliverParentEvent(ctx, txn, parentRow, parentMutable, EventChildWorkflowStarted, data, now)
}

// FoldChildStartFailed folds ChildWorkflowStartFailed into
// the parent (section 7.7): the child's future resolves with
// the recorded cause; the parent task observes the failure.
func (s *Service) FoldChildStartFailed(ctx context.Context, txn *Transaction, parentRow *Execution, parentMutable *MutableState, payload *ChildStartPayload, child *ChildState, cause string, now time.Time) error {
	if child.Status == ChildStatusStarted {
		return nil
	}
	data, err := json.Marshal(struct {
		Cause            string         `json:"cause"`
		WorkflowID       string         `json:"workflow_id"`
		WorkflowType     string         `json:"workflow_type"`
		Control          jsontext.Value `json:"control"`
		InitiatedEventID int64          `json:"initiated_event_id"`
	}{
		Cause:            cause,
		WorkflowID:       payload.WorkflowID,
		WorkflowType:     payload.WorkflowType,
		InitiatedEventID: payload.InitiatedEventID,
		Control:          payload.Control,
	}, json.Deterministic(true))
	if err != nil {
		return fmt.Errorf("execution: child start failed data: %w", err)
	}
	delete(parentMutable.Children, payload.WorkflowID)
	return s.DeliverParentEvent(ctx, txn, parentRow, parentMutable, EventChildWorkflowStartFailed, data, now)
}

// DeliverParentEvent lands one parent-side outcome event
// (ChildWorkflowStarted/StartFailed/terminal) in the parent
// history (section 7.7/7.2.5): buffered behind a started
// parent task (flushed in arrival order on completion), or
// appended directly followed by a fresh workflow task when
// none is pending. The caller holds the parent lock and has
// already folded the outcome into mutable state; this helper
// persists the row and syncs the catalog in the same call.
func (s *Service) DeliverParentEvent(ctx context.Context, txn *Transaction, parentRow *Execution, parentMutable *MutableState, eventType string, data []byte, now time.Time) error {
	previousVersion := parentRow.DBVersion
	parentRow.DBVersion++
	if parentMutable.WorkflowTask != nil {
		parentMutable.BufferedEvents = append(parentMutable.BufferedEvents, BufferedEvent{
			Type: eventType,
			Data: jsontext.Value(data),
		})
		parentMutable.WorkflowTask.DBVersion = parentRow.DBVersion
		encoded, err := parentMutable.Encode()
		if err != nil {
			return err
		}
		parentRow.MutableState = encoded
		if err := txn.Rows.UpdateExecution(ctx, &Write{
			Row:               parentRow,
			ExpectedDBVersion: previousVersion,
		}); err != nil {
			return fmt.Errorf("deliver parent event: %w", err)
		}
		return nil
	}
	outcomeID := parentRow.NextEventID
	if err := txn.History.AppendEvents(ctx, []Event{{
		NamespaceID: parentRow.NamespaceID,
		WorkflowID:  parentRow.WorkflowID,
		RunID:       parentRow.RunID,
		EventID:     outcomeID,
		Type:        eventType,
		Timestamp:   now,
		Data:        data,
	}}); err != nil {
		return fmt.Errorf("deliver parent event: %w", err)
	}
	parentMutable.AppendEventRef(outcomeID, eventType)
	parentRow.NextEventID++
	parentRow.HistoryLength++
	parentRow.HistoryBytes += int64(len(data))
	if parentMutable.PendingScheduledID() == 0 {
		scheduledID := parentRow.NextEventID
		if err := txn.History.AppendEvents(ctx, []Event{{
			NamespaceID: parentRow.NamespaceID,
			WorkflowID:  parentRow.WorkflowID,
			RunID:       parentRow.RunID,
			EventID:     scheduledID,
			Type:        EventWorkflowTaskScheduled,
			Timestamp:   now,
			Data:        []byte("{}"),
		}}); err != nil {
			return fmt.Errorf("deliver parent event: %w", err)
		}
		if err := txn.WorkflowTasks.InsertQueueTask(ctx, &QueueTask{
			NamespaceID:      parentRow.NamespaceID,
			Queue:            parentRow.TaskQueue,
			Kind:             KindWorkflow,
			WorkflowID:       parentRow.WorkflowID,
			RunID:            parentRow.RunID,
			ScheduledEventID: scheduledID,
			Attempt:          1,
			Priority:         DefaultTaskPriority,
			FairnessWeight:   1,
			VisibleAt:        now,
		}); err != nil {
			return fmt.Errorf("deliver parent event: %w", err)
		}
		if err := txn.Observer.RecordQueueEvent(ctx, &QueueEvent{
			NamespaceID: parentRow.NamespaceID,
			Queue:       parentRow.TaskQueue,
			Kind:        KindWorkflow,
			Event:       QueueEventAdd,
			At:          now,
		}); err != nil {
			return fmt.Errorf("deliver parent event: %w", err)
		}
		parentMutable.AppendEventRef(scheduledID, EventWorkflowTaskScheduled)
		parentRow.NextEventID++
		parentRow.HistoryLength++
		parentRow.HistoryBytes += EmptyEventBytes
	}
	encoded, err := parentMutable.Encode()
	if err != nil {
		return err
	}
	parentRow.MutableState = encoded
	if err := txn.Rows.UpdateExecution(ctx, &Write{
		Row:               parentRow,
		ExpectedDBVersion: previousVersion,
	}); err != nil {
		return fmt.Errorf("deliver parent event: %w", err)
	}
	if err := s.SyncCatalog(ctx, txn.Catalog, CatalogKey{
		NamespaceID: parentRow.NamespaceID,
		RunID:       parentRow.RunID,
	}, parentRow.HistoryLength, parentRow.HistoryBytes, "", nil); err != nil {
		return err
	}
	if err := txn.History.NotifyTasks(ctx, parentRow.TaskQueue); err != nil {
		return fmt.Errorf("execution: notify parent tasks: %w", err)
	}
	return nil
}

// DeliverParentNotification applies one leased parent-
// notification outbox row inside the caller's transaction
// (section 7.7): the closing child's terminal event folds
// into the parent history (buffered behind a started parent
// task or appended plus scheduled). A closed parent makes
// the delivery a no-op success (parent-close already handled
// the child synchronously); a missing child entry is a
// duplicate delivery and appends nothing.
func (s *Service) DeliverParentNotification(ctx context.Context, txn *Transaction, row *OutboxRow) error {
	var payload ParentNotifyPayload
	if err := json.Unmarshal(row.Payload, &payload); err != nil {
		return fmt.Errorf("execution: decode parent notify payload: %w", err)
	}
	if payload.ParentWorkflowID == "" || payload.ParentRunID == "" {
		return nil // no linkage persisted (pre-linkage close); nothing to notify
	}
	parentRunID, err := uuid.Parse(payload.ParentRunID)
	if err != nil {
		return fmt.Errorf("execution: decode parent run id: %w", err)
	}
	parentRow, err := txn.Rows.LockExecution(ctx, Key{
		NamespaceID: row.NamespaceID,
		WorkflowID:  payload.ParentWorkflowID,
		RunID:       parentRunID,
	})
	if err != nil {
		if errors.Is(err, persistence.ErrNoRows) {
			return nil
		}
		return fmt.Errorf("execution: lock parent: %w", err)
	}
	if parentRow.State != StateRunning {
		return nil
	}
	parentMutable, err := DecodeMutableState(parentRow.MutableState)
	if err != nil {
		return err
	}
	child, open := parentMutable.Children[payload.ChildWorkflowID]
	if !open {
		return nil // already folded (duplicate delivery) or abandoned
	}
	if payload.InitiatedEventID != 0 && child.InitiatedEventID != payload.InitiatedEventID {
		return nil
	}
	now := txn.Clock.Now()
	data, err := json.Marshal(struct {
		WorkflowID       string         `json:"workflow_id"`
		RunID            string         `json:"run_id"`
		WorkflowType     string         `json:"workflow_type"`
		Result           jsontext.Value `json:"result,omitempty"`
		Failure          jsontext.Value `json:"failure,omitempty"`
		StartedEventID   int64          `json:"started_event_id"`
		InitiatedEventID int64          `json:"initiated_event_id"`
	}{
		Result:           payload.Result,
		Failure:          payload.Failure,
		StartedEventID:   child.StartedEventID,
		InitiatedEventID: child.InitiatedEventID,
		WorkflowID:       payload.ChildWorkflowID,
		RunID:            payload.ChildRunID,
		WorkflowType:     payload.ChildWorkflowType,
	}, json.Deterministic(true))
	if err != nil {
		return fmt.Errorf("execution: child terminal data: %w", err)
	}
	eventType := payload.EventType
	if eventType == "" {
		eventType = EventChildWorkflowCompleted
	}
	delete(parentMutable.Children, payload.ChildWorkflowID)
	return s.DeliverParentEvent(ctx, txn, &parentRow, &parentMutable, eventType, data, now)
}
