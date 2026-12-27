// Package client is the public Chronos client (section 17.1):
// lazy Connect client construction, workflow start/describe/
// history, and typed errors. It imports generated api types only
// at the transport edge; the public surface speaks Chronos values
// (section 9.7 wire-leakage rule).
package client

import (
	"cmp"
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"maps"
	"sync"
	"time"

	"go.uber.org/zap"

	"github.com/hambosto/chronos/sdk/converter"
	"github.com/hambosto/chronos/sdk/internal/wire"
)

// Client is a Chronos client. It is safe for concurrent use;
// construction performs no network I/O (the Connect clients are
// built lazily on first use by the wire layer, section 9/17).
type Client struct {
	logger *zap.Logger
	wire   *wire.Wire
	opts   Options
	mu     sync.Mutex
	closed bool
}

// StatusCanceled and StatusCompleted are wire status strings (section 7.2).
const (
	StatusCanceled  = "canceled"
	StatusCompleted = "completed"
)

// PollInterval is the handle Get poll cadence.
const PollInterval = 100 * time.Millisecond

// New constructs a Client over opts. It performs no network I/O.
// Options ride by value (§9.3): caller mutation after New
// cannot race the client.
//
//nolint:gocritic // hugeParam: by-value is the §9.3 contract (pointer form was reverted deliberately)
func New(opts Options) (*Client, error) {
	if err := opts.Validate(); err != nil {
		return nil, fmt.Errorf("client options: %w", err)
	}
	opts.Host = cmp.Or(opts.Host, "localhost:7233")
	opts.Namespace = cmp.Or(opts.Namespace, "default")
	if opts.PayloadConverter == nil {
		opts.PayloadConverter = converter.NewJSONConverter()
	}
	if opts.FailureConverter == nil {
		opts.FailureConverter = converter.NewJSONConverter()
	}
	// Clone caller maps: the transport ranges Headers on every
	// RPC; a caller mutating its map concurrently would race.
	opts.Headers = maps.Clone(opts.Headers)
	logger := opts.Logger
	if logger == nil {
		logger = zap.NewNop()
	}
	// The wire layer's clients build lazily on first RPC
	// (section 9: no I/O at New); constructing the Wire value
	// here is allocation only.
	return &Client{
		opts:   opts,
		logger: logger,
		wire: wire.New(wire.Options{
			Host:     opts.Host,
			APIKey:   opts.APIKey,
			Identity: opts.Identity,
			Headers:  opts.Headers,
			UseTLS:   opts.UseTLS,
		}),
	}, nil
}

// Host returns the configured server address.
func (c *Client) Host() string { return c.opts.Host }

// Namespace returns the configured default namespace.
func (c *Client) Namespace() string { return c.opts.Namespace }

// Identity returns the configured identity (may be empty).
func (c *Client) Identity() string { return c.opts.Identity }

// Converter returns the payload converter in use.
func (c *Client) Converter() converter.PayloadConverter { return c.opts.PayloadConverter }

// Close releases client resources. It is idempotent; later calls
// fail with ErrClientClosed.
func (c *Client) Close() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.closed = true
	return nil
}

// CallContext applies the configured RPC timeout cap.
func (c *Client) CallContext(ctx context.Context) (context.Context, context.CancelFunc, error) {
	if ctx == nil {
		return nil, nil, ErrContextRequired
	}
	c.mu.Lock()
	closed := c.closed
	c.mu.Unlock()
	if closed {
		return nil, nil, ErrClientClosed
	}
	if c.opts.RPCTimeout > 0 {
		timedCtx, cancel := context.WithTimeout(ctx, c.opts.RPCTimeout)
		return timedCtx, cancel, nil
	}
	cancelCtx, cancel := context.WithCancel(ctx)
	return cancelCtx, cancel, nil
}

// TranslateError maps wire errors to SDK sentinels/types (section 9):
// precondition+stale detail become ErrStaleTaskToken, already-
// exists becomes ErrWorkflowAlreadyStarted, and everything else
// becomes ServerError preserving ctx causes.
func (c *Client) TranslateError(err error) error {
	if err == nil {
		return nil
	}
	if wireErr, ok := errors.AsType[*wire.Error](err); ok {
		switch wireErr.Code {
		case "already_exists":
			return fmt.Errorf("client: %w: %s", ErrWorkflowAlreadyStarted, wireErr.Message)
		case "failed_precondition":
			if wireErr.Message == "stale workflow task token" {
				return fmt.Errorf("client: %w: %s", ErrStaleTaskToken, wireErr.Message)
			}
			return &ServerError{
				Code:   wireErr.Code,
				Detail: wireErr.Message,
				Cause:  err,
			}
		case "not_found":
			if wireErr.Message == "namespace not found" {
				return fmt.Errorf("client: %w: %s", ErrNamespaceNotFound, wireErr.Message)
			}
			return fmt.Errorf("client: %w: %s", ErrExecutionNotFound, wireErr.Message)
		case "resource_exhausted":
			return fmt.Errorf("client: %w: %s", ErrResourceExhausted, wireErr.Message)
		default:
			return &ServerError{
				Code:   wireErr.Code,
				Detail: wireErr.Message,
				Cause:  err,
			}
		}
	}
	// Context errors keep their identity under ServerError.Unwrap
	// (section 9.7: context.Canceled/DeadlineExceeded stay
	// detectable through the wrapper).
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return &ServerError{
			Code:   StatusCanceled,
			Detail: err.Error(),
			Cause:  err,
		}
	}
	return &ServerError{
		Code:   "unknown",
		Detail: err.Error(),
		Cause:  err,
	}
}

