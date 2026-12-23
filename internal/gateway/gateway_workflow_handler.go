package gateway

import (
	"context"
	"errors"
	"uuid"

	"connectrpc.com/connect/v2"
	chronos "github.com/hambosto/chronos/api/chronos"
	"github.com/hambosto/chronos/internal/administration"
	"github.com/hambosto/chronos/internal/execution"
	"github.com/hambosto/chronos/internal/persistence"
	"github.com/hambosto/chronos/internal/settings"
	"go.uber.org/zap"
)

// WorkflowEngine is the gateway's consumer-declared engine port
// (section 18.2): the M1 operations the workflow handler serves.
type WorkflowEngine interface {
	StartWorkflow(ctx context.Context, req execution.StartRequest) (uuid.UUID, error)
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
	key, ok := VerifiedKeyFromContext(ctx)
	if !ok {
		return nil, connect.NewError(connect.CodeUnauthenticated, "missing verified identity")
	}
	if err := key.RequireNamespace(req.GetNamespace(), "write"); err != nil {
		return nil, err
	}
	if h.Logger != nil {
		if verdict := settings.Defaults().CheckPayload(int64(len(req.GetInput().GetData()))); verdict.Warn {
			h.Logger.Warn("payload size warning", zap.String("cause", verdict.Cause))
		}
	}
	ns, err := h.Admin.DescribeNamespace(ctx, req.GetNamespace())
	if err != nil {
		return nil, AdminError(err)
	}
	runID, err := h.Engine.StartWorkflow(ctx, execution.StartRequest{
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

// DescribeWorkflow describes one execution.
func (h WorkflowHandler) DescribeWorkflow(ctx context.Context, req *chronos.DescribeWorkflowRequest) (*chronos.DescribeWorkflowResponse, error) {
	key, ok := VerifiedKeyFromContext(ctx)
	if !ok {
		return nil, connect.NewError(connect.CodeUnauthenticated, "missing verified identity")
	}
	if err := key.RequireNamespace(req.GetNamespace(), "read"); err != nil {
		return nil, err
	}
	ns, err := h.Admin.DescribeNamespace(ctx, req.GetNamespace())
	if err != nil {
		return nil, AdminError(err)
	}
	var runID uuid.UUID
	if req.GetRunId() != "" {
		parsed, parseErr := uuid.Parse(req.GetRunId())
		if parseErr != nil {
			return nil, connect.NewError(connect.CodeInvalidArgument, "invalid run_id")
		}
		runID = parsed
	}
	desc, err := h.Engine.DescribeWorkflow(ctx, execution.DescribeRequest{
		NamespaceID: ns.ID, WorkflowID: req.GetWorkflowId(), RunID: runID,
	})
	if err != nil {
		return nil, ExecutionError(err)
	}
	return &chronos.DescribeWorkflowResponse{Status: desc.Status}, nil
}

// GetHistory returns dense history events (I1).
func (h WorkflowHandler) GetHistory(ctx context.Context, req *chronos.GetHistoryRequest) (*chronos.GetHistoryResponse, error) {
	key, ok := VerifiedKeyFromContext(ctx)
	if !ok {
		return nil, connect.NewError(connect.CodeUnauthenticated, "missing verified identity")
	}
	if err := key.RequireNamespace(req.GetNamespace(), "read"); err != nil {
		return nil, err
	}
	ns, err := h.Admin.DescribeNamespace(ctx, req.GetNamespace())
	if err != nil {
		return nil, AdminError(err)
	}
	var runID uuid.UUID
	if req.GetRunId() != "" {
		parsed, parseErr := uuid.Parse(req.GetRunId())
		if parseErr != nil {
			return nil, connect.NewError(connect.CodeInvalidArgument, "invalid run_id")
		}
		runID = parsed
	}
	events, err := h.Engine.GetHistory(ctx, execution.HistoryRequest{
		NamespaceID: ns.ID, WorkflowID: req.GetWorkflowId(), RunID: runID,
		FromEventID: 1, Limit: 1000,
	})
	if err != nil {
		return nil, ExecutionError(err)
	}
	out := make([]*chronos.Payload, 0, len(events))
	for _, event := range events {
		out = append(out, &chronos.Payload{
			Data:     event.Data,
			Metadata: map[string]string{"event_type": event.Type},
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
	case errors.Is(err, execution.ErrExecutionNotFound):
		return connect.NewError(connect.CodeNotFound, "execution not found")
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
