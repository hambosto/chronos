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
	"github.com/hambosto/chronos/internal/persistence"
	"github.com/hambosto/chronos/internal/settings"
)

// WorkflowEngine is the gateway's consumer-declared engine port
// (section 18.2): the M1 operations the workflow handler serves.
// FirstEventID is the dense history start; HistoryLimit bounds one page.
const (
	FirstEventID = 1
	HistoryLimit = 1000
)

// WorkflowEngine is the gateway's consumer-declared engine port (section 18.2).
type WorkflowEngine interface {
	StartWorkflow(ctx context.Context, req *execution.StartRequest) (uuid.UUID, error)
	SignalWorkflow(ctx context.Context, in *execution.SignalRequest) error
	SignalOrStartWorkflow(ctx context.Context, in *execution.SignalOrStartRequest) (uuid.UUID, error)
	QueryWorkflow(ctx context.Context, in *execution.QueryRequest) (execution.QueryOutcome, error)
	UpdateWorkflow(ctx context.Context, in *execution.UpdateRequest) (execution.UpdateResponse, error)
	PollUpdate(ctx context.Context, in *execution.UpdateRequest) (execution.UpdateResponse, error)
	DescribeWorkflow(ctx context.Context, in execution.DescribeRequest) (execution.Description, error)
	GetHistory(ctx context.Context, in execution.HistoryRequest) ([]persistence.Event, error)
}

// WorkflowHandler implements the generated WorkflowServiceHandler
// (section 8): thin translation between wire requests and engine
// calls (section 18a.6). M1 serves Start/Describe/GetHistory; the
// remaining RPCs belong to later milestones and return
// CodeUnimplemented rather than pretending to work.
type WorkflowHandler struct {
	Engine WorkflowEngine
	Admin  WorkflowNamespaces
	Logger *zap.Logger
}

// WorkflowNamespaces resolves namespace names for the handler.
type WorkflowNamespaces interface {
	DescribeNamespace(ctx context.Context, name string) (administration.Namespace, error)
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
	ns, err := h.Admin.DescribeNamespace(ctx, req.GetNamespace())
	if err != nil {
		return nil, AdminError(err)
	}
	runID, err := h.Engine.StartWorkflow(ctx, &execution.StartRequest{
		NamespaceID:             ns.ID,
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

// QueryWorkflow answers one query from workflow state
// (section 7.6); the engine blocks until a worker answers
// or a reject condition fires.
func (h WorkflowHandler) QueryWorkflow(ctx context.Context, req *chronos.QueryWorkflowRequest) (*chronos.QueryWorkflowResponse, error) {
	if _, err := RequireKey(ctx, req.GetNamespace(), "read"); err != nil {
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
			return nil, fmt.Errorf("query workflow: %w", connect.NewError(connect.CodeInvalidArgument, "invalid run_id"))
		}
		runID = parsed
	}
	outcome, err := h.Engine.QueryWorkflow(ctx, &execution.QueryRequest{
		NamespaceID: namespace.ID,
		WorkflowID:  req.GetWorkflowId(),
		RunID:       runID,
		Type:        req.GetQueryType(),
		Input:       req.GetInput().GetData(),
		QueryID:     uuid.NewV7().String(),
	})
	if err != nil {
		return nil, ExecutionError(err)
	}
	return &chronos.QueryWorkflowResponse{
		Answer: &chronos.Payload{
			Data:     outcome.AnswerData,
			Metadata: outcome.AnswerMetadata,
		},
	}, nil
}

// UpdateWorkflow registers or attaches to one update and
// waits for the configured stage (section 7.6): validator
// rejections return a rejected stage with the failure bytes;
// acceptance/completion carry their outcomes.
func (h WorkflowHandler) UpdateWorkflow(ctx context.Context, req *chronos.UpdateWorkflowRequest) (*chronos.UpdateWorkflowResponse, error) {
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
			return nil, fmt.Errorf("update workflow: %w", connect.NewError(connect.CodeInvalidArgument, "invalid run_id"))
		}
		runID = parsed
	}
	resp, err := h.Engine.UpdateWorkflow(ctx, &execution.UpdateRequest{
		NamespaceID: namespace.ID,
		WorkflowID:  req.GetWorkflowId(),
		RunID:       runID,
		Name:        req.GetUpdateName(),
		Input:       req.GetInput().GetData(),
		Identity:    req.GetIdentity(),
		RequestID:   req.GetRequestId(),
		UpdateID:    req.GetRequestId(),
		Headers:     req.GetHeaders(),
		WaitStage:   req.GetWaitStage(),
	})
	if err != nil {
		return nil, ExecutionError(err)
	}
	return &chronos.UpdateWorkflowResponse{
		UpdateId:     resp.UpdateID,
		Stage:        resp.Stage,
		Outcome:      &chronos.Payload{Data: resp.OutcomeData},
		Failure:      &chronos.Payload{Data: resp.FailureData},
		RejectReason: resp.RejectReason,
	}, nil
}

