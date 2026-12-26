package gateway

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"uuid"

	"connectrpc.com/connect/v2"
	"go.uber.org/zap"

	"github.com/hambosto/chronos/api/chronos"
	"github.com/hambosto/chronos/internal/administration"
	"github.com/hambosto/chronos/internal/execution"
	"github.com/hambosto/chronos/internal/settings"
)

// WorkflowEngine is the gateway's consumer-declared engine port
// (section 18.2). It exceeds ten methods because the gateway is
// the single WorkflowService translation facade over one engine;
// splitting it would force every handler onto two concretes for
// no behavior gain (interfacebloat: §18.2 watch-item).
//
//nolint:interfacebloat // single-facade translation port; see above
type WorkflowEngine interface {
	CancelWorkflow(ctx context.Context, in *execution.CancelRequest) error
	TerminateWorkflow(ctx context.Context, in *execution.ClientTerminateRequest) error
	StartWorkflow(ctx context.Context, req *execution.StartRequest) (uuid.UUID, error)
	SignalWorkflow(ctx context.Context, in *execution.SignalRequest) error
	SignalOrStartWorkflow(ctx context.Context, in *execution.SignalOrStartRequest) (uuid.UUID, error)
	QueryWorkflow(ctx context.Context, in *execution.QueryRequest) (execution.QueryOutcome, error)
	UpdateWorkflow(ctx context.Context, in *execution.UpdateRequest) (execution.UpdateResponse, error)
	PollUpdate(ctx context.Context, in *execution.UpdateRequest) (execution.UpdateResponse, error)
	PollUpdateLongPoll(ctx context.Context, in *execution.UpdateRequest) (execution.UpdateResponse, error)
	DescribeWorkflow(ctx context.Context, in execution.DescribeRequest) (execution.Description, error)
	GetHistory(ctx context.Context, in execution.HistoryRequest) ([]execution.Event, error)
}

// WorkflowHandler implements the generated WorkflowServiceHandler
// (section 8): thin translation between wire requests and engine
// calls (section 18a.6). M1 serves Start/Describe/GetHistory; the
// remaining RPCs belong to later milestones and return
// CodeUnimplemented rather than pretending to work.
type WorkflowHandler struct {
	Engine WorkflowEngine
	Admin  NamespaceResolver
	Logger *zap.Logger
}

// RetryPolicyFromWire converts the wire retry policy to the
// engine materialized form (nil preserves no-policy).
func RetryPolicyFromWire(policy *chronos.RetryPolicy) *execution.RetryPolicyState {
	if policy == nil {
		return nil
	}
	return &execution.RetryPolicyState{
		InitialIntervalNs:      policy.GetInitialIntervalNs(),
		BackoffCoefficient:     policy.GetBackoffCoefficient(),
		MaximumIntervalNs:      policy.GetMaximumIntervalNs(),
		MaximumAttempts:        policy.GetMaximumAttempts(),
		NonRetryableErrorTypes: policy.GetNonRetryableErrorTypes(),
	}
}

// StartWorkflow starts a workflow (section 7.1).
func (h WorkflowHandler) StartWorkflow(ctx context.Context, req *chronos.StartWorkflowRequest) (*chronos.StartWorkflowResponse, error) {
	if _, err := RequireKey(ctx, req.GetNamespace(), "write"); err != nil {
		return nil, err
	}
	if h.Logger != nil {
		limits := settings.Defaults()
		if verdict := limits.CheckPayload(int64(len(req.GetInput().GetData()))); verdict.Warn {
			h.Logger.Warn("payload size warning", zap.String("cause", verdict.Cause))
		}
	}
	namespace, err := h.Admin.DescribeNamespace(ctx, req.GetNamespace())
	if err != nil {
		return nil, AdminError(err)
	}
	runID, err := h.Engine.StartWorkflow(ctx, &execution.StartRequest{
		NamespaceID:             namespace.ID,
		Namespace:               req.GetNamespace(),
		WorkflowID:              req.GetWorkflowId(),
		WorkflowType:            req.GetWorkflowType(),
		TaskQueue:               req.GetTaskQueue(),
		RunID:                   uuid.NewV7(),
		Input:                   req.GetInput().GetData(),
		RequestID:               req.GetRequestId(),
		ReusePolicy:             req.GetIdReusePolicy(),
		ConflictPolicy:          req.GetIdConflictPolicy(),
		ExecutionTimeoutSeconds: req.GetExecutionTimeoutSeconds(),
		RunTimeoutSeconds:       req.GetRunTimeoutSeconds(),
		TaskTimeoutSeconds:      req.GetTaskTimeoutSeconds(),
		Annotations:             req.GetAnnotations(),
		IndexedAttributes:       req.GetIndexedAttributes(),
		Identity:                req.GetIdentity(),
		Headers:                 req.GetHeaders(),
		RetryPolicy:             RetryPolicyFromWire(req.GetRetryPolicy()),
	})
	if err != nil {
		return nil, ExecutionError(err)
	}
	return &chronos.StartWorkflowResponse{RunId: runID.String()}, nil
}

