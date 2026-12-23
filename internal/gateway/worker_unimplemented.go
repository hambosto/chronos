package gateway

import (
	"context"

	"connectrpc.com/connect/v2"
	chronos "github.com/hambosto/chronos/api/chronos"
)

// The remaining WorkerService RPCs are not implemented yet (later
// milestones). All methods in this file return CodeUnimplemented
// honestly: M2.4 owns the workflow-task poll/complete/fail/timeout
// and describe surface only.

// PollActivityTasks is not implemented yet (M3).
func (h WorkerHandler) PollActivityTasks(_ context.Context, _ *chronos.PollActivityTasksRequest) (*chronos.PollActivityTasksResponse, error) {
	return nil, connect.NewError(connect.CodeUnimplemented, "not implemented")
}

// RecordHeartbeat is not implemented yet (M3.4).
func (h WorkerHandler) RecordHeartbeat(_ context.Context, _ *chronos.RecordHeartbeatRequest) (*chronos.RecordHeartbeatResponse, error) {
	return nil, connect.NewError(connect.CodeUnimplemented, "not implemented")
}

// RecordHeartbeatById is not implemented yet (M3.4).
func (h WorkerHandler) RecordHeartbeatById(_ context.Context, _ *chronos.RecordHeartbeatByIdRequest) (*chronos.RecordHeartbeatByIdResponse, error) {
	return nil, connect.NewError(connect.CodeUnimplemented, "not implemented")
}

// CompleteActivity is not implemented yet (M3.1).
func (h WorkerHandler) CompleteActivity(_ context.Context, _ *chronos.CompleteActivityRequest) (*chronos.CompleteActivityResponse, error) {
	return nil, connect.NewError(connect.CodeUnimplemented, "not implemented")
}

// CompleteActivityById is not implemented yet (M3.5).
func (h WorkerHandler) CompleteActivityById(_ context.Context, _ *chronos.CompleteActivityByIdRequest) (*chronos.CompleteActivityByIdResponse, error) {
	return nil, connect.NewError(connect.CodeUnimplemented, "not implemented")
}

// FailActivity is not implemented yet (M3.1).
func (h WorkerHandler) FailActivity(_ context.Context, _ *chronos.FailActivityRequest) (*chronos.FailActivityResponse, error) {
	return nil, connect.NewError(connect.CodeUnimplemented, "not implemented")
}

// FailActivityById is not implemented yet (M3.5).
func (h WorkerHandler) FailActivityById(_ context.Context, _ *chronos.FailActivityByIdRequest) (*chronos.FailActivityByIdResponse, error) {
	return nil, connect.NewError(connect.CodeUnimplemented, "not implemented")
}

// CancelActivity is not implemented yet (M3.6).
func (h WorkerHandler) CancelActivity(_ context.Context, _ *chronos.CancelActivityRequest) (*chronos.CancelActivityResponse, error) {
	return nil, connect.NewError(connect.CodeUnimplemented, "not implemented")
}

// CancelActivityById is not implemented yet (M3.6).
func (h WorkerHandler) CancelActivityById(_ context.Context, _ *chronos.CancelActivityByIdRequest) (*chronos.CancelActivityByIdResponse, error) {
	return nil, connect.NewError(connect.CodeUnimplemented, "not implemented")
}

// ResetAffinityQueue is not implemented yet (M13a.25).
func (h WorkerHandler) ResetAffinityQueue(_ context.Context, _ *chronos.ResetAffinityQueueRequest) (*chronos.ResetAffinityQueueResponse, error) {
	return nil, connect.NewError(connect.CodeUnimplemented, "not implemented")
}

// ShutdownWorker is not implemented yet (M13b.25).
func (h WorkerHandler) ShutdownWorker(_ context.Context, _ *chronos.ShutdownWorkerRequest) (*chronos.ShutdownWorkerResponse, error) {
	return nil, connect.NewError(connect.CodeUnimplemented, "not implemented")
}

// RecordWorkerHeartbeat is not implemented yet (M13a.35).
func (h WorkerHandler) RecordWorkerHeartbeat(_ context.Context, _ *chronos.RecordWorkerHeartbeatRequest) (*chronos.RecordWorkerHeartbeatResponse, error) {
	return nil, connect.NewError(connect.CodeUnimplemented, "not implemented")
}

// ListWorkers is not implemented yet (M13a.35).
func (h WorkerHandler) ListWorkers(_ context.Context, _ *chronos.ListWorkersRequest) (*chronos.ListWorkersResponse, error) {
	return nil, connect.NewError(connect.CodeUnimplemented, "not implemented")
}

// DescribeWorker is not implemented yet (M13a.35).
func (h WorkerHandler) DescribeWorker(_ context.Context, _ *chronos.DescribeWorkerRequest) (*chronos.DescribeWorkerResponse, error) {
	return nil, connect.NewError(connect.CodeUnimplemented, "not implemented")
}

// CountWorkers is not implemented yet (M13a.35).
func (h WorkerHandler) CountWorkers(_ context.Context, _ *chronos.CountWorkersRequest) (*chronos.CountWorkersResponse, error) {
	return nil, connect.NewError(connect.CodeUnimplemented, "not implemented")
}

// GetWorkerSettings is not implemented yet (M13b.8).
func (h WorkerHandler) GetWorkerSettings(_ context.Context, _ *chronos.GetWorkerSettingsRequest) (*chronos.GetWorkerSettingsResponse, error) {
	return nil, connect.NewError(connect.CodeUnimplemented, "not implemented")
}

// UpdateWorkerSettings is not implemented yet (M13b.8).
func (h WorkerHandler) UpdateWorkerSettings(_ context.Context, _ *chronos.UpdateWorkerSettingsRequest) (*chronos.UpdateWorkerSettingsResponse, error) {
	return nil, connect.NewError(connect.CodeUnimplemented, "not implemented")
}

// ListTaskQueuePartitions is not implemented yet (M13a.34).
func (h WorkerHandler) ListTaskQueuePartitions(_ context.Context, _ *chronos.ListTaskQueuePartitionsRequest) (*chronos.ListTaskQueuePartitionsResponse, error) {
	return nil, connect.NewError(connect.CodeUnimplemented, "not implemented")
}

// UpdateTaskQueueConfig is not implemented yet (M13a.33).
func (h WorkerHandler) UpdateTaskQueueConfig(_ context.Context, _ *chronos.UpdateTaskQueueConfigRequest) (*chronos.UpdateTaskQueueConfigResponse, error) {
	return nil, connect.NewError(connect.CodeUnimplemented, "not implemented")
}

// GetSystemInfo is not implemented yet (M13b.17).
func (h WorkerHandler) GetSystemInfo(_ context.Context, _ *chronos.GetSystemInfoRequest) (*chronos.GetSystemInfoResponse, error) {
	return nil, connect.NewError(connect.CodeUnimplemented, "not implemented")
}

// CompleteQueryTask is not implemented yet (M5.2).
func (h WorkerHandler) CompleteQueryTask(_ context.Context, _ *chronos.CompleteQueryTaskRequest) (*chronos.CompleteQueryTaskResponse, error) {
	return nil, connect.NewError(connect.CodeUnimplemented, "not implemented")
}