// PollUpdate reads one update's stage (section 7.6).
func (h WorkflowHandler) PollUpdate(ctx context.Context, req *chronos.PollUpdateRequest) (*chronos.PollUpdateResponse, error) {
	if _, err := RequireKey(ctx, req.GetNamespace(), "read"); err != nil {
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
			return nil, fmt.Errorf("poll update: %w", connect.NewError(connect.CodeInvalidArgument, "invalid run_id"))
		}
		runID = parsed
	}
	resp, err := h.Engine.PollUpdate(ctx, &execution.UpdateRequest{
		NamespaceID: namespace.ID,
		WorkflowID:  req.GetWorkflowId(),
		RunID:       runID,
		UpdateID:    req.GetUpdateId(),
		RequestID:   req.GetUpdateId(),
	})
	if err != nil {
		return nil, ExecutionError(err)
	}
	return &chronos.PollUpdateResponse{
		Stage:        resp.Stage,
		Outcome:      &chronos.Payload{Data: resp.OutcomeData},
		Failure:      &chronos.Payload{Data: resp.FailureData},
		RejectReason: resp.RejectReason,
	}, nil
}

// DescribeWorkflow describes one execution.
func (h WorkflowHandler) DescribeWorkflow(ctx context.Context, req *chronos.DescribeWorkflowRequest) (*chronos.DescribeWorkflowResponse, error) {
	if _, err := RequireKey(ctx, req.GetNamespace(), "read"); err != nil {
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
			return nil, fmt.Errorf("describe workflow: %w", connect.NewError(connect.CodeInvalidArgument, "invalid run_id"))
		}
		runID = parsed
	}
	desc, err := h.Engine.DescribeWorkflow(ctx, execution.DescribeRequest{
		NamespaceID: namespace.ID,
		WorkflowID:  req.GetWorkflowId(),
		RunID:       runID,
	})
	if err != nil {
		return nil, ExecutionError(err)
	}
	return &chronos.DescribeWorkflowResponse{Status: desc.Status}, nil
}

// GetHistory returns dense history events (I1).
func (h WorkflowHandler) GetHistory(ctx context.Context, req *chronos.GetHistoryRequest) (*chronos.GetHistoryResponse, error) {
	if _, err := RequireKey(ctx, req.GetNamespace(), "read"); err != nil {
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
			return nil, fmt.Errorf("get history: %w", connect.NewError(connect.CodeInvalidArgument, "invalid run_id"))
		}
		runID = parsed
	}
	events, err := h.Engine.GetHistory(ctx, execution.HistoryRequest{
		NamespaceID: namespace.ID,
		WorkflowID:  req.GetWorkflowId(),
		RunID:       runID,
		FromEventID: FirstEventID,
		Limit:       HistoryLimit,
	})
	if err != nil {
		return nil, ExecutionError(err)
	}
	out := make([]*chronos.Payload, 0, len(events))
	for idx := range events {
		out = append(out, &chronos.Payload{
			Data: events[idx].Data,
			Metadata: map[string]string{
				EventTypeKey:   events[idx].Type,
				EventIDKey:     fmt.Sprint(events[idx].EventID),
				EventTimeNsKey: fmt.Sprint(events[idx].Timestamp.UnixNano()),
			},
		})
	}
	return &chronos.GetHistoryResponse{Events: out}, nil
}

// ExecutionError translates engine sentinels to wire codes at the
// gateway boundary (section 18.4).
func ExecutionError(err error) error {
	switch {
	case errors.Is(err, execution.ErrWorkflowAlreadyStarted):
		return connect.NewError(connect.CodeAlreadyExists, "workflow already started")
	case errors.Is(err, execution.ErrNamespaceNotFound), errors.Is(err, administration.ErrNamespaceNotFound):
		return connect.NewError(connect.CodeNotFound, "namespace not found")
	case errors.Is(err, execution.ErrExecutionNotFound), errors.Is(err, execution.ErrExecutionClosed):
		return connect.NewError(connect.CodeNotFound, "execution not found")
	case errors.Is(err, execution.ErrBusyWorkflow):
		return Exhausted("BusyWorkflow", err.Error())
	case errors.Is(err, execution.ErrInvalidSignal), errors.Is(err, execution.ErrInvalidQuery):
		return connect.NewError(connect.CodeInvalidArgument, err.Error())
	case errors.Is(err, execution.ErrQueryBufferOverflow):
		return Exhausted("engine.maxBufferedQueries", err.Error())
	case errors.Is(err, execution.ErrQueryRejected), errors.Is(err, execution.ErrQueryFailed):
		return connect.NewError(connect.CodeFailedPrecondition, err.Error())
	case errors.Is(err, execution.ErrInvalidUpdate):
		return connect.NewError(connect.CodeInvalidArgument, err.Error())
	case errors.Is(err, execution.ErrUpdateNotFound):
		return connect.NewError(connect.CodeNotFound, "update not found")
	case errors.Is(err, execution.ErrBusyWorkflowUpdate):
		return Exhausted("BusyWorkflow", err.Error())
	case errors.Is(err, execution.ErrLimitExceeded):
		cause := "PayloadsTooLarge"
		return Exhausted(cause, err.Error())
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
		return connect.NewError(connect.CodeNotFound, "namespace not found")
	case errors.Is(err, administration.ErrNamespaceExists):
		return connect.NewError(connect.CodeAlreadyExists, "namespace already exists")
	case errors.Is(err, administration.ErrInvalidRetention), errors.Is(err, administration.ErrInvalidName), errors.Is(err, administration.ErrDeleteNotConfirmed):
		return connect.NewError(connect.CodeInvalidArgument, err.Error())
	default:
		return connect.Errorf(connect.CodeInternal, "internal error")
	}
}