// SignalWorkflow delivers one signal to the current run
// (section 7.6).
func (h WorkflowHandler) SignalWorkflow(ctx context.Context, req *chronos.SignalWorkflowRequest) (*chronos.SignalWorkflowResponse, error) {
	if _, err := RequireKey(ctx, req.GetNamespace(), "write"); err != nil {
		return nil, err
	}
	namespace, err := h.Admin.DescribeNamespace(ctx, req.GetNamespace())
	if err != nil {
		return nil, AdminError(err)
	}
	var runID uuid.UUID
	if req.GetRunId() != "" {
		parsed, parseErr := uuid.Parse(req.GetRunId())
		if parseErr != nil {
			return nil, fmt.Errorf("signal workflow: %w", connect.NewError(connect.CodeInvalidArgument, "invalid run_id"))
		}
		runID = parsed
	}
	if err := h.Engine.SignalWorkflow(ctx, &execution.SignalRequest{
		NamespaceID:              namespace.ID,
		WorkflowID:               req.GetWorkflowId(),
		RunID:                    runID,
		Name:                     req.GetSignalName(),
		Input:                    req.GetInput().GetData(),
		Identity:                 req.GetIdentity(),
		RequestID:                req.GetRequestId(),
		Headers:                  req.GetHeaders(),
		SkipGenerateWorkflowTask: req.GetSkipGenerateWorkflowTask(),
	}); err != nil {
		return nil, ExecutionError(err)
	}
	return &chronos.SignalWorkflowResponse{}, nil
}

// SignalOrStartWorkflow signals the current run or starts one
// atomically (section 7.6). The conflict policy defaults to
// use_existing for signal-or-start when unset.
func (h WorkflowHandler) SignalOrStartWorkflow(ctx context.Context, req *chronos.SignalOrStartWorkflowRequest) (*chronos.SignalOrStartWorkflowResponse, error) {
	if _, err := RequireKey(ctx, req.GetNamespace(), "write"); err != nil {
		return nil, err
	}
	namespace, err := h.Admin.DescribeNamespace(ctx, req.GetNamespace())
	if err != nil {
		return nil, AdminError(err)
	}
	conflict := req.GetIdConflictPolicy()
	conflict = cmp.Or(conflict, execution.ConflictUseExisting)
	var startInput []byte
	if req.GetStartInput() != nil {
		startInput = req.GetStartInput().GetData()
	}
	runID, err := h.Engine.SignalOrStartWorkflow(ctx, &execution.SignalOrStartRequest{
		Start: execution.StartRequest{
			NamespaceID:             namespace.ID,
			Namespace:               req.GetNamespace(),
			WorkflowID:              req.GetWorkflowId(),
			WorkflowType:            req.GetWorkflowType(),
			TaskQueue:               req.GetTaskQueue(),
			RunID:                   uuid.NewV7(),
			Input:                   startInput,
			RequestID:               req.GetRequestId(),
			ReusePolicy:             req.GetIdReusePolicy(),
			ConflictPolicy:          conflict,
			ExecutionTimeoutSeconds: req.GetExecutionTimeoutSeconds(),
			RunTimeoutSeconds:       req.GetRunTimeoutSeconds(),
			TaskTimeoutSeconds:      req.GetTaskTimeoutSeconds(),
			Annotations:             req.GetAnnotations(),
			IndexedAttributes:       req.GetIndexedAttributes(),
			Identity:                req.GetIdentity(),
			Headers:                 req.GetHeaders(),
		},
		Signal: execution.SignalRequest{
			NamespaceID:              namespace.ID,
			WorkflowID:               req.GetWorkflowId(),
			Name:                     req.GetSignalName(),
			Input:                    req.GetInput().GetData(),
			Identity:                 req.GetIdentity(),
			RequestID:                req.GetRequestId(),
			Headers:                  req.GetHeaders(),
			SkipGenerateWorkflowTask: req.GetSkipGenerateWorkflowTask(),
		},
	})
	if err != nil {
		return nil, ExecutionError(err)
	}
	return &chronos.SignalOrStartWorkflowResponse{RunId: runID.String()}, nil
}

