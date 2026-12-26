package execution

import (
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"time"
	"uuid"
)

// ApplySignalExternal appends ExternalSignalInitiated and the
// external-signal outbox row (section 7.7): control copies
// verbatim into both (DECISIONS §92(6)); the initiated event
// ID is the delivery dedupe key (DECISIONS §92(11)). The
// caller holds the sender lock and validated the command.
func (s *Service) ApplySignalExternal(ctx context.Context, txn *Transaction, row *Execution, mutable *MutableState, attrs *ExternalSignalAttributes, initiatedID int64, now time.Time) ([]byte, error) {
	control := attrs.Control
	if len(control) == 0 {
		control = []byte("null")
	}
	input := attrs.Input
	if len(input) == 0 {
		input = []byte("null")
	}
	data, err := json.Marshal(struct {
		Header            map[string]string `json:"header,omitempty"`
		Namespace         string            `json:"namespace"`
		WorkflowID        string            `json:"workflow_id"`
		RunID             string            `json:"run_id"`
		SignalName        string            `json:"signal_name"`
		Identity          string            `json:"identity"`
		Input             jsontext.Value    `json:"input"`
		Control           jsontext.Value    `json:"control"`
		ChildWorkflowOnly bool              `json:"child_workflow_only"`
	}{
		Namespace:         attrs.Namespace,
		WorkflowID:        attrs.WorkflowID,
		RunID:             attrs.RunID,
		SignalName:        attrs.SignalName,
		Input:             input,
		Control:           control,
		ChildWorkflowOnly: attrs.ChildWorkflowOnly,
		Header:            attrs.Headers,
		Identity:          attrs.Identity,
	}, json.Deterministic(true))
	if err != nil {
		return nil, fmt.Errorf("execution: external signal initiated data: %w", err)
	}
	payload, err := json.Marshal(ExternalSignalPayload{
		SignalName:        attrs.SignalName,
		Control:           control,
		Input:             input,
		ChildWorkflowOnly: attrs.ChildWorkflowOnly,
		Headers:           attrs.Headers,
		TargetWorkflowID:  attrs.WorkflowID,
		TargetRunID:       attrs.RunID,
		SenderWorkflowID:  row.WorkflowID,
		SenderRunID:       row.RunID.String(),
		InitiatedEventID:  initiatedID,
		NamespaceID:       row.NamespaceID,
	}, json.Deterministic(true))
	if err != nil {
		return nil, fmt.Errorf("execution: external signal payload: %w", err)
	}
	if err := txn.Outbox.InsertOutboxTask(ctx, &OutboxTask{
		NamespaceID:      row.NamespaceID,
		Kind:             OutboxKindExternalSignal,
		SourceWorkflowID: &row.WorkflowID,
		SourceRunID:      &row.RunID,
		Payload:          payload,
		VisibleAt:        now,
	}); err != nil {
		return nil, fmt.Errorf("apply signal external: %w", err)
	}
	mutable.PendingExternalSignals++
	return data, nil
}

// ApplyCancelExternal appends ExternalCancelInitiated and
// the external-cancel outbox row (section 7.7). The caller
// holds the sender lock and validated the command.
func (s *Service) ApplyCancelExternal(ctx context.Context, txn *Transaction, row *Execution, mutable *MutableState, attrs *ExternalCancelAttributes, initiatedID int64, now time.Time) ([]byte, error) {
	control := attrs.Control
	if len(control) == 0 {
		control = []byte("null")
	}
	data, err := json.Marshal(struct {
		Namespace         string         `json:"namespace"`
		WorkflowID        string         `json:"workflow_id"`
		RunID             string         `json:"run_id"`
		Reason            string         `json:"reason"`
		Identity          string         `json:"identity"`
		Control           jsontext.Value `json:"control"`
		ChildWorkflowOnly bool           `json:"child_workflow_only"`
	}{
		Namespace:         attrs.Namespace,
		WorkflowID:        attrs.WorkflowID,
		RunID:             attrs.RunID,
		Reason:            attrs.Reason,
		Control:           control,
		ChildWorkflowOnly: attrs.ChildWorkflowOnly,
		Identity:          attrs.Identity,
	}, json.Deterministic(true))
	if err != nil {
		return nil, fmt.Errorf("execution: external cancel initiated data: %w", err)
	}
	payload, err := json.Marshal(ExternalCancelPayload{
		Reason:            attrs.Reason,
		Control:           control,
		ChildWorkflowOnly: attrs.ChildWorkflowOnly,
		TargetWorkflowID:  attrs.WorkflowID,
		TargetRunID:       attrs.RunID,
		SenderWorkflowID:  row.WorkflowID,
		SenderRunID:       row.RunID.String(),
		InitiatedEventID:  initiatedID,
		NamespaceID:       row.NamespaceID,
	}, json.Deterministic(true))
	if err != nil {
		return nil, fmt.Errorf("execution: external cancel payload: %w", err)
	}
	if err := txn.Outbox.InsertOutboxTask(ctx, &OutboxTask{
		NamespaceID:      row.NamespaceID,
		Kind:             OutboxKindExternalCancel,
		SourceWorkflowID: &row.WorkflowID,
		SourceRunID:      &row.RunID,
		Payload:          payload,
		VisibleAt:        now,
	}); err != nil {
		return nil, fmt.Errorf("apply cancel external: %w", err)
	}
	mutable.PendingExternalCancels++
	return data, nil
}

// ResolveExternalTarget locks the target execution for one
// external delivery (section 7.7): the named run, or the
// current pointer's run when no run ID is named.
// childWorkflowOnly restricts delivery to a child of the
// sender — a non-child target resolves to
// ExternalWorkflowExecutionNotFound (DECISIONS §92(6)).
func (s *Service) ResolveExternalTarget(ctx context.Context, txn *Transaction, namespaceID uuid.UUID, targetWorkflowID, targetRunID, senderWorkflowID, senderRunID string, childWorkflowOnly bool) (Execution, error) {
	var runID uuid.UUID
	if targetRunID != "" {
		parsed, err := uuid.Parse(targetRunID)
		if err != nil {
			return Execution{}, fmt.Errorf("execution: parse target run id: %w", err)
		}
		runID = parsed
	} else {
		current, err := txn.Current.LockCurrent(ctx, CurrentKey{
			NamespaceID: namespaceID,
			WorkflowID:  targetWorkflowID,
		})
		if err != nil {
			return Execution{}, fmt.Errorf("execution: lock external target current: %w", err)
		}
		runID = current.RunID
	}
	row, err := txn.Rows.LockExecution(ctx, Key{
		NamespaceID: namespaceID,
		WorkflowID:  targetWorkflowID,
		RunID:       runID,
	})
	if err != nil {
		return Execution{}, fmt.Errorf("execution: lock external target: %w", err)
	}
	if childWorkflowOnly {
		parent := ParseParentRef(row.Parent)
		if parent == nil || parent.WorkflowID != senderWorkflowID || parent.RunID != senderRunID {
			return Execution{}, ErrExternalNotChild
		}
	}
	return row, nil
}

// ErrExternalNotChild reports a child_workflow_only delivery
// to a target that is not a child of the sender (section 7.7;
// maps to ExternalWorkflowExecutionNotFound at the fold).
var ErrExternalNotChild = errors.New("execution: external target is not a child of the sender")
