// Package client is the Chronos client API sketch (section 9.3/9.7).
package client

import (
	"context"
	"errors"
	"fmt"
	"time"

	"go.uber.org/zap"
)

// ErrWorkflowAlreadyStarted matches a start that collided with a running execution.
var ErrWorkflowAlreadyStarted = errors.New("workflow already started")

// ErrNamespaceNotFound matches an unknown namespace.
var ErrNamespaceNotFound = errors.New("namespace not found")

// ErrStaleTaskToken rejects completions from a superseded task attempt.
var ErrStaleTaskToken = errors.New("stale task token")

// ErrResourceExhausted matches a retryable resource-exhaustion rejection.
var ErrResourceExhausted = errors.New("resource exhausted")

// ErrServer matches any wire error without a typed Go form.
var ErrServer = errors.New("server error")

// ErrClientClosed matches use of a closed Client.
var ErrClientClosed = errors.New("client closed")

// ServerError carries a wire error detail. It unwraps to the cause, so
// context.Canceled and context.DeadlineExceeded stay detectable.
type ServerError struct {
	Code   string
	Detail string
	err    error
}

// Error returns the formatted server error.
func (e *ServerError) Error() string {
	return fmt.Sprintf("server error %s (%s): %v", e.Code, e.Detail, e.err)
}

// Unwrap returns the underlying cause.
func (e *ServerError) Unwrap() error { return e.err }

// Is reports whether target is ErrServer.
func (e *ServerError) Is(target error) bool { return target == ErrServer }

// Options configures a Client. Zero semantics are documented per field.
type Options struct {
	Namespace                    string
	Identity                     string
	Logger                       *zap.Logger   // nil means zap.NewNop()
	RPCTimeout                   time.Duration // 0 means the default cap
	SDKName                      string
	SDKVersion                   string
	ErrorWhenAlreadyStarted      bool
	DisableWorkerEnvironmentInfo bool
	WorkerHeartbeatInterval      time.Duration // 0 means the 60s default
}

// Validate reports the first invalid field combination.
func (o Options) Validate() error {
	if o.RPCTimeout < 0 {
		return errors.New("client: RPCTimeout must not be negative")
	}
	if o.WorkerHeartbeatInterval < time.Second && o.WorkerHeartbeatInterval > 0 {
		return errors.New("client: WorkerHeartbeatInterval below the 1s minimum")
	}
	return nil
}

// Client is a Chronos client. It is safe for concurrent use.
type Client struct {
	opts   Options
	logger *zap.Logger
}

// New constructs a Client. It performs no network I/O (connections are
// lazy), so it takes no context.Context.
func New(opts Options) (*Client, error) {
	if err := opts.Validate(); err != nil {
		return nil, fmt.Errorf("client options: %w", err)
	}
	logger := opts.Logger
	if logger == nil {
		logger = zap.NewNop()
	}
	return &Client{opts: opts, logger: logger}, nil
}

// Close releases client resources. It is idempotent.
func (c *Client) Close() error { return nil }

// LoadDefaultClientOptions loads Options from env and config files.
func LoadDefaultClientOptions(ctx context.Context) (Options, error) {
	if err := ctx.Err(); err != nil {
		return Options{}, fmt.Errorf("load client options: %w", err)
	}
	return Options{}, nil
}

// MustLoadDefaultClientOptions is LoadDefaultClientOptions that panics
// on error. It is one of the few panicking functions in the public API.
func MustLoadDefaultClientOptions(ctx context.Context) Options {
	opts, err := LoadDefaultClientOptions(ctx)
	if err != nil {
		panic(err)
	}
	return opts
}

// WorkflowOptions starts one workflow execution.
type WorkflowOptions struct {
	ID        string
	Type      string
	TaskQueue string
	Args      []any
}

// WorkflowHandle refers to one workflow execution.
type WorkflowHandle struct {
	id         string
	runID      string
	firstRunID string
}

// ID returns the workflow ID.
func (h *WorkflowHandle) ID() string { return h.id }

// RunID returns the current run ID.
func (h *WorkflowHandle) RunID() string { return h.runID }

// FirstExecutionRunID returns the first execution's run ID.
func (h *WorkflowHandle) FirstExecutionRunID() string { return h.firstRunID }

// Result is a workflow's terminal outcome payload.
type Result struct {
	Payload []byte
}

// Get waits for the workflow result.
func (h *WorkflowHandle) Get(ctx context.Context) (Result, error) { return Result{}, nil }

// Cancel requests cooperative cancellation.
func (h *WorkflowHandle) Cancel(ctx context.Context) error { return nil }

// Signal delivers one signal to the workflow.
func (h *WorkflowHandle) Signal(ctx context.Context, name string, arg any) error { return nil }

// Description is the SDK view of a workflow execution. RawResponse is
// protojson bytes, never a generated type (section 9.7).
type Description struct {
	ID          string
	RunID       string
	Status      string
	RawResponse []byte
}

// ExecuteWorkflow starts a workflow and returns its handle.
func (c *Client) ExecuteWorkflow(ctx context.Context, opts WorkflowOptions) *WorkflowHandle {
	return &WorkflowHandle{id: opts.ID}
}

// Workflow returns a handle for an existing execution.
func (c *Client) Workflow(ctx context.Context, workflowID string) *WorkflowHandle {
	return &WorkflowHandle{id: workflowID}
}

// DescribeWorkflow returns the SDK description of one execution.
func (c *Client) DescribeWorkflow(ctx context.Context, workflowID string) (Description, error) {
	return Description{ID: workflowID}, nil
}

// CompleteActivityByID completes a Direct Activity by workflow and activity ID.
func (c *Client) CompleteActivityByID(ctx context.Context, workflowID, activityID string, err error) error {
	return nil
}
