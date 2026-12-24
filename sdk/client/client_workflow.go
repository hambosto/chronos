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

// UpdateOptions carries one update call (section 7.6).
// RequestID is required: it is the update identity within
// the run (dedupe never crosses rollover).
type UpdateOptions struct {
	// RequestID is the required dedupe identity.
	RequestID string
	// WaitStage selects when the call returns: "accepted"
	// (default completed) or "completed".
	WaitStage string
	// Headers ride on the update record.
	Headers map[string]string
}

// UpdateResponse is the SDK view of one update outcome.
type UpdateResponse struct {
	// UpdateID is the update identity.
	UpdateID string
	// Stage is admitted/accepted/completed/rejected.
	Stage string
	// Outcome is the decoded handler result (completed only).
	Outcome any
	// Failure is the decoded handler failure (completed
	// failure and rejections).
	Failure error
	// RejectReason is the validator rejection text.
	RejectReason string
}

// UpdateWorkflow sends one update and waits for the
// configured stage (section 7.6). A validator rejection
// returns a rejected-stage response with Failure set and a
// nil error; wire/engine failures return errors.
func (c *Client) UpdateWorkflow(ctx context.Context, workflowID, name string, input any, opts UpdateOptions) (UpdateResponse, error) {
	callCtx, cancel, err := c.CallContext(ctx)
	if err != nil {
		return UpdateResponse{}, err
	}
	defer cancel()
	if workflowID == "" || name == "" || opts.RequestID == "" {
		return UpdateResponse{}, fmt.Errorf("client: workflow id, update name and request id are required: %w", ErrServer)
	}
	payload, err := c.opts.PayloadConverter.ToPayload(input)
	if err != nil {
		return UpdateResponse{}, err
	}
	resp, err := c.wire.UpdateWorkflow(callCtx, wire.UpdateRequest{
		Namespace: c.opts.Namespace, WorkflowID: workflowID,
		Name: name, InputMetadata: payload.Metadata, InputData: payload.Data,
		Identity: c.opts.Identity, RequestID: opts.RequestID,
		WaitStage: opts.WaitStage,
	})
	if err != nil {
		return UpdateResponse{}, c.TranslateError(err)
	}
	out := UpdateResponse{UpdateID: resp.UpdateID, Stage: resp.Stage, RejectReason: resp.RejectReason}
	if len(resp.OutcomeData) > 0 && (resp.Stage == "completed") {
		var value any
		if derr := c.opts.PayloadConverter.FromPayload(converter.Payload{Data: resp.OutcomeData}, &value); derr == nil {
			out.Outcome = value
		}
	}
	if len(resp.FailureData) > 0 {
		var failureText string
		if derr := c.opts.PayloadConverter.FromPayload(converter.Payload{Data: resp.FailureData}, &failureText); derr == nil && failureText != "" {
			out.Failure = fmt.Errorf("client: update failed: %s", failureText)
		} else {
			out.Failure = fmt.Errorf("client: update failed: %s", resp.FailureData)
		}
	}
	return out, nil
}

// UpdateWorkflow sends one update through this handle.
func (h *WorkflowHandle) UpdateWorkflow(ctx context.Context, name string, input any, opts UpdateOptions) (UpdateResponse, error) {
	return h.client.UpdateWorkflow(ctx, h.id, name, input, opts)
}

// PollUpdate reads one update's stage by update ID.
func (c *Client) PollUpdate(ctx context.Context, workflowID, updateID string) (UpdateResponse, error) {
	callCtx, cancel, err := c.CallContext(ctx)
	if err != nil {
		return UpdateResponse{}, err
	}
	defer cancel()
	resp, err := c.wire.PollUpdate(callCtx, c.opts.Namespace, workflowID, "", updateID)
	if err != nil {
		return UpdateResponse{}, c.TranslateError(err)
	}
	out := UpdateResponse{UpdateID: resp.UpdateID, Stage: resp.Stage, RejectReason: resp.RejectReason}
	if len(resp.FailureData) > 0 {
		out.Failure = fmt.Errorf("client: update failed: %s", resp.FailureData)
	}
	return out, nil
}

// SignalWorkflow delivers one signal through this handle.
func (h *WorkflowHandle) SignalWorkflow(ctx context.Context, name string, input any, opts SignalOptions) error {
	return h.client.SignalWorkflow(ctx, h.id, name, input, opts)
}

// QueryWorkflow runs one query against workflow state
// (section 7.6): the server dispatches or buffers it under
// its consistency rules, a worker handler answers, and the
// decoded answer lands in out (nil out only checks success).
func (c *Client) QueryWorkflow(
	ctx context.Context,
	workflowID, queryType string,
	input any,
	out any,
) error {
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
func (h *WorkflowHandle) QueryWorkflow(
	ctx context.Context,
	queryType string,
	input any,
	out any,
) error {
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
