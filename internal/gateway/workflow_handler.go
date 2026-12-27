package gateway

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"strings"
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
	StartWorkflow(ctx context.Context, req *execution.StartRequest) (execution.StartOutcome, error)
	SignalWorkflow(ctx context.Context, in *execution.SignalRequest) error
	SignalOrStartWorkflow(ctx context.Context, in *execution.SignalOrStartRequest) (execution.StartOutcome, error)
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
	if err := RequireNamespaceName(req.GetNamespace()); err != nil {
		return nil, err
	}
	if h.Logger != nil {
		limits := settings.Defaults()
		if verdict := limits.CheckPayload(int64(len(req.GetInput().GetData()))); verdict.Warn {
			h.Logger.Warn("payload size warning", zap.String("cause", verdict.Cause))
		}
	}
	namespace, err := h.Admin.DescribeNamespace(WithNamespaceName(ctx, req.GetNamespace()), req.GetNamespace())
	if err != nil {
		return nil, AdminError(ctx, err)
	}
	// Start allowed states: REGISTERED only (upstream
	// namespace_validator.go:48-49); deprecated namespaces
	// reject new starts with NamespaceInvalidState.
	if namespace.State != administration.StateRegistered {
		return nil, AdminError(ctx, &administration.NamespaceInvalidStateError{Namespace: namespace.Name, State: namespace.State})
	}
	outcome, err := h.Engine.StartWorkflow(ctx, &execution.StartRequest{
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
		return nil, ExecutionError(ctx, err)
	}
	return &chronos.StartWorkflowResponse{
		RunId:               outcome.RunID.String(),
		FirstExecutionRunId: outcome.FirstRunID.String(),
		Started:             outcome.Started,
	}, nil
}

// RequireNamespaceName rejects an empty or over-long namespace
// on workflow APIs before any lookup (upstream
// namespace_validator.go:201-205 max-length + :396-399
// not-set, both InvalidArgument).
func RequireNamespaceName(name string) error {
	if name == "" {
		return fmt.Errorf("workflow: %w", connect.NewError(connect.CodeInvalidArgument, "namespace is required"))
	}
	limits := settings.Defaults()
	if verdict := limits.CheckIdentifier(len(name)); verdict.Level == settings.LevelError {
		return fmt.Errorf("workflow: %s: %w", verdict.Cause, connect.NewError(connect.CodeInvalidArgument, "namespace length exceeds limit"))
	}
	return nil
}

// RequireWorkflowID rejects an empty workflow_id with
// InvalidArgument (upstream validateExecution,
// service/frontend/validators.go:20-33) before any lookup.
func RequireWorkflowID(workflowID string) error {
	if workflowID == "" {
		return fmt.Errorf("workflow: %w", connect.NewError(connect.CodeInvalidArgument, "workflow_id is required"))
	}
	return nil
}

