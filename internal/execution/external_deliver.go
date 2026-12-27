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
	"github.com/hambosto/chronos/internal/settings"
)

// DeliverExternalSignal applies one leased external-signal
// outbox row inside the caller's transaction (section 7.7):
// the signal lands in the target (buffered or appended plus
// scheduled, section 7.6) and the outcome folds into the
// sender as ExternalSignaled or ExternalSignalFailed. A
// duplicate delivery (initiating event already folded) is a
// no-op success — the initiated event ID is the dedupe key
// (DECISIONS §92(11)).
func (s *Service) DeliverExternalSignal(ctx context.Context, txn *Transaction, row *OutboxRow) error {
	var payload ExternalSignalPayload
	if err := json.Unmarshal(row.Payload, &payload); err != nil {
		return fmt.Errorf("execution: decode external signal payload: %w", err)
	}
	senderRunID, err := uuid.Parse(payload.SenderRunID)
	if err != nil {
		return fmt.Errorf("execution: decode sender run id: %w", err)
	}
	// Lock order (canonical): target current pointer → target
	// execution → sender execution. The signal path locks
	// current → execution, so resolving the target first here
	// keeps one global order and avoids the sender-vs-current
	// deadlock a concurrent signal to the sender would form.
	now := txn.Clock.Now()
	target, cause := s.ResolveTargetCause(ctx, txn, payload.NamespaceID,
		payload.TargetWorkflowID, payload.TargetRunID,
		payload.SenderWorkflowID, payload.SenderRunID, payload.ChildWorkflowOnly)
	// Sender lock follows target resolution in all branches.
	lockSender := func() (Execution, MutableState, error) {
		row, err := txn.Rows.LockExecution(ctx, Key{
			NamespaceID: payload.NamespaceID,
			WorkflowID:  payload.SenderWorkflowID,
			RunID:       senderRunID,
		})
		if err != nil {
			return Execution{}, MutableState{}, err
		}
		mutable, err := DecodeMutableState(row.MutableState)
		if err != nil {
			return Execution{}, MutableState{}, err
		}
		return row, mutable, nil
	}
	senderRow, senderMutable, err := lockSender()
	if err != nil {
		if errors.Is(err, persistence.ErrNoRows) {
			return nil
		}
		return fmt.Errorf("execution: lock sender: %w", err)
	}
	if outcome, folded := senderMutable.ExternalSignalOutcomes[payload.InitiatedEventID]; folded && outcome != "" {
		return nil // duplicate delivery: outcome already recorded
	}
	if cause != "" {
		return s.FoldExternalOutcome(ctx, txn, &senderRow, &senderMutable, true, payload.InitiatedEventID, EventExternalSignalFailed, cause, now)
	}
	// Target signal-count limit (Appendix D.5 SignalCountLimitExceeded).
	targetMutable, err := DecodeMutableState(target.MutableState)
	if err != nil {
		return err
	}
	if int64(len(targetMutable.Signals)) >= settings.Defaults().MaxSignalsReceived {
		return s.FoldExternalOutcome(ctx, txn, &senderRow, &senderMutable, true, payload.InitiatedEventID, EventExternalSignalFailed, ExternalSignalCountCause, now)
	}
	if _, err := s.SignalInTransaction(ctx, txn, &target, &SignalRequest{
		NamespaceID: payload.NamespaceID,
		WorkflowID:  payload.TargetWorkflowID,
		RunID:       target.RunID,
		Name:        payload.SignalName,
		Input:       payload.Input,
		Headers:     payload.Headers,
	}); err != nil {
		if errors.Is(err, ErrExecutionClosed) {
			return s.FoldExternalOutcome(ctx, txn, &senderRow, &senderMutable, true, payload.InitiatedEventID, EventExternalSignalFailed, ExternalNotFoundCause, now)
		}
		return fmt.Errorf("execution: deliver external signal: %w", err)
	}
	return s.FoldExternalOutcome(ctx, txn, &senderRow, &senderMutable, true, payload.InitiatedEventID, EventExternalSignaled, "", now)
}

