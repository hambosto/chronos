package gateway

import (
	"context"
	"fmt"
	"uuid"

	"connectrpc.com/connect/v2"

	"github.com/hambosto/chronos/api/chronos"
	"github.com/hambosto/chronos/internal/execution"
)

// FirstEventID is the dense history start; HistoryLimit bounds one page.
const (
	FirstEventID = 1
	HistoryLimit = 1000
)

// DescribeWorkflow describes one execution.
func (h WorkflowHandler) DescribeWorkflow(ctx context.Context, req *chronos.DescribeWorkflowRequest) (*chronos.DescribeWorkflowResponse, error) {
	if _, err := RequireKey(ctx, req.GetNamespace(), "read"); err != nil {
		return nil, err
	}
	if err := requireNamespaceName(req.GetNamespace()); err != nil {
		return nil, err
	}
	if err := requireWorkflowID(req.GetWorkflowId()); err != nil {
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
		return nil, ExecutionError(ctx, err)
	}
	return &chronos.DescribeWorkflowResponse{
		Status:              desc.Status,
		RunId:               desc.RunID.String(),
		WorkflowId:          desc.WorkflowID,
		WorkflowType:        desc.WorkflowType,
		FirstExecutionRunId: desc.FirstExecutionRunID.String(),
	}, nil
}

// GetHistory returns dense history events (I1).
func (h WorkflowHandler) GetHistory(ctx context.Context, req *chronos.GetHistoryRequest) (*chronos.GetHistoryResponse, error) {
	if _, err := RequireKey(ctx, req.GetNamespace(), "read"); err != nil {
		return nil, err
	}
	if err := requireNamespaceName(req.GetNamespace()); err != nil {
		return nil, err
	}
	if err := requireWorkflowID(req.GetWorkflowId()); err != nil {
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
		return nil, ExecutionError(ctx, err)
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
