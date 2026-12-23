package gateway

import (
	"context"

	"connectrpc.com/connect/v2"
	chronos "github.com/hambosto/chronos/api/chronos"
)

// ExecuteMultiOperation is not implemented yet (later milestone).
// All methods in this file return CodeUnimplemented honestly: the M1
// milestone owns Start/Describe/GetHistory only.
func (h WorkflowHandler) ExecuteMultiOperation(_ context.Context, _ *chronos.ExecuteMultiOperationRequest) (*chronos.ExecuteMultiOperationResponse, error) {
	return nil, connect.NewError(connect.CodeUnimplemented, "not implemented")
}

// SignalWorkflow is not implemented yet (later milestone).
func (h WorkflowHandler) SignalWorkflow(_ context.Context, _ *chronos.SignalWorkflowRequest) (*chronos.SignalWorkflowResponse, error) {
	return nil, connect.NewError(connect.CodeUnimplemented, "not implemented")
}

// SignalOrStartWorkflow is not implemented yet (later milestone).
func (h WorkflowHandler) SignalOrStartWorkflow(_ context.Context, _ *chronos.SignalOrStartWorkflowRequest) (*chronos.SignalOrStartWorkflowResponse, error) {
	return nil, connect.NewError(connect.CodeUnimplemented, "not implemented")
}

// QueryWorkflow is not implemented yet (later milestone).
func (h WorkflowHandler) QueryWorkflow(_ context.Context, _ *chronos.QueryWorkflowRequest) (*chronos.QueryWorkflowResponse, error) {
	return nil, connect.NewError(connect.CodeUnimplemented, "not implemented")
}

// UpdateWorkflow is not implemented yet (later milestone).
func (h WorkflowHandler) UpdateWorkflow(_ context.Context, _ *chronos.UpdateWorkflowRequest) (*chronos.UpdateWorkflowResponse, error) {
	return nil, connect.NewError(connect.CodeUnimplemented, "not implemented")
}

// PollUpdate is not implemented yet (later milestone).
func (h WorkflowHandler) PollUpdate(_ context.Context, _ *chronos.PollUpdateRequest) (*chronos.PollUpdateResponse, error) {
	return nil, connect.NewError(connect.CodeUnimplemented, "not implemented")
}

// CancelWorkflow is not implemented yet (later milestone).
func (h WorkflowHandler) CancelWorkflow(_ context.Context, _ *chronos.CancelWorkflowRequest) (*chronos.CancelWorkflowResponse, error) {
	return nil, connect.NewError(connect.CodeUnimplemented, "not implemented")
}

// TerminateWorkflow is not implemented yet (later milestone).
func (h WorkflowHandler) TerminateWorkflow(_ context.Context, _ *chronos.TerminateWorkflowRequest) (*chronos.TerminateWorkflowResponse, error) {
	return nil, connect.NewError(connect.CodeUnimplemented, "not implemented")
}

// ResetWorkflow is not implemented yet (later milestone).
func (h WorkflowHandler) ResetWorkflow(_ context.Context, _ *chronos.ResetWorkflowRequest) (*chronos.ResetWorkflowResponse, error) {
	return nil, connect.NewError(connect.CodeUnimplemented, "not implemented")
}

// DeleteWorkflow is not implemented yet (later milestone).
func (h WorkflowHandler) DeleteWorkflow(_ context.Context, _ *chronos.DeleteWorkflowRequest) (*chronos.DeleteWorkflowResponse, error) {
	return nil, connect.NewError(connect.CodeUnimplemented, "not implemented")
}

// PauseWorkflow is not implemented yet (later milestone).
func (h WorkflowHandler) PauseWorkflow(_ context.Context, _ *chronos.PauseWorkflowRequest) (*chronos.PauseWorkflowResponse, error) {
	return nil, connect.NewError(connect.CodeUnimplemented, "not implemented")
}

// UnpauseWorkflow is not implemented yet (later milestone).
func (h WorkflowHandler) UnpauseWorkflow(_ context.Context, _ *chronos.UnpauseWorkflowRequest) (*chronos.UnpauseWorkflowResponse, error) {
	return nil, connect.NewError(connect.CodeUnimplemented, "not implemented")
}

// UpdateWorkflowOptions is not implemented yet (later milestone).
func (h WorkflowHandler) UpdateWorkflowOptions(_ context.Context, _ *chronos.UpdateWorkflowOptionsRequest) (*chronos.UpdateWorkflowOptionsResponse, error) {
	return nil, connect.NewError(connect.CodeUnimplemented, "not implemented")
}