// RetryPolicy carries one workflow retry policy (Appendix B;
// §69(4) attempt counting: maximum_attempts counts the first
// try, 0 = unlimited).
type RetryPolicy struct {
	NonRetryableErrorTypes []string
	InitialInterval        time.Duration
	BackoffCoefficient     float64
	MaximumInterval        time.Duration
	MaximumAttempts        int32
}

// WorkflowOptions carries one workflow start (section 9).
type WorkflowOptions struct {
	Annotations       map[string]string
	IndexedAttributes map[string]string
	RetryPolicy       *RetryPolicy
	ID                string
	TaskQueue         string
	WorkflowType      string
	RequestID         string
	Args              []any
	TaskTimeout       time.Duration
	ExecutionTimeout  time.Duration
	RunTimeout        time.Duration
}

// RetryPolicyWire converts the client retry policy to wire
// form (nil preserves no-policy).
func RetryPolicyWire(policy *RetryPolicy) *wire.RetryPolicy {
	if policy == nil {
		return nil
	}
	return &wire.RetryPolicy{
		InitialIntervalNs:      int64(policy.InitialInterval),
		BackoffCoefficient:     policy.BackoffCoefficient,
		MaximumIntervalNs:      int64(policy.MaximumInterval),
		MaximumAttempts:        policy.MaximumAttempts,
		NonRetryableErrorTypes: policy.NonRetryableErrorTypes,
	}
}

// WorkflowHandle identifies one started execution.
type WorkflowHandle struct {
	client              *Client
	firstExecutionRunID string
	id                  string
	runID               string
	started             bool
}

// ID returns the workflow ID.
func (h *WorkflowHandle) ID() string { return h.id }

// RunID returns the run ID (empty until the start completes).
func (h *WorkflowHandle) RunID() string { return h.runID }

// FirstExecutionRunID returns the chain head run ID when known
// (populated from describe; empty for fresh handles).
func (h *WorkflowHandle) FirstExecutionRunID() string { return h.firstExecutionRunID }

// StartedNow reports whether this handle came from a fresh
// insert (upstream StartWorkflowExecutionResponse.Started:
// false on dedupe/use-existing returns).
func (h *WorkflowHandle) StartedNow() bool { return h.started }

// Get completes when the workflow closes and decodes its result
// into out (M2.4 core: result rides the terminal event's data;
// a failed/canceled close returns the typed error).
func (h *WorkflowHandle) Get(ctx context.Context, out any) error {
	if ctx == nil {
		return ErrContextRequired
	}
	// Poll describe until closed or ctx ends. M2.4 polls at a
	// bounded cadence; SSE live updates land with the UI (M9).
	ticker := time.NewTicker(PollInterval)
	defer ticker.Stop()
	for {
		desc, err := h.client.DescribeWorkflow(ctx, h.id)
		if err != nil {
			return err
		}
		switch desc.Status {
		case StatusCompleted:
			history, err := h.client.GetHistory(ctx, h.id)
			if err != nil {
				return err
			}
			for _, event := range history {
				if event.Type != "ExecutionCompleted" {
					continue
				}
				// The completion event stores {"result": <payload>};
				// unwrap (raw, no re-marshal) before decoding.
				raw := event.Data
				var envelope struct {
					Result jsontext.Value `json:"result"`
				}
				if err := json.Unmarshal(raw.Data, &envelope); err == nil && envelope.Result != nil {
					if err := h.client.opts.PayloadConverter.FromPayload(
						converter.Payload{
							Metadata: raw.Metadata,
							Data:     envelope.Result,
						}, out); err != nil {
						return fmt.Errorf("client: decode result: %w", err)
					}
					return nil
				}
				if err := h.client.opts.PayloadConverter.FromPayload(raw, out); err != nil {
					return fmt.Errorf("client: decode result: %w", err)
				}
				return nil
			}
			return nil
		case "failed":
			return &ApplicationError{
				Type:    "WorkflowFailed",
				Message: "workflow execution failed",
			}
		case "timed_out":
			return &TimeoutError{TimeoutType: desc.Status}
		case StatusCanceled, "terminated":
			return &CanceledError{Details: desc.Status}
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("client: get: %w", ctx.Err())
		case <-ticker.C:
		}
	}
}

