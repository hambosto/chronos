package client

import (
	"cmp"
	"context"
	"fmt"
	"time"

	"github.com/hambosto/chronos/sdk/converter"
	"github.com/hambosto/chronos/sdk/internal/wire"
)

// WorkflowExecutionDescription is the SDK view of a workflow
// execution. RawResponse carries the wire describe bytes
// (protojson of the describe response, never a generated type,
// section 9.7).
type WorkflowExecutionDescription struct {
	// ID is the workflow ID.
	ID string
	// RunID is the current run ID when known.
	RunID string
	// FirstExecutionRunID is the chain head run ID.
	FirstExecutionRunID string
	// Status is the execution status (running/closed variants).
	Status string
	// RawResponse is the raw describe payload bytes.
	RawResponse []byte
}

// SignalOptions carries one signal delivery (section 7.6).
type SignalOptions struct {
	Headers                  map[string]string
	RequestID                string
	RunID                    string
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
		return fmt.Errorf("signal workflow: %w", err)
	}
	return c.TranslateError(c.wire.SignalWorkflow(callCtx, &wire.SignalRequest{
		Namespace:                c.opts.Namespace,
		WorkflowID:               workflowID,
		RunID:                    opts.RunID,
		Name:                     name,
		InputMetadata:            payload.Metadata,
		InputData:                payload.Data,
		Identity:                 c.opts.Identity,
		RequestID:                opts.RequestID,
		Headers:                  opts.Headers,
		SkipGenerateWorkflowTask: opts.SkipGenerateWorkflowTask,
	}))
}

// UpdateOptions carries one update call (section 7.6).
// RequestID is required: it is the update identity within
// the run (dedupe never crosses rollover).
type UpdateOptions struct {
	Headers   map[string]string
	RequestID string
	RunID     string
	WaitStage string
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
		return UpdateResponse{}, fmt.Errorf("update workflow: %w", err)
	}
	resp, err := c.wire.UpdateWorkflow(callCtx, &wire.UpdateRequest{
		Namespace:     c.opts.Namespace,
		WorkflowID:    workflowID,
		RunID:         opts.RunID,
		Name:          name,
		InputMetadata: payload.Metadata,
		InputData:     payload.Data,
		Identity:      c.opts.Identity,
		RequestID:     opts.RequestID,
		WaitStage:     opts.WaitStage,
	})
	if err != nil {
		return UpdateResponse{}, c.TranslateError(err)
	}
	out := UpdateResponse{
		UpdateID:     resp.UpdateID,
		Stage:        resp.Stage,
		RejectReason: resp.RejectReason,
	}
	if len(resp.OutcomeData) > 0 && (resp.Stage == StatusCompleted) {
		var value any
		if derr := c.opts.PayloadConverter.FromPayload(converter.Payload{Data: resp.OutcomeData}, &value); derr == nil {
			out.Outcome = value
		}
	}
	if len(resp.FailureData) > 0 {
		var failureText string
		if derr := c.opts.PayloadConverter.FromPayload(converter.Payload{Data: resp.FailureData}, &failureText); derr == nil && failureText != "" {
			out.Failure = fmt.Errorf("%w: %s", ErrUpdateFailed, failureText)
		} else {
			out.Failure = fmt.Errorf("%w: %s", ErrUpdateFailed, resp.FailureData)
		}
	}
	return out, nil
}

// UpdateWorkflow sends one update through this handle,
// threading the handle run ID (§7.6 run-targeted updates).
func (h *WorkflowHandle) UpdateWorkflow(ctx context.Context, name string, input any, opts UpdateOptions) (UpdateResponse, error) {
	opts.RunID = cmp.Or(opts.RunID, h.runID)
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
	out := UpdateResponse{
		UpdateID:     resp.UpdateID,
		Stage:        resp.Stage,
		RejectReason: resp.RejectReason,
	}
	if len(resp.FailureData) > 0 {
		out.Failure = fmt.Errorf("%w: %s", ErrUpdateFailed, resp.FailureData)
	}
	return out, nil
}

// CancelOptions carries one client cancel (section 7.8):
// RunID empty targets the current run; a first-run ID targets
// the chain's current run (section 7.8 first-run targeting).
type CancelOptions struct {
	RunID               string
	FirstExecutionRunID string
	Reason              string
}

// TerminateOptions carries one client terminate (section 7.8):
// Reason is REQUIRED (empty fails client-side); Details
// optional.
type TerminateOptions struct {
	RunID               string
	FirstExecutionRunID string
	Reason              string
	Details             string
}

// CancelWorkflow requests cooperative cancellation of one
// workflow (section 7.8): the workflow observes ctx.Done()
// and cleans up; it may still complete successfully.
func (c *Client) CancelWorkflow(ctx context.Context, workflowID string, opts CancelOptions) error {
	callCtx, cancel, err := c.CallContext(ctx)
	if err != nil {
		return err
	}
	defer cancel()
	if workflowID == "" {
		return fmt.Errorf("client: workflow id is required: %w", ErrServer)
	}
	return c.TranslateError(c.wire.CancelWorkflow(callCtx, &wire.CancelWorkflowRequest{
		Namespace:           c.opts.Namespace,
		WorkflowID:          workflowID,
		RunID:               opts.RunID,
		FirstExecutionRunID: opts.FirstExecutionRunID,
		Reason:              opts.Reason,
	}))
}

