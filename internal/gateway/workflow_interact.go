package gateway

import (
	"context"
	"fmt"
	"time"
	"uuid"

	"connectrpc.com/connect/v2"

	"github.com/hambosto/chronos/api/chronos"
	"github.com/hambosto/chronos/internal/execution"
)

// PollUpdateTimeout caps one update long-poll server-side
// (upstream DefaultLongPollTimeout = 60s).
const PollUpdateTimeout = 60 * time.Second

// QueryIDOrMint returns the caller query ID when set, else mints one.
func QueryIDOrMint(queryID string) string {
	if queryID != "" {
		return queryID
	}
	return uuid.NewV7().String()
}

// QueryWorkflow answers one query from workflow state
// (section 7.6); the engine blocks until a worker answers
// or a reject condition fires.
func (h WorkflowHandler) QueryWorkflow(ctx context.Context, req *chronos.QueryWorkflowRequest) (*chronos.QueryWorkflowResponse, error) {
	if _, err := RequireKey(ctx, req.GetNamespace(), "read"); err != nil {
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
			return nil, fmt.Errorf("query workflow: %w", connect.NewError(connect.CodeInvalidArgument, "invalid run_id"))
		}
		runID = parsed
	}
	outcome, err := h.Engine.QueryWorkflow(ctx, &execution.QueryRequest{
		NamespaceID:     namespace.ID,
		WorkflowID:      req.GetWorkflowId(),
		RunID:           runID,
		Type:            req.GetQueryType(),
		Input:           req.GetInput().GetData(),
		QueryID:         QueryIDOrMint(req.GetQueryId()),
		RejectCondition: req.GetRejectCondition(),
	})
	if err != nil {
		return nil, ExecutionError(ctx, err)
	}
	if outcome.Rejected {
		return &chronos.QueryWorkflowResponse{
			Rejected:       true,
			RejectedStatus: outcome.RejectedStatus,
		}, nil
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
			return nil, fmt.Errorf("update workflow: %w", connect.NewError(connect.CodeInvalidArgument, "invalid run_id"))
		}
		runID = parsed
	}
	// Empty update ID is minted (upstream
	// workflow_handler.go:5620-5622) and returned in the
	// response so the caller can poll it.
	updateID := req.GetRequestId()
	if updateID == "" {
		updateID = uuid.NewV7().String()
	}
	resp, err := h.Engine.UpdateWorkflow(ctx, &execution.UpdateRequest{
		NamespaceID: namespace.ID,
		WorkflowID:  req.GetWorkflowId(),
		RunID:       runID,
		Name:        req.GetUpdateName(),
		Input:       req.GetInput().GetData(),
		Identity:    req.GetIdentity(),
		RequestID:   updateID,
		UpdateID:    updateID,
		Headers:     req.GetHeaders(),
		WaitStage:   req.GetWaitStage(),
	})
	if err != nil {
		return nil, ExecutionError(ctx, err)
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
			return nil, fmt.Errorf("poll update: %w", connect.NewError(connect.CodeInvalidArgument, "invalid run_id"))
		}
		runID = parsed
	}
	// Server-capped 60s long-poll (upstream
	// workflow_handler.go:5698-5699 WithTimeout
	// DefaultLongPollTimeout): the engine returns the last
	// known stage on deadline (soft timeout), never an error.
	pollCtx, cancel := context.WithTimeout(ctx, PollUpdateTimeout)
	defer cancel()
	resp, err := h.Engine.PollUpdateLongPoll(pollCtx, &execution.UpdateRequest{
		NamespaceID: namespace.ID,
		WorkflowID:  req.GetWorkflowId(),
		RunID:       runID,
		UpdateID:    req.GetUpdateId(),
		RequestID:   req.GetUpdateId(),
	})
	if err != nil {
		return nil, ExecutionError(ctx, err)
	}
	return &chronos.PollUpdateResponse{
		Stage:        resp.Stage,
		Outcome:      &chronos.Payload{Data: resp.OutcomeData},
		Failure:      &chronos.Payload{Data: resp.FailureData},
		RejectReason: resp.RejectReason,
	}, nil
}
