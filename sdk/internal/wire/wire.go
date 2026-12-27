// Package wire is the SDK's wire-conversion home (section 17.1):
// the only SDK-internal package importing the generated api
// module besides the proxy leaf. It owns Connect client
// construction and RPC translation into plain values so public
// sdk/client signatures never name generated types (section
// 9.7/section 17.2). Error values cross as *wire.Error carrying
// the connect code and message; sdk/client maps them to SDK
// sentinels/types.
package wire

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"strconv"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connecthttp"

	"github.com/hambosto/chronos/api/chronos"
	"github.com/hambosto/chronos/api/chronos/chronosconnect"
)

// Error is one translated wire failure crossing to sdk/client.
type Error struct {
	Cause   error
	Code    string
	Message string
}

// Error returns the formatted wire error.
func (e *Error) Error() string {
	if e.Cause != nil {
		return "wire error " + e.Code + " (" + e.Message + "): " + e.Cause.Error()
	}
	return "wire error " + e.Code + " (" + e.Message + ")"
}

// Unwrap returns the underlying cause.
func (e *Error) Unwrap() error { return e.Cause }

// HeaderTransport injects bearer/identity/custom headers on
// every request (no header is ever dropped silently).
type HeaderTransport struct {
	Base http.RoundTripper
	Opts Options
}

// Options carries wire construction inputs.
type Options struct {
	Headers  map[string]string
	Host     string
	APIKey   string
	Identity string
	UseTLS   bool
}

// RoundTrip clones the request and stamps the configured headers.
func (t *HeaderTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	cloned := req.Clone(req.Context())
	if t.Opts.APIKey != "" {
		cloned.Header.Set("Authorization", "Bearer "+t.Opts.APIKey)
	}
	if t.Opts.Identity != "" {
		cloned.Header.Set("X-Chronos-Identity", t.Opts.Identity)
	}
	for key, value := range t.Opts.Headers {
		cloned.Header.Set(key, value)
	}
	resp, err := t.Base.RoundTrip(cloned)
	if err != nil {
		return nil, fmt.Errorf("wire: round trip: %w", err)
	}
	return resp, nil
}

// Wire owns the generated clients. Construction is eager but
// I/O-free (Connect clients dial lazily per RPC, section 9);
// eager building avoids sync.Once panic-poisoning: a panic in
// the Once closure would leave nil interfaces for every call.
type Wire struct {
	workflow chronosconnect.WorkflowServiceClient
	worker   chronosconnect.WorkerServiceClient
	opts     Options
}

// New constructs a Wire. It performs no network I/O. Headers
// are cloned: the transport ranges them on every RPC.
func New(opts Options) *Wire {
	opts.Headers = maps.Clone(opts.Headers)
	transport := &HeaderTransport{
		Base: http.DefaultTransport,
		Opts: opts,
	}
	httpClient := &http.Client{Transport: transport}
	scheme := "http"
	if opts.UseTLS {
		scheme = "https"
	}
	transport2 := connecthttp.NewTransport(httpClient, scheme+"://"+opts.Host)
	connectClient := connect.NewClient(transport2)
	return &Wire{
		opts:     opts,
		workflow: chronosconnect.NewWorkflowServiceClient(connectClient),
		worker:   chronosconnect.NewWorkerServiceClient(connectClient),
	}
}

// Clients returns the generated Connect clients.
func (w *Wire) Clients() (chronosconnect.WorkflowServiceClient, chronosconnect.WorkerServiceClient) {
	return w.workflow, w.worker
}

// Translate maps a wire error to *Error (or nil).
func (w *Wire) Translate(err error) error {
	if err == nil {
		return nil
	}
	if connectErr, ok := errors.AsType[*connect.Error](err); ok {
		return &Error{
			Code:    connectErr.Code().String(),
			Message: connectErr.Message(),
			Cause:   err,
		}
	}
	return &Error{
		Code:    "unknown",
		Message: err.Error(),
		Cause:   err,
	}
}

// RetryPolicy carries one workflow retry policy on the wire
// (Appendix B).
type RetryPolicy struct {
	NonRetryableErrorTypes []string
	InitialIntervalNs      int64
	BackoffCoefficient     float64
	MaximumIntervalNs      int64
	MaximumAttempts        int32
}