// ExecuteWorkflow starts a workflow and returns its handle. The
// start itself is synchronous (the server round-trip completes
// before returning); the handle's Get observes completion.
func (c *Client) ExecuteWorkflow(ctx context.Context, opts *WorkflowOptions) (*WorkflowHandle, error) {
	callCtx, cancel, err := c.CallContext(ctx)
	if err != nil {
		return nil, err
	}
	defer cancel()
	if opts.ID == "" || opts.TaskQueue == "" {
		return nil, fmt.Errorf("client: workflow id and task queue are required: %w", ErrServer)
	}
	// Marshal args into the single input payload the engine
	// stores (first arg as-is, multiple wrapped).
	var input converter.Payload
	switch len(opts.Args) {
	case 0:
		input, err = c.opts.PayloadConverter.ToPayload(nil)
	case 1:
		input, err = c.opts.PayloadConverter.ToPayload(opts.Args[0])
	default:
		input, err = c.opts.PayloadConverter.ToPayload(opts.Args)
	}
	if err != nil {
		return nil, fmt.Errorf("execute workflow: %w", err)
	}
	runID, firstRunID, started, err := c.wire.StartWorkflow(callCtx, &wire.StartRequest{
		Namespace:               c.opts.Namespace,
		WorkflowID:              opts.ID,
		TaskQueue:               opts.TaskQueue,
		WorkflowType:            opts.WorkflowType,
		InputMetadata:           input.Metadata,
		InputData:               input.Data,
		RequestID:               opts.RequestID,
		Identity:                c.opts.Identity,
		TaskTimeoutSeconds:      int64(opts.TaskTimeout / time.Second),
		ExecutionTimeoutSeconds: int64(opts.ExecutionTimeout / time.Second),
		RunTimeoutSeconds:       int64(opts.RunTimeout / time.Second),
		Annotations:             opts.Annotations,
		IndexedAttributes:       opts.IndexedAttributes,
		RetryPolicy:             RetryPolicyWire(opts.RetryPolicy),
	})
	if err != nil {
		return nil, c.TranslateError(err)
	}
	return &WorkflowHandle{
		client:              c,
		id:                  opts.ID,
		runID:               runID,
		firstExecutionRunID: firstRunID,
		started:             started,
	}, nil
}

// Workflow returns a handle for an existing execution by ID
// (no network I/O; the run ID resolves on first use).
func (c *Client) Workflow(_ context.Context, workflowID string) *WorkflowHandle {
	return &WorkflowHandle{
		client: c,
		id:     workflowID,
	}
}

// DescribeWorkflow returns the SDK description of one execution.
func (c *Client) DescribeWorkflow(ctx context.Context, workflowID string) (WorkflowExecutionDescription, error) {
	callCtx, cancel, err := c.CallContext(ctx)
	if err != nil {
		return WorkflowExecutionDescription{}, err
	}
	defer cancel()
	// Run ID is unknown here; describe by workflow ID resolves
	// the current run server-side via the empty run_id handling
	// in the gateway (M2.4: current-run lookup).
	result, err := c.wire.DescribeWorkflowFull(callCtx, c.opts.Namespace, workflowID)
	if err != nil {
		return WorkflowExecutionDescription{}, c.TranslateError(err)
	}
	return WorkflowExecutionDescription{
		ID:                  result.WorkflowID,
		RunID:               result.RunID,
		FirstExecutionRunID: result.FirstExecutionRunID,
		Status:              result.Status,
		RawResponse:         result.Raw,
	}, nil
}

// GetHistory returns one execution's dense history as SDK events.
func (c *Client) GetHistory(ctx context.Context, workflowID string) ([]HistoryEvent, error) {
	callCtx, cancel, err := c.CallContext(ctx)
	if err != nil {
		return nil, err
	}
	defer cancel()
	wireEvents, err := c.wire.GetHistory(callCtx, c.opts.Namespace, workflowID)
	if err != nil {
		return nil, c.TranslateError(err)
	}
	events := make([]HistoryEvent, 0, len(wireEvents))
	for _, event := range wireEvents {
		events = append(events, HistoryEvent{
			Type:    event.Type,
			EventID: event.EventID,
			Data: converter.Payload{
				Metadata: event.Metadata,
				Data:     event.Data,
			},
		})
	}
	return events, nil
}
