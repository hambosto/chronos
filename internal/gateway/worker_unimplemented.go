package gateway

import (
	"context"
	"fmt"

	"connectrpc.com/connect/v2"

	"github.com/hambosto/chronos/api/chronos"
)

// The remaining WorkerService RPCs are not implemented yet (later
// milestones). All methods in this file return CodeUnimplemented
// honestly: M2.4 owns the workflow-task poll/complete/fail/timeout
// and describe surface only.

// ResetAffinityQueue is not implemented yet (M13a.25).
func (h WorkerHandler) ResetAffinityQueue(_ context.Context, _ *chronos.ResetAffinityQueueRequest) (*chronos.ResetAffinityQueueResponse, error) {
	return nil, fmt.Errorf("reset affinity queue: %w", connect.NewError(connect.CodeUnimplemented, "not implemented"))
}

// ShutdownWorker is not implemented yet (M13b.25).
func (h WorkerHandler) ShutdownWorker(_ context.Context, _ *chronos.ShutdownWorkerRequest) (*chronos.ShutdownWorkerResponse, error) {
	return nil, fmt.Errorf("shutdown worker: %w", connect.NewError(connect.CodeUnimplemented, "not implemented"))
}

// RecordWorkerHeartbeat is not implemented yet (M13a.35).
func (h WorkerHandler) RecordWorkerHeartbeat(_ context.Context, _ *chronos.RecordWorkerHeartbeatRequest) (*chronos.RecordWorkerHeartbeatResponse, error) {
	return nil, fmt.Errorf("record worker heartbeat: %w", connect.NewError(connect.CodeUnimplemented, "not implemented"))
}

// ListWorkers is not implemented yet (M13a.35).
func (h WorkerHandler) ListWorkers(_ context.Context, _ *chronos.ListWorkersRequest) (*chronos.ListWorkersResponse, error) {
	return nil, fmt.Errorf("list workers: %w", connect.NewError(connect.CodeUnimplemented, "not implemented"))
}

// DescribeWorker is not implemented yet (M13a.35).
func (h WorkerHandler) DescribeWorker(_ context.Context, _ *chronos.DescribeWorkerRequest) (*chronos.DescribeWorkerResponse, error) {
	return nil, fmt.Errorf("describe worker: %w", connect.NewError(connect.CodeUnimplemented, "not implemented"))
}

// CountWorkers is not implemented yet (M13a.35).
func (h WorkerHandler) CountWorkers(_ context.Context, _ *chronos.CountWorkersRequest) (*chronos.CountWorkersResponse, error) {
	return nil, fmt.Errorf("count workers: %w", connect.NewError(connect.CodeUnimplemented, "not implemented"))
}

// GetWorkerSettings is not implemented yet (M13b.8).
func (h WorkerHandler) GetWorkerSettings(_ context.Context, _ *chronos.GetWorkerSettingsRequest) (*chronos.GetWorkerSettingsResponse, error) {
	return nil, fmt.Errorf("get worker settings: %w", connect.NewError(connect.CodeUnimplemented, "not implemented"))
}

// UpdateWorkerSettings is not implemented yet (M13b.8).
func (h WorkerHandler) UpdateWorkerSettings(_ context.Context, _ *chronos.UpdateWorkerSettingsRequest) (*chronos.UpdateWorkerSettingsResponse, error) {
	return nil, fmt.Errorf("update worker settings: %w", connect.NewError(connect.CodeUnimplemented, "not implemented"))
}

// ListTaskQueuePartitions is not implemented yet (M13a.34).
func (h WorkerHandler) ListTaskQueuePartitions(_ context.Context, _ *chronos.ListTaskQueuePartitionsRequest) (*chronos.ListTaskQueuePartitionsResponse, error) {
	return nil, fmt.Errorf("list task queue partitions: %w", connect.NewError(connect.CodeUnimplemented, "not implemented"))
}

// UpdateTaskQueueConfig is not implemented yet (M13a.33).
func (h WorkerHandler) UpdateTaskQueueConfig(_ context.Context, _ *chronos.UpdateTaskQueueConfigRequest) (*chronos.UpdateTaskQueueConfigResponse, error) {
	return nil, fmt.Errorf("update task queue config: %w", connect.NewError(connect.CodeUnimplemented, "not implemented"))
}

// GetSystemInfo is not implemented yet (M13b.17).
func (h WorkerHandler) GetSystemInfo(_ context.Context, _ *chronos.GetSystemInfoRequest) (*chronos.GetSystemInfoResponse, error) {
	return nil, fmt.Errorf("get system info: %w", connect.NewError(connect.CodeUnimplemented, "not implemented"))
}
