package client

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"sync"
	"time"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connecthttp"
	chronos "github.com/hambosto/chronos/api/chronos"
	chronosconnect "github.com/hambosto/chronos/api/chronos/chronosconnect"
	"github.com/hambosto/chronos/sdk/converter"
	"go.uber.org/zap"
)

// Client is a Chronos client. It is safe for concurrent use;
// construction performs no network I/O (the Connect clients are
// built lazily on first use, section 9).
type Client struct {
	opts     Options
	logger   *zap.Logger
	once     sync.Once
	workflow chronosconnect.WorkflowServiceClient
	worker   chronosconnect.WorkerServiceClient
	http     *http.Client
	closed   bool
	mu       sync.Mutex
}

// New constructs a Client over opts. It performs no network I/O.
func New(opts Options) (*Client, error) {
	if err := opts.Validate(); err != nil {
		return nil, fmt.Errorf("client options: %w", err)
	}
	if opts.Host == "" {
		opts.Host = "localhost:7233"
	}
	if opts.Namespace == "" {
		opts.Namespace = "default"
	}
	if opts.PayloadConverter == nil {
		opts.PayloadConverter = converter.NewJSONConverter()
	}
	if opts.FailureConverter == nil {
		opts.FailureConverter = converter.NewJSONConverter()
	}
	logger := opts.Logger
	if logger == nil {
		logger = zap.NewNop()
	}
	return &Client{opts: opts, logger: logger}, nil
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

// clients lazily builds the generated Connect clients over one
// HTTP client carrying auth/identity headers (section 9: lazy
// construction, no I/O at New).
func (c *Client) clients() (chronosconnect.WorkflowServiceClient, chronosconnect.WorkerServiceClient) {
	c.once.Do(func() {
		transport := &headerTransport{
			base: http.DefaultTransport,
			opts: c.opts,
		}
		c.http = &http.Client{Transport: transport}
		transport2 := connecthttp.NewTransport(c.http, "http://"+c.opts.Host)
		connectClient := connect.NewClient(transport2)
		c.workflow = chronosconnect.NewWorkflowServiceClient(connectClient)
		c.worker = chronosconnect.NewWorkerServiceClient(connectClient)
	})
	return c.workflow, c.worker
}

// callCtx applies the configured RPC timeout cap.
func (c *Client) callCtx(ctx context.Context) (context.Context, context.CancelFunc, error) {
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

// translate maps wire errors to SDK sentinels/types (section 9):
// precondition+stale detail become ErrStaleTaskToken, already-
// exists becomes ErrWorkflowAlreadyStarted, and everything else
// becomes ServerError preserving ctx causes.
func translate(err error) error {
	if err == nil {
		return nil
	}
	if connectErr, ok := errors.AsType[*connect.Error](err); ok {
		switch connectErr.Code() {
		case connect.CodeAlreadyExists:
			return fmt.Errorf("client: %w: %s", ErrWorkflowAlreadyStarted, connectErr.Message())
		case connect.CodeFailedPrecondition:
			if connectErr.Message() == "stale workflow task token" {
				return fmt.Errorf("client: %w: %s", ErrStaleTaskToken, connectErr.Message())
			}
			return &ServerError{Code: connectErr.Code().String(), Detail: connectErr.Message(), Cause: err}
		case connect.CodeNotFound:
			if connectErr.Message() == "namespace not found" {
				return fmt.Errorf("client: %w: %s", ErrNamespaceNotFound, connectErr.Message())
			}
			return fmt.Errorf("client: %w: %s", ErrExecutionNotFound, connectErr.Message())
		case connect.CodeResourceExhausted:
			return fmt.Errorf("client: %w: %s", ErrResourceExhausted, connectErr.Message())
		case connect.CodeCanceled, connect.CodeUnknown, connect.CodeInvalidArgument,
			connect.CodeDeadlineExceeded, connect.CodePermissionDenied, connect.CodeAborted,
			connect.CodeOutOfRange, connect.CodeUnimplemented, connect.CodeInternal,
			connect.CodeUnavailable, connect.CodeDataLoss, connect.CodeUnauthenticated:
			return &ServerError{Code: connectErr.Code().String(), Detail: connectErr.Message(), Cause: err}
		default:
			return &ServerError{Code: connectErr.Code().String(), Detail: connectErr.Message(), Cause: err}
		}
	}
	if isContextError(err) {
		return &ServerError{Code: "canceled", Detail: err.Error(), Cause: err}
	}
	return &ServerError{Code: "unknown", Detail: err.Error(), Cause: err}
}

// headerTransport injects bearer/identity/custom headers on every
// request (no header is ever dropped silently).
type headerTransport struct {
	base http.RoundTripper
	opts Options
}

// RoundTrip clones the request and stamps the configured headers.
func (t *headerTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	cloned := req.Clone(req.Context())
	if t.opts.APIKey != "" {
		cloned.Header.Set("Authorization", "Bearer "+t.opts.APIKey)
	}
	if t.opts.Identity != "" {
		cloned.Header.Set("X-Chronos-Identity", t.opts.Identity)
	}
	for key, value := range t.opts.Headers {
		cloned.Header.Set(key, value)
	}
	return t.base.RoundTrip(cloned)
}

// WorkflowOptions carries one workflow start (section 9).
type WorkflowOptions struct {
	// ID is the workflow ID (required).
	ID string
	// TaskQueue is the target queue (required).
	TaskQueue string
	// WorkflowType is the registered workflow name; empty means
	// the source function's name.
	WorkflowType string
	// Args are the workflow input values (one payload each,
	// converted by the client's payload converter).
	Args []any
	// RequestID is the transport idempotency key; empty mints
	// none (the server then never dedupes).
	RequestID string
	// TaskTimeout bounds one workflow task; 0 means the server
	// default (10s, capped 120s at the engine).
	TaskTimeout time.Duration
}

// WorkflowHandle identifies one started execution.
type WorkflowHandle struct {
	client *Client
	id     string
	runID  string
}

// ID returns the workflow ID.
func (h *WorkflowHandle) ID() string { return h.id }

// RunID returns the run ID (empty until the start completes).
func (h *WorkflowHandle) RunID() string { return h.runID }

// Get completes when the workflow closes and decodes its result
// into out (M2.4 core: result rides the terminal event's data;
// a failed/canceled close returns the typed error).
func (h *WorkflowHandle) Get(ctx context.Context, out any) error {
	if ctx == nil {
		return ErrContextRequired
	}
	// Poll describe until closed or ctx ends. M2.4 polls at a
	// bounded cadence; SSE live updates land with the UI (M9).
	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()
	for {
		desc, err := h.client.DescribeWorkflow(ctx, h.id)
		if err != nil {
			return err
		}
		switch desc.Status {
		case "completed":
			history, err := h.client.GetHistory(ctx, h.id)
			if err != nil {
				return err
			}
			for _, event := range history {
				if event.Type == "WorkflowExecutionCompleted" {
					// The completion event stores {"result": <payload>};
					// unwrap before decoding into the caller's out.
					var envelope struct {
						Result converter.Payload `json:"result"`
					}
					raw := event.Data
					_ = envelope
					var generic map[string]any
					if err := json.Unmarshal(raw.Data, &generic); err == nil {
						if resultRaw, ok := generic["result"]; ok {
							resultBytes, marshalErr := json.Marshal(resultRaw)
							if marshalErr != nil {
								return fmt.Errorf("client: encode completion result: %w", marshalErr)
							}
							return h.client.opts.PayloadConverter.FromPayload(
								converter.Payload{Metadata: raw.Metadata, Data: resultBytes}, out)
						}
					}
					return h.client.opts.PayloadConverter.FromPayload(raw, out)
				}
			}
			return nil
		case "failed":
			return &ApplicationError{Type: "WorkflowFailed", Message: "workflow execution failed"}
		case "canceled", "terminated", "timed_out":
			return &CanceledError{Details: desc.Status}
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
		}
	}
}

// ExecuteWorkflow starts a workflow and returns its handle. The
// start itself is synchronous (the server round-trip completes
// before returning); the handle's Get observes completion.
func (c *Client) ExecuteWorkflow(ctx context.Context, opts WorkflowOptions) (*WorkflowHandle, error) {
	callCtx, cancel, err := c.callCtx(ctx)
	if err != nil {
		return nil, err
	}
	defer cancel()
	if opts.ID == "" || opts.TaskQueue == "" {
		return nil, fmt.Errorf("client: workflow id and task queue are required: %w", ErrServer)
	}
	input, err := c.argsPayload(opts.Args)
	if err != nil {
		return nil, err
	}
	workflowClient, _ := c.clients()
	resp, err := workflowClient.StartWorkflow(callCtx, &chronos.StartWorkflowRequest{
		Namespace:          c.opts.Namespace,
		WorkflowId:         opts.ID,
		TaskQueue:          opts.TaskQueue,
		WorkflowType:       opts.WorkflowType,
		Input:              payloadToWire(input),
		RequestId:          opts.RequestID,
		Identity:           c.opts.Identity,
		TaskTimeoutSeconds: int64(opts.TaskTimeout / time.Second),
	})
	if err != nil {
		return nil, translate(err)
	}
	return &WorkflowHandle{client: c, id: opts.ID, runID: resp.GetRunId()}, nil
}

// Workflow returns a handle for an existing execution by ID (no
// network I/O; the run ID resolves on first use).
func (c *Client) Workflow(ctx context.Context, workflowID string) *WorkflowHandle {
	return &WorkflowHandle{client: c, id: workflowID}
}

// DescribeWorkflow returns the SDK description of one execution.
func (c *Client) DescribeWorkflow(ctx context.Context, workflowID string) (WorkflowExecutionDescription, error) {
	callCtx, cancel, err := c.callCtx(ctx)
	if err != nil {
		return WorkflowExecutionDescription{}, err
	}
	defer cancel()
	workflowClient, _ := c.clients()
	// Run ID is unknown here; describe by workflow ID resolves
	// the current run server-side via the empty run_id handling
	// in the gateway (M2.4: current-run lookup).
	resp, err := workflowClient.DescribeWorkflow(callCtx, &chronos.DescribeWorkflowRequest{
		Namespace: c.opts.Namespace, WorkflowId: workflowID,
	})
	if err != nil {
		return WorkflowExecutionDescription{}, translate(err)
	}
	return WorkflowExecutionDescription{
		ID: workflowID, Status: resp.GetStatus(),
		RawResponse: []byte(resp.GetStatus()),
	}, nil
}

// GetHistory returns one execution's dense history as SDK events.
func (c *Client) GetHistory(ctx context.Context, workflowID string) ([]HistoryEvent, error) {
	callCtx, cancel, err := c.callCtx(ctx)
	if err != nil {
		return nil, err
	}
	defer cancel()
	workflowClient, _ := c.clients()
	resp, err := workflowClient.GetHistory(callCtx, &chronos.GetHistoryRequest{
		Namespace: c.opts.Namespace, WorkflowId: workflowID,
	})
	if err != nil {
		return nil, translate(err)
	}
	events := make([]HistoryEvent, 0, len(resp.GetEvents()))
	for _, payload := range resp.GetEvents() {
		events = append(events, HistoryEvent{
			Type:    payload.GetMetadata()["event_type"],
			EventID: parseEventID(payload.GetMetadata()["event_id"]),
			Data:    converter.Payload{Metadata: payload.GetMetadata(), Data: payload.GetData()},
		})
	}
	return events, nil
}

// argsPayload marshals workflow args into the single input payload
// the engine stores (first arg as-is, multiple wrapped).
func (c *Client) argsPayload(args []any) (converter.Payload, error) {
	if len(args) == 0 {
		return c.opts.PayloadConverter.ToPayload(nil)
	}
	if len(args) == 1 {
		return c.opts.PayloadConverter.ToPayload(args[0])
	}
	return c.opts.PayloadConverter.ToPayload(args)
}

// payload helpers bridge converter/chonos payloads.
func payloadToWire(p converter.Payload) *chronos.Payload {
	return &chronos.Payload{Metadata: p.Metadata, Data: p.Data}
}

func parseEventID(text string) int64 {
	var id int64
	for _, ch := range text {
		if ch < '0' || ch > '9' {
			break
		}
		id = id*10 + int64(ch-'0')
	}
	return id
}
