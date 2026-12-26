package execution

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"uuid"
)

// Outbox kinds for external operations (section 7.7; one
// delivery loop, one retry policy — DECISIONS §92(8)/§93(10)).
const (
	OutboxKindExternalSignal = "external_signal"
	OutboxKindExternalCancel = "external_cancel"
)

// External signal/cancel failure causes (Appendix D.5).
const (
	ExternalNotFoundCause     = "ExternalWorkflowExecutionNotFound"
	ExternalSignalCountCause  = "SignalCountLimitExceeded"
	ExternalNamespaceNotFound = "NamespaceNotFound"
)

// ExternalSignalAttributes is the SignalExternal command
// payload (Appendix D.1) in JSON wire form.
type ExternalSignalAttributes struct {
	Headers           map[string]string `json:"header,omitempty"`
	Namespace         string            `json:"namespace"`
	WorkflowID        string            `json:"workflow_id"`
	RunID             string            `json:"run_id"`
	SignalName        string            `json:"signal_name"`
	Identity          string            `json:"identity"`
	Control           jsontext.Value    `json:"control"`
	Input             jsontext.Value    `json:"input"`
	ChildWorkflowOnly bool              `json:"child_workflow_only"`
}

// SignalExternalAttributes decodes one SignalExternal
// command's attributes from its Result payload (method on
// Command so the decode rule lives with the command type).
func (c *Command) SignalExternalAttributes() (ExternalSignalAttributes, error) {
	var attrs ExternalSignalAttributes
	if len(c.Result) == 0 {
		return attrs, fmt.Errorf("execution: %w: empty SignalExternal attributes", ErrInvalidCommand)
	}
	if err := json.Unmarshal(c.Result, &attrs); err != nil {
		return attrs, fmt.Errorf("execution: %w: %w", ErrInvalidCommand, err)
	}
	return attrs, nil
}

// ExternalCancelAttributes is the RequestCancelExternal
// command payload (Appendix D.1) in JSON wire form.
type ExternalCancelAttributes struct {
	Namespace         string         `json:"namespace"`
	WorkflowID        string         `json:"workflow_id"`
	RunID             string         `json:"run_id"`
	Reason            string         `json:"reason"`
	Identity          string         `json:"identity"`
	Control           jsontext.Value `json:"control"`
	ChildWorkflowOnly bool           `json:"child_workflow_only"`
}

// CancelExternalAttributes decodes one RequestCancelExternal
// command's attributes from its Result payload.
func (c *Command) CancelExternalAttributes() (ExternalCancelAttributes, error) {
	var attrs ExternalCancelAttributes
	if len(c.Result) == 0 {
		return attrs, fmt.Errorf("execution: %w: empty RequestCancelExternal attributes", ErrInvalidCommand)
	}
	if err := json.Unmarshal(c.Result, &attrs); err != nil {
		return attrs, fmt.Errorf("execution: %w: %w", ErrInvalidCommand, err)
	}
	return attrs, nil
}

// ExternalSignalPayload is the outbox payload for one
// external signal (section 7.7): every initiation fact the
// delivery transaction needs; control is opaque bytes copied
// verbatim, never interpreted (DECISIONS §92(6)).
type ExternalSignalPayload struct {
	Headers           map[string]string `json:"header,omitempty"`
	SignalName        string            `json:"signal_name"`
	TargetWorkflowID  string            `json:"target_workflow_id"`
	TargetRunID       string            `json:"target_run_id"`
	SenderWorkflowID  string            `json:"sender_workflow_id"`
	SenderRunID       string            `json:"sender_run_id"`
	Control           jsontext.Value    `json:"control"`
	Input             jsontext.Value    `json:"input"`
	InitiatedEventID  int64             `json:"initiated_event_id"`
	NamespaceID       uuid.UUID         `json:"namespace_id"`
	ChildWorkflowOnly bool              `json:"child_workflow_only"`
}

// ExternalCancelPayload is the outbox payload for one
// external cancel request (section 7.7).
type ExternalCancelPayload struct {
	Reason            string         `json:"reason"`
	TargetWorkflowID  string         `json:"target_workflow_id"`
	TargetRunID       string         `json:"target_run_id"`
	SenderWorkflowID  string         `json:"sender_workflow_id"`
	SenderRunID       string         `json:"sender_run_id"`
	Control           jsontext.Value `json:"control"`
	InitiatedEventID  int64          `json:"initiated_event_id"`
	NamespaceID       uuid.UUID      `json:"namespace_id"`
	ChildWorkflowOnly bool           `json:"child_workflow_only"`
}
