package client

import "github.com/hambosto/chronos/sdk/converter"

// WorkflowExecutionDescription is the SDK view of a workflow
// execution. RawResponse carries the wire status bytes (never a
// generated type, section 9.7).
type WorkflowExecutionDescription struct {
	// ID is the workflow ID.
	ID string
	// RunID is the current run ID when known.
	RunID string
	// Status is the execution status (running/closed variants).
	Status string
	// RawResponse is the raw describe payload bytes.
	RawResponse []byte
}

// HistoryEvent is one SDK-visible history event.
type HistoryEvent struct {
	// EventID is the dense event ID (I1).
	EventID int64
	// Type is the event type name.
	Type string
	// Data is the event payload.
	Data converter.Payload
}