// StartRequest carries one workflow start (plain values).
type StartRequest struct {
	InputMetadata           map[string]string
	IndexedAttributes       map[string]string
	Annotations             map[string]string
	RetryPolicy             *RetryPolicy
	RequestID               string
	WorkflowType            string
	Namespace               string
	Identity                string
	TaskQueue               string
	WorkflowID              string
	InputData               []byte
	TaskTimeoutSeconds      int64
	ExecutionTimeoutSeconds int64
	RunTimeoutSeconds       int64
}

// RetryPolicyWire converts the plain retry policy to wire form.
func RetryPolicyWire(policy *RetryPolicy) *chronos.RetryPolicy {
	if policy == nil {
		return nil
	}
	return &chronos.RetryPolicy{
		InitialIntervalNs:      policy.InitialIntervalNs,
		BackoffCoefficient:     policy.BackoffCoefficient,
		MaximumIntervalNs:      policy.MaximumIntervalNs,
		MaximumAttempts:        policy.MaximumAttempts,
		NonRetryableErrorTypes: policy.NonRetryableErrorTypes,
	}
}

// StartWorkflow starts a workflow and returns the run ID,
// first-execution run ID, and whether this call inserted the
// run (upstream StartWorkflowExecutionResponse fields).
func (w *Wire) StartWorkflow(ctx context.Context, req *StartRequest) (runID, firstRunID string, started bool, err error) {
	workflowClient, _ := w.Clients()
	resp, callErr := workflowClient.StartWorkflow(ctx, &chronos.StartWorkflowRequest{
		Namespace:    req.Namespace,
		WorkflowId:   req.WorkflowID,
		TaskQueue:    req.TaskQueue,
		WorkflowType: req.WorkflowType,
		Input: &chronos.Payload{
			Metadata: req.InputMetadata,
			Data:     req.InputData,
		},
		RequestId:               req.RequestID,
		Identity:                req.Identity,
		TaskTimeoutSeconds:      req.TaskTimeoutSeconds,
		ExecutionTimeoutSeconds: req.ExecutionTimeoutSeconds,
		RunTimeoutSeconds:       req.RunTimeoutSeconds,
		Annotations:             req.Annotations,
		IndexedAttributes:       req.IndexedAttributes,
		RetryPolicy:             RetryPolicyWire(req.RetryPolicy),
	})
	if callErr != nil {
		return "", "", false, w.Translate(callErr)
	}
	return resp.GetRunId(), resp.GetFirstExecutionRunId(), resp.GetStarted(), nil
}

// Event is one plain history event.
type Event struct {
	Metadata map[string]string
	Type     string
	Data     []byte
	EventID  int64
}

// GetHistory returns dense history events for one execution.
func (w *Wire) GetHistory(ctx context.Context, namespace, workflowID string) ([]Event, error) {
	workflowClient, _ := w.Clients()
	resp, err := workflowClient.GetHistory(ctx, &chronos.GetHistoryRequest{
		Namespace:  namespace,
		WorkflowId: workflowID,
	})
	if err != nil {
		return nil, w.Translate(err)
	}
	events := make([]Event, 0, len(resp.GetEvents()))
	for _, payload := range resp.GetEvents() {
		eventID, parseErr := strconv.ParseInt(payload.GetMetadata()["event_id"], 10, 64)
		if parseErr != nil {
			eventID = 0
		}
		events = append(events, Event{
			EventID:  eventID,
			Type:     payload.GetMetadata()["event_type"],
			Metadata: payload.GetMetadata(),
			Data:     payload.GetData(),
		})
	}
	return events, nil
}

// SignalRequest carries one signal (plain values).
type SignalRequest struct {
	InputMetadata            map[string]string
	Headers                  map[string]string
	Namespace                string
	WorkflowID               string
	RunID                    string
	Name                     string
	Identity                 string
	RequestID                string
	InputData                []byte
	SkipGenerateWorkflowTask bool
}

// CancelWorkflowRequest carries one client cancel (section 7.8).
type CancelWorkflowRequest struct {
	RunID               string
	FirstExecutionRunID string
	Reason              string
	Namespace           string
	WorkflowID          string
}

