package gateway

import (
	"context"
	"fmt"

	"connectrpc.com/connect/v2"

	"github.com/hambosto/chronos/api/chronos"
)

// ExecuteMultiOperation is not implemented yet (later milestone).
// All methods in this file return CodeUnimplemented honestly: the M1
// milestone owns Start/Describe/GetHistory only.
func (h WorkflowHandler) ExecuteMultiOperation(_ context.Context, _ *chronos.ExecuteMultiOperationRequest) (*chronos.ExecuteMultiOperationResponse, error) {
	return nil, fmt.Errorf("execute multi operation: %w", connect.NewError(connect.CodeUnimplemented, "not implemented"))
}

// CancelWorkflow is not implemented yet (later milestone).
func (h WorkflowHandler) CancelWorkflow(_ context.Context, _ *chronos.CancelWorkflowRequest) (*chronos.CancelWorkflowResponse, error) {
	return nil, fmt.Errorf("cancel workflow: %w", connect.NewError(connect.CodeUnimplemented, "not implemented"))
}

// TerminateWorkflow is not implemented yet (later milestone).
func (h WorkflowHandler) TerminateWorkflow(_ context.Context, _ *chronos.TerminateWorkflowRequest) (*chronos.TerminateWorkflowResponse, error) {
	return nil, fmt.Errorf("terminate workflow: %w", connect.NewError(connect.CodeUnimplemented, "not implemented"))
}

// ResetWorkflow is not implemented yet (later milestone).
func (h WorkflowHandler) ResetWorkflow(_ context.Context, _ *chronos.ResetWorkflowRequest) (*chronos.ResetWorkflowResponse, error) {
	return nil, fmt.Errorf("reset workflow: %w", connect.NewError(connect.CodeUnimplemented, "not implemented"))
}

// DeleteWorkflow is not implemented yet (later milestone).
func (h WorkflowHandler) DeleteWorkflow(_ context.Context, _ *chronos.DeleteWorkflowRequest) (*chronos.DeleteWorkflowResponse, error) {
	return nil, fmt.Errorf("delete workflow: %w", connect.NewError(connect.CodeUnimplemented, "not implemented"))
}

// PauseWorkflow is not implemented yet (later milestone).
func (h WorkflowHandler) PauseWorkflow(_ context.Context, _ *chronos.PauseWorkflowRequest) (*chronos.PauseWorkflowResponse, error) {
	return nil, fmt.Errorf("pause workflow: %w", connect.NewError(connect.CodeUnimplemented, "not implemented"))
}

// UnpauseWorkflow is not implemented yet (later milestone).
func (h WorkflowHandler) UnpauseWorkflow(_ context.Context, _ *chronos.UnpauseWorkflowRequest) (*chronos.UnpauseWorkflowResponse, error) {
	return nil, fmt.Errorf("unpause workflow: %w", connect.NewError(connect.CodeUnimplemented, "not implemented"))
}

// UpdateWorkflowOptions is not implemented yet (later milestone).
func (h WorkflowHandler) UpdateWorkflowOptions(_ context.Context, _ *chronos.UpdateWorkflowOptionsRequest) (*chronos.UpdateWorkflowOptionsResponse, error) {
	return nil, fmt.Errorf("update workflow options: %w", connect.NewError(connect.CodeUnimplemented, "not implemented"))
}

// GetHistoryReverse is not implemented yet (later milestone).
func (h WorkflowHandler) GetHistoryReverse(_ context.Context, _ *chronos.GetHistoryReverseRequest) (*chronos.GetHistoryReverseResponse, error) {
	return nil, fmt.Errorf("get history reverse: %w", connect.NewError(connect.CodeUnimplemented, "not implemented"))
}

// ListWorkflows is not implemented yet (later milestone).
func (h WorkflowHandler) ListWorkflows(_ context.Context, _ *chronos.ListWorkflowsRequest) (*chronos.ListWorkflowsResponse, error) {
	return nil, fmt.Errorf("list workflows: %w", connect.NewError(connect.CodeUnimplemented, "not implemented"))
}

// ScanWorkflows is not implemented yet (later milestone).
func (h WorkflowHandler) ScanWorkflows(_ context.Context, _ *chronos.ScanWorkflowsRequest) (*chronos.ScanWorkflowsResponse, error) {
	return nil, fmt.Errorf("scan workflows: %w", connect.NewError(connect.CodeUnimplemented, "not implemented"))
}