// TerminateWorkflow forcefully closes one workflow (section
// 7.8): pending tasks/timers delete, the parent notifies.
func (c *Client) TerminateWorkflow(ctx context.Context, workflowID string, opts TerminateOptions) error {
	callCtx, cancel, err := c.CallContext(ctx)
	if err != nil {
		return err
	}
	defer cancel()
	if workflowID == "" {
		return fmt.Errorf("client: workflow id is required: %w", ErrServer)
	}
	if opts.Reason == "" {
		return fmt.Errorf("client: terminate reason is required: %w", ErrServer)
	}
	return c.TranslateError(c.wire.TerminateWorkflow(callCtx, &wire.TerminateWorkflowRequest{
		Namespace:           c.opts.Namespace,
		WorkflowID:          workflowID,
		RunID:               opts.RunID,
		FirstExecutionRunID: opts.FirstExecutionRunID,
		Reason:              opts.Reason,
		Details:             opts.Details,
	}))
}

// CancelWorkflow requests cancellation through this handle.
func (h *WorkflowHandle) CancelWorkflow(ctx context.Context, opts CancelOptions) error {
	return h.client.CancelWorkflow(ctx, h.id, opts)
}

// TerminateWorkflow terminates through this handle.
func (h *WorkflowHandle) TerminateWorkflow(ctx context.Context, opts TerminateOptions) error {
	return h.client.TerminateWorkflow(ctx, h.id, opts)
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
	return c.QueryWorkflowRun(ctx, workflowID, "", queryType, input, out)
}

// QueryWorkflowRun runs one query against a specific run
// (empty runID resolves the current run, §7.6).
func (c *Client) QueryWorkflowRun(
	ctx context.Context,
	workflowID, runID, queryType string,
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
		return fmt.Errorf("query workflow: %w", err)
	}
	metadata, data, rejectedStatus, err := c.wire.QueryWorkflow(callCtx, c.opts.Namespace, workflowID, runID, queryType, payload.Metadata, payload.Data)
	if err != nil {
		return c.TranslateError(err)
	}
	if rejectedStatus != "" {
		return &QueryRejectedError{Status: rejectedStatus}
	}
	if out == nil {
		return nil
	}
	if err := c.opts.PayloadConverter.FromPayload(converter.Payload{
		Metadata: metadata,
		Data:     data,
	}, out); err != nil {
		return fmt.Errorf("query workflow: %w", err)
	}
	return nil
}

// QueryWorkflow runs one query through this handle,
// threading the handle run ID (§7.6).
func (h *WorkflowHandle) QueryWorkflow(
	ctx context.Context,
	queryType string,
	input any,
	out any,
) error {
	return h.client.QueryWorkflowRun(ctx, h.id, h.runID, queryType, input, out)
}

// SignalOrStartOptions carries one atomic signal-or-start
// (section 7.6): WorkflowOptions describe the created run;
// SignalName/SignalInput describe the signal. RequestID is
// the shared transport dedupe key for start and signal.
type SignalOrStartOptions struct {
	SignalInput              any
	Headers                  map[string]string
	SignalName               string
	Workflow                 WorkflowOptions
	SkipGenerateWorkflowTask bool
}

// SignalOrStartWorkflow signals the current run when usable,
// else atomically starts one and signals it (section 7.6),
// returning a handle to the resulting run.
func (c *Client) SignalOrStartWorkflow(ctx context.Context, opts *SignalOrStartOptions) (*WorkflowHandle, error) {
	callCtx, cancel, err := c.CallContext(ctx)
	if err != nil {
		return nil, err
	}
	defer cancel()
	if opts.Workflow.ID == "" || opts.Workflow.TaskQueue == "" || opts.SignalName == "" {
		return nil, fmt.Errorf("client: workflow id, task queue and signal name are required: %w", ErrServer)
	}
	var startInput converter.Payload
	switch len(opts.Workflow.Args) {
	case 0:
		startInput, err = c.opts.PayloadConverter.ToPayload(nil)
	case 1:
		startInput, err = c.opts.PayloadConverter.ToPayload(opts.Workflow.Args[0])
	default:
		startInput, err = c.opts.PayloadConverter.ToPayload(opts.Workflow.Args)
	}
	if err != nil {
		return nil, fmt.Errorf("signal or start workflow: %w", err)
	}
	signalInput, err := c.opts.PayloadConverter.ToPayload(opts.SignalInput)
	if err != nil {
		return nil, fmt.Errorf("signal or start workflow: %w", err)
	}
	runID, firstRunID, started, err := c.wire.SignalOrStartWorkflow(callCtx, &wire.SignalOrStartRequest{
		Namespace:                c.opts.Namespace,
		WorkflowID:               opts.Workflow.ID,
		Name:                     opts.SignalName,
		InputMetadata:            signalInput.Metadata,
		InputData:                signalInput.Data,
		TaskQueue:                opts.Workflow.TaskQueue,
		WorkflowType:             opts.Workflow.WorkflowType,
		StartInputMetadata:       startInput.Metadata,
		StartInputData:           startInput.Data,
		RequestID:                opts.Workflow.RequestID,
		Identity:                 c.opts.Identity,
		Headers:                  opts.Headers,
		SkipGenerateWorkflowTask: opts.SkipGenerateWorkflowTask,
		TaskTimeoutSeconds:       int64(opts.Workflow.TaskTimeout / time.Second),
		ExecutionTimeoutSeconds:  int64(opts.Workflow.ExecutionTimeout / time.Second),
		RunTimeoutSeconds:        int64(opts.Workflow.RunTimeout / time.Second),
		Annotations:              opts.Workflow.Annotations,
		IndexedAttributes:        opts.Workflow.IndexedAttributes,
	})
	if err != nil {
		return nil, c.TranslateError(err)
	}
	return &WorkflowHandle{
		client:              c,
		id:                  opts.Workflow.ID,
		runID:               runID,
		firstExecutionRunID: firstRunID,
		started:             started,
	}, nil
}

// HistoryEvent is one SDK-visible history event.
type HistoryEvent struct {
	Type    string
	Data    converter.Payload
	EventID int64
}