// GetHistoryReverse is not implemented yet (later milestone).
func (h WorkflowHandler) GetHistoryReverse(_ context.Context, _ *chronos.GetHistoryReverseRequest) (*chronos.GetHistoryReverseResponse, error) {
	return nil, connect.NewError(connect.CodeUnimplemented, "not implemented")
}

// ListWorkflows is not implemented yet (later milestone).
func (h WorkflowHandler) ListWorkflows(_ context.Context, _ *chronos.ListWorkflowsRequest) (*chronos.ListWorkflowsResponse, error) {
	return nil, connect.NewError(connect.CodeUnimplemented, "not implemented")
}

// ScanWorkflows is not implemented yet (later milestone).
func (h WorkflowHandler) ScanWorkflows(_ context.Context, _ *chronos.ScanWorkflowsRequest) (*chronos.ScanWorkflowsResponse, error) {
	return nil, connect.NewError(connect.CodeUnimplemented, "not implemented")
}

// ListOpenWorkflows is not implemented yet (later milestone).
func (h WorkflowHandler) ListOpenWorkflows(_ context.Context, _ *chronos.ListOpenWorkflowsRequest) (*chronos.ListOpenWorkflowsResponse, error) {
	return nil, connect.NewError(connect.CodeUnimplemented, "not implemented")
}

// ListClosedWorkflows is not implemented yet (later milestone).
func (h WorkflowHandler) ListClosedWorkflows(_ context.Context, _ *chronos.ListClosedWorkflowsRequest) (*chronos.ListClosedWorkflowsResponse, error) {
	return nil, connect.NewError(connect.CodeUnimplemented, "not implemented")
}

// CountWorkflows is not implemented yet (later milestone).
func (h WorkflowHandler) CountWorkflows(_ context.Context, _ *chronos.CountWorkflowsRequest) (*chronos.CountWorkflowsResponse, error) {
	return nil, connect.NewError(connect.CodeUnimplemented, "not implemented")
}

// ListArchivedExecutions is not implemented yet (later milestone).
func (h WorkflowHandler) ListArchivedExecutions(_ context.Context, _ *chronos.ListArchivedExecutionsRequest) (*chronos.ListArchivedExecutionsResponse, error) {
	return nil, connect.NewError(connect.CodeUnimplemented, "not implemented")
}

// GetArchivedHistory is not implemented yet (later milestone).
func (h WorkflowHandler) GetArchivedHistory(_ context.Context, _ *chronos.GetArchivedHistoryRequest) (*chronos.GetArchivedHistoryResponse, error) {
	return nil, connect.NewError(connect.CodeUnimplemented, "not implemented")
}

// PollWorkflowVirtualTime is not implemented yet (later milestone).
func (h WorkflowHandler) PollWorkflowVirtualTime(_ context.Context, _ *chronos.PollWorkflowVirtualTimeRequest) (*chronos.PollWorkflowVirtualTimeResponse, error) {
	return nil, connect.NewError(connect.CodeUnimplemented, "not implemented")
}

// CreateActivityRule is not implemented yet (later milestone).
func (h WorkflowHandler) CreateActivityRule(_ context.Context, _ *chronos.CreateActivityRuleRequest) (*chronos.CreateActivityRuleResponse, error) {
	return nil, connect.NewError(connect.CodeUnimplemented, "not implemented")
}

// DescribeActivityRule is not implemented yet (later milestone).
func (h WorkflowHandler) DescribeActivityRule(_ context.Context, _ *chronos.DescribeActivityRuleRequest) (*chronos.DescribeActivityRuleResponse, error) {
	return nil, connect.NewError(connect.CodeUnimplemented, "not implemented")
}

// DeleteActivityRule is not implemented yet (later milestone).
func (h WorkflowHandler) DeleteActivityRule(_ context.Context, _ *chronos.DeleteActivityRuleRequest) (*chronos.DeleteActivityRuleResponse, error) {
	return nil, connect.NewError(connect.CodeUnimplemented, "not implemented")
}

// ListActivityRules is not implemented yet (later milestone).
func (h WorkflowHandler) ListActivityRules(_ context.Context, _ *chronos.ListActivityRulesRequest) (*chronos.ListActivityRulesResponse, error) {
	return nil, connect.NewError(connect.CodeUnimplemented, "not implemented")
}

// TriggerActivityRule is not implemented yet (later milestone).
func (h WorkflowHandler) TriggerActivityRule(_ context.Context, _ *chronos.TriggerActivityRuleRequest) (*chronos.TriggerActivityRuleResponse, error) {
	return nil, connect.NewError(connect.CodeUnimplemented, "not implemented")
}