// ListOpenWorkflows is not implemented yet (later milestone).
func (h WorkflowHandler) ListOpenWorkflows(_ context.Context, _ *chronos.ListOpenWorkflowsRequest) (*chronos.ListOpenWorkflowsResponse, error) {
	return nil, fmt.Errorf("list open workflows: %w", connect.NewError(connect.CodeUnimplemented, "not implemented"))
}

// ListClosedWorkflows is not implemented yet (later milestone).
func (h WorkflowHandler) ListClosedWorkflows(_ context.Context, _ *chronos.ListClosedWorkflowsRequest) (*chronos.ListClosedWorkflowsResponse, error) {
	return nil, fmt.Errorf("list closed workflows: %w", connect.NewError(connect.CodeUnimplemented, "not implemented"))
}

// CountWorkflows is not implemented yet (later milestone).
func (h WorkflowHandler) CountWorkflows(_ context.Context, _ *chronos.CountWorkflowsRequest) (*chronos.CountWorkflowsResponse, error) {
	return nil, fmt.Errorf("count workflows: %w", connect.NewError(connect.CodeUnimplemented, "not implemented"))
}

// ListArchivedExecutions is not implemented yet (later milestone).
func (h WorkflowHandler) ListArchivedExecutions(_ context.Context, _ *chronos.ListArchivedExecutionsRequest) (*chronos.ListArchivedExecutionsResponse, error) {
	return nil, fmt.Errorf("list archived executions: %w", connect.NewError(connect.CodeUnimplemented, "not implemented"))
}

// GetArchivedHistory is not implemented yet (later milestone).
func (h WorkflowHandler) GetArchivedHistory(_ context.Context, _ *chronos.GetArchivedHistoryRequest) (*chronos.GetArchivedHistoryResponse, error) {
	return nil, fmt.Errorf("get archived history: %w", connect.NewError(connect.CodeUnimplemented, "not implemented"))
}

// PollWorkflowVirtualTime is not implemented yet (later milestone).
func (h WorkflowHandler) PollWorkflowVirtualTime(_ context.Context, _ *chronos.PollWorkflowVirtualTimeRequest) (*chronos.PollWorkflowVirtualTimeResponse, error) {
	return nil, fmt.Errorf("poll workflow virtual time: %w", connect.NewError(connect.CodeUnimplemented, "not implemented"))
}

// CreateActivityRule is not implemented yet (later milestone).
func (h WorkflowHandler) CreateActivityRule(_ context.Context, _ *chronos.CreateActivityRuleRequest) (*chronos.CreateActivityRuleResponse, error) {
	return nil, fmt.Errorf("create activity rule: %w", connect.NewError(connect.CodeUnimplemented, "not implemented"))
}

// DescribeActivityRule is not implemented yet (later milestone).
func (h WorkflowHandler) DescribeActivityRule(_ context.Context, _ *chronos.DescribeActivityRuleRequest) (*chronos.DescribeActivityRuleResponse, error) {
	return nil, fmt.Errorf("describe activity rule: %w", connect.NewError(connect.CodeUnimplemented, "not implemented"))
}

// DeleteActivityRule is not implemented yet (later milestone).
func (h WorkflowHandler) DeleteActivityRule(_ context.Context, _ *chronos.DeleteActivityRuleRequest) (*chronos.DeleteActivityRuleResponse, error) {
	return nil, fmt.Errorf("delete activity rule: %w", connect.NewError(connect.CodeUnimplemented, "not implemented"))
}

// ListActivityRules is not implemented yet (later milestone).
func (h WorkflowHandler) ListActivityRules(_ context.Context, _ *chronos.ListActivityRulesRequest) (*chronos.ListActivityRulesResponse, error) {
	return nil, fmt.Errorf("list activity rules: %w", connect.NewError(connect.CodeUnimplemented, "not implemented"))
}

// TriggerActivityRule is not implemented yet (later milestone).
func (h WorkflowHandler) TriggerActivityRule(_ context.Context, _ *chronos.TriggerActivityRuleRequest) (*chronos.TriggerActivityRuleResponse, error) {
	return nil, fmt.Errorf("trigger activity rule: %w", connect.NewError(connect.CodeUnimplemented, "not implemented"))
}