// CancelWorkflow requests cooperative cancellation (section 7.8).
func (w *Wire) CancelWorkflow(ctx context.Context, req *CancelWorkflowRequest) error {
	workflowClient, _ := w.Clients()
	_, err := workflowClient.CancelWorkflow(ctx, &chronos.CancelWorkflowRequest{
		Namespace:           req.Namespace,
		WorkflowId:          req.WorkflowID,
		RunId:               req.RunID,
		Reason:              req.Reason,
		FirstExecutionRunId: req.FirstExecutionRunID,
	})
	if err != nil {
		return w.Translate(err)
	}
	return nil
}

// TerminateWorkflowRequest carries one client terminate
// (section 7.8).
type TerminateWorkflowRequest struct {
	Details             string
	RunID               string
	FirstExecutionRunID string
	Reason              string
	Namespace           string
	WorkflowID          string
}

// TerminateWorkflow forcefully closes one run (section 7.8).
func (w *Wire) TerminateWorkflow(ctx context.Context, req *TerminateWorkflowRequest) error {
	workflowClient, _ := w.Clients()
	_, err := workflowClient.TerminateWorkflow(ctx, &chronos.TerminateWorkflowRequest{
		Namespace:           req.Namespace,
		WorkflowId:          req.WorkflowID,
		RunId:               req.RunID,
		Reason:              req.Reason,
		Details:             req.Details,
		FirstExecutionRunId: req.FirstExecutionRunID,
	})
	if err != nil {
		return w.Translate(err)
	}
	return nil
}

// SignalWorkflow delivers one signal (section 7.6).
func (w *Wire) SignalWorkflow(ctx context.Context, req *SignalRequest) error {
	workflowClient, _ := w.Clients()
	_, err := workflowClient.SignalWorkflow(ctx, &chronos.SignalWorkflowRequest{
		Namespace:  req.Namespace,
		WorkflowId: req.WorkflowID,
		RunId:      req.RunID,
		SignalName: req.Name,
		Input: &chronos.Payload{
			Metadata: req.InputMetadata,
			Data:     req.InputData,
		},
		Identity:                 req.Identity,
		RequestId:                req.RequestID,
		Headers:                  req.Headers,
		SkipGenerateWorkflowTask: req.SkipGenerateWorkflowTask,
	})
	if err != nil {
		return w.Translate(err)
	}
	return nil
}

// SignalOrStartRequest carries one signal-or-start (plain
// values; Start fields apply only when a run is created).
type SignalOrStartRequest struct {
	StartInputMetadata map[string]string
	IndexedAttributes  map[string]string
	Annotations        map[string]string
	InputMetadata      map[string]string
	Headers            map[string]string
	Identity           string
	//exhaustruct:optional
	ReusePolicy string
	TaskQueue   string
	RequestID   string
	Namespace   string
	WorkflowID  string
	Name        string
	//exhaustruct:optional
	ConflictPolicy           string
	WorkflowType             string
	StartInputData           []byte
	InputData                []byte
	RunTimeoutSeconds        int64
	ExecutionTimeoutSeconds  int64
	TaskTimeoutSeconds       int64
	SkipGenerateWorkflowTask bool
}

// UpdateRequest carries one update call (plain values).
type UpdateRequest struct {
	InputMetadata map[string]string
	Namespace     string
	WorkflowID    string
	//exhaustruct:optional
	RunID     string
	Name      string
	Identity  string
	RequestID string
	WaitStage string
	InputData []byte
}

// UpdateResponse carries one update outcome (plain values).
type UpdateResponse struct {
	UpdateID     string
	Stage        string
	RejectReason string
	OutcomeData  []byte
	FailureData  []byte
}

// UpdateWorkflow registers or attaches to one update and
// waits for the configured stage (plain values, §7.6).
func (w *Wire) UpdateWorkflow(ctx context.Context, req *UpdateRequest) (UpdateResponse, error) {
	workflowClient, _ := w.Clients()
	resp, err := workflowClient.UpdateWorkflow(ctx, &chronos.UpdateWorkflowRequest{
		Namespace:  req.Namespace,
		WorkflowId: req.WorkflowID,
		RunId:      req.RunID,
		UpdateName: req.Name,
		Input: &chronos.Payload{
			Metadata: req.InputMetadata,
			Data:     req.InputData,
		},
		RequestId: req.RequestID,
		Identity:  req.Identity,
		WaitStage: req.WaitStage,
	})
	if err != nil {
		return UpdateResponse{}, w.Translate(err)
	}
	return UpdateResponse{
		UpdateID:     resp.GetUpdateId(),
		Stage:        resp.GetStage(),
		OutcomeData:  resp.GetOutcome().GetData(),
		FailureData:  resp.GetFailure().GetData(),
		RejectReason: resp.GetRejectReason(),
	}, nil
}

