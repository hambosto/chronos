package client

import (
	"context"
	"fmt"
	"time"

	"github.com/hambosto/chronos/sdk/converter"
	"github.com/hambosto/chronos/sdk/internal/wire"
)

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

// SignalOptions carries one signal delivery (section 7.6).
type SignalOptions struct {
	// RequestID is the transport dedupe key; retries with the
	// same ID append nothing. Empty never dedupes.
	RequestID string
	// RunID targets one run; empty resolves the current run.
	RunID string
	// Headers ride on the signal event (section 7.6).
	Headers map[string]string
	// SkipGenerateWorkflowTask appends without scheduling a
	// workflow task.
	SkipGenerateWorkflowTask bool
}

// SignalWorkflow delivers one signal to a running workflow
// (section 7.6). Delivery is at-least-once for callers; the
// server dedupes only transport retries by RequestID.
func (c *Client) SignalWorkflow(ctx context.Context, workflowID, name string, input any, opts SignalOptions) error {
	callCtx, cancel, err := c.CallContext(ctx)
	if err != nil {
		return err
	}
	defer cancel()
	if workflowID == "" || name == "" {
		return fmt.Errorf("client: workflow id and signal name are required: %w", ErrServer)
	}
	payload, err := c.opts.PayloadConverter.ToPayload(input)
	if err != nil {
		return err
	}
	return c.TranslateError(c.wire.SignalWorkflow(callCtx, wire.SignalRequest{
		Namespace: c.opts.Namespace, WorkflowID: workflowID, RunID: opts.RunID,
		Name: name, InputMetadata: payload.Metadata, InputData: payload.Data,
		Identity: c.opts.Identity, RequestID: opts.RequestID, Headers: opts.Headers,
		SkipGenerateWorkflowTask: opts.SkipGenerateWorkflowTask,
	}))
}

// SignalWorkflow delivers one signal through this handle.
func (h *WorkflowHandle) SignalWorkflow(ctx context.Context, name string, input any, opts SignalOptions) error {
	return h.client.SignalWorkflow(ctx, h.id, name, input, opts)
}

// QueryWorkflow runs one query against workflow state
// (section 7.6): the server dispatches or buffers it under
// its consistency rules, a worker handler answers, and the
// decoded answer lands in out (nil out only checks success).
func (c *Client) QueryWorkflow(ctx context.Context, workflowID, queryType string, input any, out any) error {
	callCtx, cancel, err := c.CallContext(ctx)
	if err != nil {
		return err
	}
	defer cancel()
	if workflowID == "" || queryType == "" {
		return fmt.Errorf("client: workflow id and query type are required: %w", ErrServer)
	}
	payload, err := c.opts.PayloadConverter.ToPayload(input)
	if err != nil {
		return err
	}
	metadata, data, err := c.wire.QueryWorkflow(callCtx, c.opts.Namespace, workflowID, "", queryType, payload.Metadata, payload.Data)
	if err != nil {
		return c.TranslateError(err)
	}
	if out == nil {
		return nil
	}
	return c.opts.PayloadConverter.FromPayload(converter.Payload{Metadata: metadata, Data: data}, out)
}

// QueryWorkflow runs one query through this handle (the
// current run is resolved server-side for closed handles).
func (h *WorkflowHandle) QueryWorkflow(ctx context.Context, queryType string, input any, out any) error {
	return h.client.QueryWorkflow(ctx, h.id, queryType, input, out)
}

// SignalOrStartOptions carries one atomic signal-or-start
// (section 7.6): WorkflowOptions describe the created run;
// SignalName/SignalInput describe the signal. RequestID is
// the shared transport dedupe key for start and signal.
type SignalOrStartOptions struct {
	WorkflowOptions
	// SignalName is the required signal name.
	SignalName string
	// SignalInput is the signal payload value.
	SignalInput any
	// Headers ride on both the start and signal events.
	Headers map[string]string
	// SkipGenerateWorkflowTask appends without scheduling.
	SkipGenerateWorkflowTask bool
}

// SignalOrStartWorkflow signals the current run when usable,
// else atomically starts one and signals it (section 7.6),
// returning a handle to the resulting run.
func (c *Client) SignalOrStartWorkflow(ctx context.Context, opts SignalOrStartOptions) (*WorkflowHandle, error) {
	callCtx, cancel, err := c.CallContext(ctx)
	if err != nil {
		return nil, err
	}
	defer cancel()
	if opts.ID == "" || opts.TaskQueue == "" || opts.SignalName == "" {
		return nil, fmt.Errorf("client: workflow id, task queue and signal name are required: %w", ErrServer)
	}
	var startInput converter.Payload
	switch len(opts.Args) {
	case 0:
		startInput, err = c.opts.PayloadConverter.ToPayload(nil)
	case 1:
		startInput, err = c.opts.PayloadConverter.ToPayload(opts.Args[0])
	default:
		startInput, err = c.opts.PayloadConverter.ToPayload(opts.Args)
	}
	if err != nil {
		return nil, err
	}
	signalInput, err := c.opts.PayloadConverter.ToPayload(opts.SignalInput)
	if err != nil {
		return nil, err
	}
	runID, err := c.wire.SignalOrStartWorkflow(callCtx, wire.SignalOrStartRequest{
		Namespace: c.opts.Namespace, WorkflowID: opts.ID, Name: opts.SignalName,
		InputMetadata: signalInput.Metadata, InputData: signalInput.Data,
		TaskQueue: opts.TaskQueue, WorkflowType: opts.WorkflowType,
		StartInputMetadata: startInput.Metadata, StartInputData: startInput.Data,
		RequestID: opts.RequestID, Identity: c.opts.Identity, Headers: opts.Headers,
		SkipGenerateWorkflowTask: opts.SkipGenerateWorkflowTask,
		TaskTimeoutSeconds:       int64(opts.TaskTimeout / time.Second),
		ExecutionTimeoutSeconds:  int64(opts.ExecutionTimeout / time.Second),
		RunTimeoutSeconds:        int64(opts.RunTimeout / time.Second),
		Annotations:              opts.Annotations,
		IndexedAttributes:        opts.IndexedAttributes,
	})
	if err != nil {
		return nil, c.TranslateError(err)
	}
	return &WorkflowHandle{client: c, id: opts.ID, runID: runID}, nil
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