// SignalWorkflow delivers one signal to the current run
// (section 7.6).
func (h WorkflowHandler) SignalWorkflow(ctx context.Context, req *chronos.SignalWorkflowRequest) (*chronos.SignalWorkflowResponse, error) {
	if _, err := RequireKey(ctx, req.GetNamespace(), "write"); err != nil {
		return nil, err
	}
	if err := RequireNamespaceName(req.GetNamespace()); err != nil {
		return nil, err
	}
	if err := RequireWorkflowID(req.GetWorkflowId()); err != nil {
		return nil, err
	}
	namespace, err := h.Admin.DescribeNamespace(WithNamespaceName(ctx, req.GetNamespace()), req.GetNamespace())
	if err != nil {
		return nil, AdminError(ctx, err)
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
		return nil, ExecutionError(ctx, err)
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
	if err := RequireNamespaceName(req.GetNamespace()); err != nil {
		return nil, err
	}
	if err := RequireWorkflowID(req.GetWorkflowId()); err != nil {
		return nil, err
	}
	namespace, err := h.Admin.DescribeNamespace(WithNamespaceName(ctx, req.GetNamespace()), req.GetNamespace())
	if err != nil {
		return nil, AdminError(ctx, err)
	}
	// Signal-or-start allowed states: REGISTERED only when it
	// would start (upstream namespace_validator.go:49); a
	// signal to an existing run in a deprecated namespace is
	// the default allowed set — Chronos gates the start half
	// uniformly here, matching the start restriction.
	if namespace.State != administration.StateRegistered {
		return nil, AdminError(ctx, &administration.NamespaceInvalidStateError{Namespace: namespace.Name, State: namespace.State})
	}
	// Explicit FAIL conflict is not supported for
	// signal-or-start (upstream validator.go:207-209).
	if req.GetIdConflictPolicy() == execution.ConflictFail {
		return nil, fmt.Errorf("signal-or-start: %w", connect.NewError(connect.CodeInvalidArgument, "workflow_id_conflict_policy FAIL is not supported for signal-or-start"))
	}
	conflict := req.GetIdConflictPolicy()
	conflict = cmp.Or(conflict, execution.ConflictUseExisting)
	// Empty request_id is minted once and shared by start and
	// signal so transport retries dedupe (upstream
	// validator.go:180-184).
	requestID := req.GetRequestId()
	if requestID == "" {
		requestID = uuid.NewV7().String()
	}
	var startInput []byte
	if req.GetStartInput() != nil {
		startInput = req.GetStartInput().GetData()
	}
	outcome, err := h.Engine.SignalOrStartWorkflow(ctx, &execution.SignalOrStartRequest{
		Start: execution.StartRequest{
			NamespaceID:             namespace.ID,
			Namespace:               req.GetNamespace(),
			WorkflowID:              req.GetWorkflowId(),
			WorkflowType:            req.GetWorkflowType(),
			TaskQueue:               req.GetTaskQueue(),
			RunID:                   uuid.NewV7(),
			Input:                   startInput,
			RequestID:               requestID,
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
			RequestID:                requestID,
			Headers:                  req.GetHeaders(),
			SkipGenerateWorkflowTask: req.GetSkipGenerateWorkflowTask(),
		},
	})
	if err != nil {
		return nil, ExecutionError(ctx, err)
	}
	return &chronos.SignalOrStartWorkflowResponse{
		RunId:               outcome.RunID.String(),
		FirstExecutionRunId: outcome.FirstRunID.String(),
		Started:             outcome.Started,
	}, nil
}

// namespaceNameCtxKey carries the request namespace name into
// the error translators (NamespaceNotFound detail) without
// changing their signatures.
type namespaceNameCtxKey struct{}

// WithNamespaceName annotates ctx with the request namespace.
func WithNamespaceName(ctx context.Context, name string) context.Context {
	return context.WithValue(ctx, namespaceNameCtxKey{}, name)
}

// NamespaceNameFrom reads the annotated namespace ("" if none).
func NamespaceNameFrom(ctx context.Context) string {
	if ctx == nil {
		return ""
	}
	name, _ := ctx.Value(namespaceNameCtxKey{}).(string)
	return name
}

// ExecutionError translates engine sentinels to wire codes at the
// gateway boundary (section 18.4). Typed details ride the wire
// (Appendix D.6): AlreadyStarted / NamespaceNotFound /
// QueryFailed carry their failure messages.
func ExecutionError(ctx context.Context, err error) error {
	switch {
	case errors.Is(err, execution.ErrWorkflowAlreadyStarted):
		detail := &chronos.WorkflowExecutionAlreadyStartedFailure{Message: err.Error()}
		if started, ok := errors.AsType[*execution.AlreadyStartedError](err); ok {
			detail.WorkflowId = started.WorkflowID
			detail.RunId = started.RunID.String()
			detail.FirstExecutionRunId = started.FirstRunID.String()
			detail.StartRequestId = started.StartRequestID
		}
		return WithDetail(connect.NewError(connect.CodeAlreadyExists, "workflow already started"), detail)
	case errors.Is(err, execution.ErrNamespaceNotFound), errors.Is(err, administration.ErrNamespaceNotFound):
		return WithDetail(connect.NewError(connect.CodeNotFound, "namespace not found"), &chronos.NamespaceNotFoundFailure{Namespace: NamespaceNameFrom(ctx)})
	case errors.Is(err, execution.ErrExecutionNotFound), errors.Is(err, execution.ErrExecutionClosed):
		return connect.NewError(connect.CodeNotFound, "execution not found")
	case errors.Is(err, execution.ErrBusyWorkflow):
		return Exhausted("BusyWorkflow", err.Error())
	case errors.Is(err, execution.ErrInvalidSignal), errors.Is(err, execution.ErrInvalidQuery):
		return connect.NewError(connect.CodeInvalidArgument, err.Error())
	case errors.Is(err, execution.ErrQueryBufferOverflow):
		return Exhausted("engine.maxBufferedQueries", err.Error())
	case errors.Is(err, execution.ErrWorkflowNotReady):
		return connect.NewError(connect.CodeFailedPrecondition, err.Error())
	case errors.Is(err, execution.ErrQueryRejected), errors.Is(err, execution.ErrQueryFailed):
		return WithDetail(connect.NewError(connect.CodeFailedPrecondition, err.Error()), &chronos.QueryFailedFailure{Message: err.Error()})
	case errors.Is(err, execution.ErrUpdateAdmittedWait):
		return WithDetail(connect.NewError(connect.CodePermissionDenied, err.Error()), &chronos.PermissionDeniedFailure{Reason: err.Error()})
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
		// Split by verdict cause (engine wraps the settings
		// cause string in the message): identifier-too-long is
		// InvalidArgument upstream
		// (chasm/lib/workflow/validator.go:57-59; frontend
		// errors.go:27-33), payload-too-large keeps the
		// ResourceExhausted PayloadsTooLarge detail.
		if strings.Contains(err.Error(), "IdentifierTooLong") {
			return connect.NewError(connect.CodeInvalidArgument, err.Error())
		}
		return Exhausted("PayloadsTooLarge", err.Error())
	case errors.Is(err, execution.ErrTerminateReasonRequired), errors.Is(err, execution.ErrNotInChain):
		return connect.NewError(connect.CodeInvalidArgument, err.Error())
	case errors.Is(err, execution.ErrInvalidPolicy), errors.Is(err, execution.ErrRunIDRequired):
		return connect.NewError(connect.CodeInvalidArgument, "invalid start request")
	default:
		return connect.Errorf(connect.CodeInternal, "internal error")
	}
}

// AdminError translates administration sentinels to wire codes.
func AdminError(ctx context.Context, err error) error {
	switch {
	case errors.Is(err, administration.ErrNamespaceNotFound):
		return WithDetail(connect.NewError(connect.CodeNotFound, "namespace not found"), &chronos.NamespaceNotFoundFailure{Namespace: NamespaceNameFrom(ctx)})
	case errors.Is(err, administration.ErrNamespaceExists):
		return WithDetail(connect.NewError(connect.CodeAlreadyExists, "namespace already exists"), &chronos.NamespaceAlreadyExistsFailure{Namespace: NamespaceNameFrom(ctx)})
	case errors.Is(err, administration.ErrNamespaceInvalidState):
		detail := &chronos.NamespaceInvalidStateFailure{Namespace: NamespaceNameFrom(ctx)}
		if invalid, ok := errors.AsType[*administration.NamespaceInvalidStateError](err); ok {
			detail.Namespace = invalid.Namespace
			detail.State = invalid.State
		}
		return WithDetail(connect.NewError(connect.CodeFailedPrecondition, "namespace invalid state"), detail)
	case errors.Is(err, administration.ErrInvalidRetention), errors.Is(err, administration.ErrInvalidName), errors.Is(err, administration.ErrDeleteNotConfirmed):
		return connect.NewError(connect.CodeInvalidArgument, err.Error())
	default:
		return connect.Errorf(connect.CodeInternal, "internal error")
	}
}
