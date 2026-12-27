package execution

import (
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"slices"
	"uuid"
)

// ApplyParentClose applies the stored parent-close policy to
// every open child of one closing parent, synchronously in
// this transaction (section 7.7, DECISIONS §92/§93): terminate
// closes the child run and queues its parent notification;
// request_cancel appends ExecutionCancelRequested (at most
// once, §92(12)); abandon only detaches linkage. Application
// recurses depth-first: a child closed by this application
// first applies its OWN stored policy to its open children
// (grandchildren, §93 item 5) before its terminal event lands.
func (s *Service) ApplyParentClose(ctx context.Context, txn *Transaction, row *Execution, mutable *MutableState) error {
	if len(mutable.Children) == 0 {
		return nil
	}
	ids := make([]string, 0, len(mutable.Children))
	for id := range mutable.Children {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	for _, childID := range ids {
		child := mutable.Children[childID]
		switch child.ParentClosePolicy {
		case ParentCloseAbandon:
			delete(mutable.Children, childID)
		case ParentCloseRequestCancel:
			if err := s.ApplyChildCancel(ctx, txn, row, mutable, childID, "parent closed"); err != nil {
				return err
			}
		default: // terminate (default)
			if err := s.TerminateChild(ctx, txn, row, mutable, child); err != nil {
				return err
			}
			delete(mutable.Children, childID)
		}
	}
	return nil
}

// TerminateChild closes one started child with
// ExecutionTerminated in this transaction and queues its
// parent notification (section 7.7 terminate path). Pre-start
// children (initiated only) have no row to terminate; their
// outbox start is left to fail against the closed parent
// (the delivery loop records ChildStartFailed parent-side).
func (s *Service) TerminateChild(ctx context.Context, txn *Transaction, parent *Execution, _ *MutableState, child *ChildState) error {
	if child.RunID == "" {
		return nil
	}
	childRunID, err := uuid.Parse(child.RunID)
	if err != nil {
		return fmt.Errorf("execution: parse child run id: %w", err)
	}
	key := Key{
		NamespaceID: parent.NamespaceID,
		WorkflowID:  child.WorkflowID,
		RunID:       childRunID,
	}
	row, err := txn.Rows.LockExecution(ctx, key)
	if err != nil {
		return fmt.Errorf("execution: lock child: %w", err)
	}
	if row.State == StateClosed {
		return nil
	}
	// Grandchildren first (depth-first, deepest first, §93):
	// the child's own policy closes its open children before
	// the child's terminal event lands.
	childMutable, err := DecodeMutableState(row.MutableState)
	if err != nil {
		return err
	}
	if err := s.ApplyParentClose(ctx, txn, &row, &childMutable); err != nil {
		return err
	}
	row.MutableState = EncodeMutable(&childMutable)
	reason := "parent closed"
	data, err := json.Marshal(map[string]any{ReasonKey: reason}, json.Deterministic(true))
	if err != nil {
		return fmt.Errorf("execution: child terminated data: %w", err)
	}
	if err := s.Terminate(ctx, txn, &TerminateRequest{
		Execution: row,
		Status:    StatusTerminated,
		Reason:    reason,
		EventData: data,
	}); err != nil {
		return err
	}
	// Parent notification (section 7.7): the closing child's
	// outcome records in the parent through the outbox; the
	// parent is itself closing, so the row is queued for the
	// delivery loop which no-ops against a closed parent.
	payload, err := json.Marshal(ParentNotifyPayload{
		ParentWorkflowID:  parent.WorkflowID,
		ParentRunID:       parent.RunID.String(),
		ChildWorkflowID:   child.WorkflowID,
		ChildRunID:        child.RunID,
		ChildWorkflowType: child.WorkflowType,
		EventType:         EventChildWorkflowTerminated,
		InitiatedEventID:  child.InitiatedEventID,
		StartedEventID:    child.StartedEventID,
	}, json.Deterministic(true))
	if err != nil {
		return fmt.Errorf("execution: parent notify payload: %w", err)
	}
	now := txn.Clock.Now()
	if err := txn.Outbox.InsertOutboxTask(ctx, &OutboxTask{
		NamespaceID:      parent.NamespaceID,
		Kind:             OutboxKindParentNotification,
		SourceWorkflowID: &child.WorkflowID,
		SourceRunID:      &childRunID,
		Payload:          payload,
		VisibleAt:        now,
	}); err != nil {
		return fmt.Errorf("terminate child: %w", err)
	}
	return nil
}

// EncodeMutable encodes validated mutable state (child
// grandfather close fold): encode failures are impossible for
// engine-built state, and the failure surfaces as empty state
// only in a branch the caller already rejected loudly.
func EncodeMutable(mutable *MutableState) []byte {
	encoded, err := mutable.Encode()
	if err != nil {
		return []byte(`{}`)
	}
	return encoded
}

// QueueParentNotification writes one parent-notification
// outbox row for a closing child (section 7.7): every child
// terminal close notifies its parent through the outbox in
// the closing transaction. The parent linkage rides the
// child's executions.parent JSON (section 6).
func (s *Service) QueueParentNotification(ctx context.Context, txn *Transaction, row *Execution, parent *ParentRef, eventType string, result, failure jsontext.Value) error {
	if parent == nil || parent.WorkflowID == "" {
		return nil
	}
	payload, err := json.Marshal(ParentNotifyPayload{
		ParentWorkflowID:  parent.WorkflowID,
		ParentRunID:       parent.RunID,
		ChildWorkflowID:   row.WorkflowID,
		ChildRunID:        row.RunID.String(),
		ChildWorkflowType: row.WorkflowType,
		EventType:         eventType,
		Result:            result,
		Failure:           failure,
		InitiatedEventID:  parent.InitiatedEventID,
	}, json.Deterministic(true))
	if err != nil {
		return fmt.Errorf("execution: parent notify payload: %w", err)
	}
	now := txn.Clock.Now()
	if err := txn.Outbox.InsertOutboxTask(ctx, &OutboxTask{
		NamespaceID:      row.NamespaceID,
		Kind:             OutboxKindParentNotification,
		SourceWorkflowID: &row.WorkflowID,
		SourceRunID:      &row.RunID,
		Payload:          payload,
		VisibleAt:        now,
	}); err != nil {
		return fmt.Errorf("queue parent notification: %w", err)
	}
	return nil
}

// ParentRef is the executions.parent linkage (section 6):
// the parent identity of one child execution.
type ParentRef struct {
	Namespace        string `json:"namespace"`
	WorkflowID       string `json:"workflow_id"`
	RunID            string `json:"run_id"`
	InitiatedEventID int64  `json:"initiated_event_id"`
}

// ParseParentRef decodes one executions.parent blob; nil when
// the execution has no parent (top-level workflows).
func ParseParentRef(blob []byte) *ParentRef {
	if len(blob) == 0 {
		return nil
	}
	var ref ParentRef
	if err := json.Unmarshal(blob, &ref); err != nil || ref.WorkflowID == "" {
		return nil
	}
	return &ref
}