// PollUpdate reads one update's stage (plain values, §7.6).
func (w *Wire) PollUpdate(ctx context.Context, namespace, workflowID, runID, updateID string) (UpdateResponse, error) {
	workflowClient, _ := w.Clients()
	resp, err := workflowClient.PollUpdate(ctx, &chronos.PollUpdateRequest{
		Namespace:  namespace,
		WorkflowId: workflowID,
		RunId:      runID,
		UpdateId:   updateID,
	})
	if err != nil {
		return UpdateResponse{}, w.Translate(err)
	}
	return UpdateResponse{
		UpdateID:     updateID,
		Stage:        resp.GetStage(),
		OutcomeData:  resp.GetOutcome().GetData(),
		FailureData:  resp.GetFailure().GetData(),
		RejectReason: resp.GetRejectReason(),
	}, nil
}

// QueryWorkflow runs one query and returns the answer
// payload (plain values, section 7.6). In-band rejection
// (rejected=true) returns the rejected status with empty
// payload; callers map it to their typed error.
func (w *Wire) QueryWorkflow(ctx context.Context, namespace, workflowID, runID, queryType string, inputMetadata map[string]string, inputData []byte) (answerMetadata map[string]string, answerData []byte, rejectedStatus string, err error) {
	workflowClient, _ := w.Clients()
	resp, callErr := workflowClient.QueryWorkflow(ctx, &chronos.QueryWorkflowRequest{
		Namespace:  namespace,
		WorkflowId: workflowID,
		RunId:      runID,
		QueryType:  queryType,
		Input: &chronos.Payload{
			Metadata: inputMetadata,
			Data:     inputData,
		},
	})
	if callErr != nil {
		return nil, nil, "", w.Translate(callErr)
	}
	if resp.GetRejected() {
		return nil, nil, resp.GetRejectedStatus(), nil
	}
	return resp.GetAnswer().GetMetadata(), resp.GetAnswer().GetData(), "", nil
}

// SignalOrStartWorkflow signals or atomically starts and
// signals one workflow (section 7.6); returns the run ID,
// first-execution run ID, and whether this call inserted the
// run (upstream SignalWithStart response fields).
func (w *Wire) SignalOrStartWorkflow(ctx context.Context, req *SignalOrStartRequest) (runID, firstRunID string, started bool, err error) {
	workflowClient, _ := w.Clients()
	resp, callErr := workflowClient.SignalOrStartWorkflow(ctx, &chronos.SignalOrStartWorkflowRequest{
		Namespace:  req.Namespace,
		WorkflowId: req.WorkflowID,
		SignalName: req.Name,
		Input: &chronos.Payload{
			Metadata: req.InputMetadata,
			Data:     req.InputData,
		},
		TaskQueue:    req.TaskQueue,
		WorkflowType: req.WorkflowType,
		StartInput: &chronos.Payload{
			Metadata: req.StartInputMetadata,
			Data:     req.StartInputData,
		},
		RequestId:                req.RequestID,
		Identity:                 req.Identity,
		Headers:                  req.Headers,
		SkipGenerateWorkflowTask: req.SkipGenerateWorkflowTask,
		TaskTimeoutSeconds:       req.TaskTimeoutSeconds,
		ExecutionTimeoutSeconds:  req.ExecutionTimeoutSeconds,
		RunTimeoutSeconds:        req.RunTimeoutSeconds,
		IdReusePolicy:            req.ReusePolicy,
		IdConflictPolicy:         req.ConflictPolicy,
		Annotations:              req.Annotations,
		IndexedAttributes:        req.IndexedAttributes,
	})
	if callErr != nil {
		return "", "", false, w.Translate(callErr)
	}
	return resp.GetRunId(), resp.GetFirstExecutionRunId(), resp.GetStarted(), nil
}
