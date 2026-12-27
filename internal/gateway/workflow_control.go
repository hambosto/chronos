package gateway

import (
	"context"
	"fmt"
	"uuid"

	"connectrpc.com/connect/v2"

	"github.com/hambosto/chronos/api/chronos"
	"github.com/hambosto/chronos/internal/execution"
)

// CancelWorkflow appends ExecutionCancelRequested (section
// 7.8): cooperative cancellation, at most once per run
// (repeat cancels are no-op successes, DECISIONS §92(12)).
func (h WorkflowHandler) CancelWorkflow(ctx context.Context, req *chronos.CancelWorkflowRequest) (*chronos.CancelWorkflowResponse, error) {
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
	// Chain targeting (§7.8): first_execution_run_id wins over
	// run_id when both are named (engine resolves membership).
	runIDText := req.GetRunId()
	if req.GetFirstExecutionRunId() != "" {
		runIDText = req.GetFirstExecutionRunId()
	}
	var runID uuid.UUID
	if runIDText != "" {
		parsed, parseErr := uuid.Parse(runIDText)
		if parseErr != nil {
			return nil, fmt.Errorf("cancel workflow: %w", connect.NewError(connect.CodeInvalidArgument, "invalid run_id"))
		}
		runID = parsed
	}
	if err := h.Engine.CancelWorkflow(ctx, &execution.CancelRequest{
		NamespaceID: namespace.ID,
		WorkflowID:  req.GetWorkflowId(),
		RunID:       runID,
		Reason:      req.GetReason(),
	}); err != nil {
		return nil, ExecutionError(ctx, err)
	}
	return &chronos.CancelWorkflowResponse{}, nil
}

// TerminateWorkflow forcefully closes one run (section 7.8):
// the reason is REQUIRED (empty fails validation with
// InvalidArgument); details are optional.
func (h WorkflowHandler) TerminateWorkflow(ctx context.Context, req *chronos.TerminateWorkflowRequest) (*chronos.TerminateWorkflowResponse, error) {
	if _, err := RequireKey(ctx, req.GetNamespace(), "write"); err != nil {
		return nil, err
	}
	if err := RequireNamespaceName(req.GetNamespace()); err != nil {
		return nil, err
	}
	if err := RequireWorkflowID(req.GetWorkflowId()); err != nil {
		return nil, err
	}
	if req.GetReason() == "" {
		return nil, fmt.Errorf("terminate workflow: %w", connect.NewError(connect.CodeInvalidArgument, "terminate reason is required"))
	}
	namespace, err := h.Admin.DescribeNamespace(WithNamespaceName(ctx, req.GetNamespace()), req.GetNamespace())
	if err != nil {
		return nil, AdminError(ctx, err)
	}
	runIDText := req.GetRunId()
	if req.GetFirstExecutionRunId() != "" {
		runIDText = req.GetFirstExecutionRunId()
	}
	var runID uuid.UUID
	if runIDText != "" {
		parsed, parseErr := uuid.Parse(runIDText)
		if parseErr != nil {
			return nil, fmt.Errorf("terminate workflow: %w", connect.NewError(connect.CodeInvalidArgument, "invalid run_id"))
		}
		runID = parsed
	}
	if err := h.Engine.TerminateWorkflow(ctx, &execution.ClientTerminateRequest{
		NamespaceID: namespace.ID,
		WorkflowID:  req.GetWorkflowId(),
		RunID:       runID,
		Reason:      req.GetReason(),
		Details:     req.GetDetails(),
	}); err != nil {
		return nil, ExecutionError(ctx, err)
	}
	return &chronos.TerminateWorkflowResponse{}, nil
}