// ExecutionError translates engine sentinels to wire codes at the
// gateway boundary (section 18.4). Typed details ride the wire
// (Appendix D.6): AlreadyStarted / NamespaceNotFound /
// QueryFailed carry their failure messages.
func ExecutionError(err error) error {
	switch {
	case errors.Is(err, execution.ErrWorkflowAlreadyStarted):
		return WithDetail(connect.NewError(connect.CodeAlreadyExists, "workflow already started"), &chronos.WorkflowExecutionAlreadyStartedFailure{Message: err.Error()})
	case errors.Is(err, execution.ErrNamespaceNotFound), errors.Is(err, administration.ErrNamespaceNotFound):
		return WithDetail(connect.NewError(connect.CodeNotFound, "namespace not found"), &chronos.NamespaceNotFoundFailure{Namespace: ""})
	case errors.Is(err, execution.ErrExecutionNotFound), errors.Is(err, execution.ErrExecutionClosed):
		return connect.NewError(connect.CodeNotFound, "execution not found")
	case errors.Is(err, execution.ErrBusyWorkflow):
		return Exhausted("BusyWorkflow", err.Error())
	case errors.Is(err, execution.ErrInvalidSignal), errors.Is(err, execution.ErrInvalidQuery):
		return connect.NewError(connect.CodeInvalidArgument, err.Error())
	case errors.Is(err, execution.ErrQueryBufferOverflow):
		return Exhausted("engine.maxBufferedQueries", err.Error())
	case errors.Is(err, execution.ErrQueryRejected), errors.Is(err, execution.ErrQueryFailed):
		return WithDetail(connect.NewError(connect.CodeFailedPrecondition, err.Error()), &chronos.QueryFailedFailure{Message: err.Error()})
	case errors.Is(err, execution.ErrInvalidUpdate):
		return connect.NewError(connect.CodeInvalidArgument, err.Error())
	case errors.Is(err, execution.ErrRecordedUpdateLimit):
		return connect.NewError(connect.CodeFailedPrecondition, err.Error())
	case errors.Is(err, execution.ErrSignalLimit):
		return connect.NewError(connect.CodeInvalidArgument, err.Error())
	case errors.Is(err, execution.ErrUpdateNotFound):
		return connect.NewError(connect.CodeNotFound, "update not found")
	case errors.Is(err, execution.ErrBusyWorkflowUpdate):
		return Exhausted("BusyWorkflow", err.Error())
	case errors.Is(err, execution.ErrLimitExceeded):
		cause := "PayloadsTooLarge"
		return Exhausted(cause, err.Error())
	case errors.Is(err, execution.ErrTerminateReasonRequired), errors.Is(err, execution.ErrNotInChain):
		return connect.NewError(connect.CodeInvalidArgument, err.Error())
	case errors.Is(err, execution.ErrInvalidPolicy), errors.Is(err, execution.ErrRunIDRequired):
		return connect.NewError(connect.CodeInvalidArgument, "invalid start request")
	default:
		return connect.Errorf(connect.CodeInternal, "internal error")
	}
}

// AdminError translates administration sentinels to wire codes.
func AdminError(err error) error {
	switch {
	case errors.Is(err, administration.ErrNamespaceNotFound):
		return WithDetail(connect.NewError(connect.CodeNotFound, "namespace not found"), &chronos.NamespaceNotFoundFailure{})
	case errors.Is(err, administration.ErrNamespaceExists):
		return connect.NewError(connect.CodeAlreadyExists, "namespace already exists")
	case errors.Is(err, administration.ErrInvalidRetention), errors.Is(err, administration.ErrInvalidName), errors.Is(err, administration.ErrDeleteNotConfirmed):
		return connect.NewError(connect.CodeInvalidArgument, err.Error())
	default:
		return connect.Errorf(connect.CodeInternal, "internal error")
	}
}