// DeliverExternalCancel applies one leased external-cancel
// outbox row (section 7.7): ExecutionCancelRequested lands
// in the target at most once (repeat cancel is a no-op
// success, DECISIONS §92(12)) and the outcome folds into the
// sender as ExternalCancelRequested or ExternalCancelFailed.
func (s *Service) DeliverExternalCancel(ctx context.Context, txn *Transaction, row *OutboxRow) error {
	var payload ExternalCancelPayload
	if err := json.Unmarshal(row.Payload, &payload); err != nil {
		return fmt.Errorf("execution: decode external cancel payload: %w", err)
	}
	senderRunID, err := uuid.Parse(payload.SenderRunID)
	if err != nil {
		return fmt.Errorf("execution: decode sender run id: %w", err)
	}
	// Canonical lock order (see DeliverExternalSignal): target
	// current → target execution → sender execution.
	now := txn.Clock.Now()
	target, cause := s.ResolveTargetCause(ctx, txn, payload.NamespaceID,
		payload.TargetWorkflowID, payload.TargetRunID,
		payload.SenderWorkflowID, payload.SenderRunID, payload.ChildWorkflowOnly)
	senderRow, err := txn.Rows.LockExecution(ctx, Key{
		NamespaceID: payload.NamespaceID,
		WorkflowID:  payload.SenderWorkflowID,
		RunID:       senderRunID,
	})
	if err != nil {
		if errors.Is(err, persistence.ErrNoRows) {
			return nil
		}
		return fmt.Errorf("execution: lock sender: %w", err)
	}
	senderMutable, err := DecodeMutableState(senderRow.MutableState)
	if err != nil {
		return err
	}
	if outcome, folded := senderMutable.ExternalCancelOutcomes[payload.InitiatedEventID]; folded && outcome != "" {
		return nil
	}
	if cause != "" {
		return s.FoldExternalOutcome(ctx, txn, &senderRow, &senderMutable, false, payload.InitiatedEventID, EventExternalCancelFailed, cause, now)
	}
	if err := s.AppendCancelRequested(ctx, txn, &target, payload.Reason, now); err != nil {
		return err
	}
	return s.FoldExternalOutcome(ctx, txn, &senderRow, &senderMutable, false, payload.InitiatedEventID, EventExternalCancelRequested, "", now)
}

// ResolveTargetCause locks the delivery target and returns
// the failure cause (empty when deliverable): not found,
// not a sender child (child_workflow_only), or closed.
func (s *Service) ResolveTargetCause(ctx context.Context, txn *Transaction, namespaceID uuid.UUID, targetWorkflowID, targetRunID, senderWorkflowID, senderRunID string, childOnly bool) (row Execution, cause string) {
	resolved, err := s.ResolveExternalTarget(ctx, txn, namespaceID, targetWorkflowID, targetRunID, senderWorkflowID, senderRunID, childOnly)
	if err != nil {
		return Execution{}, ExternalNotFoundCause
	}
	row = resolved
	if row.State != StateRunning {
		return Execution{}, ExternalNotFoundCause
	}
	return row, ""
}

