package gateway

import (
	"context"
	"fmt"
	"uuid"

	"connectrpc.com/connect/v2"

	"github.com/hambosto/chronos/api/chronos"
	"github.com/hambosto/chronos/internal/execution"
)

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
		QueryID:     QueryIDOrMint(req.GetQueryId()),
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
	resp, err := h.Engine.PollUpdateLongPoll(ctx, &execution.UpdateRequest{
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