// AppendCancelRequested appends ExecutionCancelRequested to
// the target at most once and schedules a workflow task
// (section 7.8 cooperative cancellation): repeat cancels are
// no-op successes with no second event (DECISIONS §92(12)).
// The caller holds the target lock.
func (s *Service) AppendCancelRequested(ctx context.Context, txn *Transaction, row *Execution, reason string, now time.Time) error {
	mutable, err := DecodeMutableState(row.MutableState)
	if err != nil {
		return err
	}
	for _, buffered := range mutable.BufferedEvents {
		if buffered.Type == EventExecutionCancelRequested {
			return nil
		}
	}
	for _, ref := range mutable.Events {
		if ref.Type == EventExecutionCancelRequested {
			return nil
		}
	}
	data, err := json.Marshal(struct {
		Cause  string `json:"cause"`
		Reason string `json:"reason"`
	}{
		Cause:  reason,
		Reason: reason,
	}, json.Deterministic(true))
	if err != nil {
		return fmt.Errorf("execution: cancel requested data: %w", err)
	}
	cancelID := row.NextEventID
	if mutable.WorkflowTask != nil {
		mutable.BufferedEvents = append(mutable.BufferedEvents, BufferedEvent{
			Type: EventExecutionCancelRequested,
			Data: jsontext.Value(data),
		})
		previousVersion := row.DBVersion
		row.DBVersion++
		mutable.WorkflowTask.DBVersion = row.DBVersion
		encoded, err := mutable.Encode()
		if err != nil {
			return err
		}
		row.MutableState = encoded
		if err := txn.Rows.UpdateExecution(ctx, &Write{
			Row:               row,
			ExpectedDBVersion: previousVersion,
		}); err != nil {
			return fmt.Errorf("append cancel requested: %w", err)
		}
		return nil
	}
	batch := []Event{{
		NamespaceID: row.NamespaceID,
		WorkflowID:  row.WorkflowID,
		RunID:       row.RunID,
		EventID:     cancelID,
		Type:        EventExecutionCancelRequested,
		Timestamp:   now,
		Data:        data,
	}}
	nextID := cancelID + 1
	historyLen := row.HistoryLength + 1
	historyBytes := row.HistoryBytes + int64(len(data))
	mutable.AppendEventRef(cancelID, EventExecutionCancelRequested)
	if mutable.PendingScheduledID() == 0 {
		batch = append(batch, Event{
			NamespaceID: row.NamespaceID,
			WorkflowID:  row.WorkflowID,
			RunID:       row.RunID,
			EventID:     nextID,
			Type:        EventWorkflowTaskScheduled,
			Timestamp:   now,
			Data:        []byte("{}"),
		})
		if err := txn.WorkflowTasks.InsertQueueTask(ctx, &QueueTask{
			NamespaceID:      row.NamespaceID,
			Queue:            row.TaskQueue,
			Kind:             KindWorkflow,
			WorkflowID:       row.WorkflowID,
			RunID:            row.RunID,
			ScheduledEventID: nextID,
			Attempt:          1,
			Priority:         DefaultTaskPriority,
			FairnessWeight:   1,
			VisibleAt:        now,
		}); err != nil {
			return fmt.Errorf("append cancel requested: %w", err)
		}
		if err := txn.Observer.RecordQueueEvent(ctx, &QueueEvent{
			NamespaceID: row.NamespaceID,
			Queue:       row.TaskQueue,
			Kind:        KindWorkflow,
			Event:       QueueEventAdd,
			At:          now,
		}); err != nil {
			return fmt.Errorf("append cancel requested: %w", err)
		}
		mutable.AppendEventRef(nextID, EventWorkflowTaskScheduled)
		nextID++
		historyLen++
		historyBytes += EmptyEventBytes
	}
	if err := txn.History.AppendEvents(ctx, batch); err != nil {
		return fmt.Errorf("append cancel requested: %w", err)
	}
	previousVersion := row.DBVersion
	row.DBVersion++
	row.NextEventID = nextID
	row.HistoryLength = historyLen
	row.HistoryBytes = historyBytes
	encoded, err := mutable.Encode()
	if err != nil {
		return err
	}
	row.MutableState = encoded
	if err := txn.Rows.UpdateExecution(ctx, &Write{
		Row:               row,
		ExpectedDBVersion: previousVersion,
	}); err != nil {
		return fmt.Errorf("append cancel requested: %w", err)
	}
	if err := s.SyncCatalog(ctx, txn.Catalog, CatalogKey{
		NamespaceID: row.NamespaceID,
		RunID:       row.RunID,
	}, historyLen, historyBytes, "", nil); err != nil {
		return err
	}
	if err := txn.History.NotifyTasks(ctx, row.TaskQueue); err != nil {
		return fmt.Errorf("execution: notify cancel target tasks: %w", err)
	}
	return nil
}

// FoldExternalOutcome records one external outcome in the
// sender history and decrements its pending counter
// (section 7.7): initiated-event-keyed idempotency means a
// second fold for the same initiating event is a no-op.
// Buffered behind a started sender task or appended plus
// scheduled otherwise (section 7.2.5 via DeliverParentEvent's
// twin path — sender task scheduling shares the helper).
func (s *Service) FoldExternalOutcome(ctx context.Context, txn *Transaction, senderRow *Execution, senderMutable *MutableState, signal bool, initiatedID int64, eventType, cause string, now time.Time) error {
	outcomes := senderMutable.ExternalSignalOutcomes
	if !signal {
		outcomes = senderMutable.ExternalCancelOutcomes
	}
	if outcomes == nil {
		outcomes = map[int64]string{}
	}
	if _, folded := outcomes[initiatedID]; folded {
		return nil
	}
	outcomes[initiatedID] = eventType
	if signal {
		senderMutable.ExternalSignalOutcomes = outcomes
		if senderMutable.PendingExternalSignals > 0 {
			senderMutable.PendingExternalSignals--
		}
	} else {
		senderMutable.ExternalCancelOutcomes = outcomes
		if senderMutable.PendingExternalCancels > 0 {
			senderMutable.PendingExternalCancels--
		}
	}
	data, err := json.Marshal(struct {
		Cause            string `json:"cause"`
		InitiatedEventID int64  `json:"initiated_event_id"`
	}{
		Cause:            cause,
		InitiatedEventID: initiatedID,
	}, json.Deterministic(true))
	if err != nil {
		return fmt.Errorf("execution: external outcome data: %w", err)
	}
	return s.DeliverParentEvent(ctx, txn, senderRow, senderMutable, eventType, data, now)
}
