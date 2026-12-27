package repository

import (
	"context"
	"fmt"

	"github.com/hambosto/chronos/internal/execution"
	"github.com/hambosto/chronos/internal/persistence/query"
)

// Row delegates (section 18.2): the execution-row methods of the
// execution slice's Transaction, each delegating 1:1 to the
// execution repository bound to this transaction.

// LockExecution locks one execution row.
func (r Repositories) LockExecution(ctx context.Context, in execution.Key) (execution.Execution, error) {
	row, err := r.Executions.LockExecution(ctx, in)
	if err != nil {
		return execution.Execution{}, fmt.Errorf("repository: lock execution: %w", err)
	}
	return r.ExecutionRow(&row), nil
}

// ExecutionSnapshot reads one execution row without locking.
func (r Repositories) ExecutionSnapshot(ctx context.Context, in execution.Key) (execution.Execution, error) {
	row, err := r.Executions.Snapshot(ctx, in)
	if err != nil {
		return execution.Execution{}, fmt.Errorf("repository: execution snapshot: %w", err)
	}
	return r.ExecutionRow(&row), nil
}

// LockClosedExecutions locks retained closed executions, newest first.
func (r Repositories) LockClosedExecutions(ctx context.Context, in execution.WorkflowKey) ([]execution.Execution, error) {
	rows, err := r.Executions.LockClosedExecutions(ctx, in)
	if err != nil {
		return nil, fmt.Errorf("repository: lock closed executions: %w", err)
	}
	out := make([]execution.Execution, 0, len(rows))
	for i := range rows {
		out = append(out, r.ExecutionRow(&rows[i]))
	}
	return out, nil
}

// ExecutionByRequestID returns the execution a transport request_id started.
func (r Repositories) ExecutionByRequestID(ctx context.Context, in execution.RequestIDKey) (execution.Execution, error) {
	row, err := r.Executions.GetByRequestID(ctx, in)
	if err != nil {
		return execution.Execution{}, fmt.Errorf("repository: execution by request id: %w", err)
	}
	return r.ExecutionRow(&row), nil
}

// InsertExecution inserts one execution row inside the transaction.
func (r Repositories) InsertExecution(ctx context.Context, in *execution.Execution) error {
	if err := r.Executions.InsertRow(ctx, in); err != nil {
		return fmt.Errorf("repository: insert execution: %w", err)
	}
	return nil
}

// UpdateExecution applies one CAS execution-state update.
func (r Repositories) UpdateExecution(ctx context.Context, in *execution.Write) error {
	if err := r.Executions.UpdateState(ctx, in); err != nil {
		return fmt.Errorf("repository: update execution: %w", err)
	}
	return nil
}

// ExecutionRow converts one generated execution row at the adapter boundary.
func (r Repositories) ExecutionRow(row *query.Execution) execution.Execution {
	return execution.Execution{
		NamespaceID:         row.NamespaceID,
		WorkflowID:          row.WorkflowID,
		RunID:               row.RunID,
		Kind:                row.Kind,
		WorkflowType:        row.WorkflowType,
		TaskQueue:           row.TaskQueue,
		State:               row.State,
		Status:              row.Status,
		Paused:              row.Paused,
		PauseInfo:           row.PauseInfo,
		NextEventID:         row.NextEventID,
		DBVersion:           row.DbVersion,
		ExecutionTimeoutS:   row.ExecutionTimeoutS,
		RunTimeoutS:         row.RunTimeoutS,
		TaskTimeoutS:        row.TaskTimeoutS,
		StartDelayS:         row.StartDelayS,
		RetryPolicy:         row.RetryPolicy,
		Attempt:             row.Attempt,
		Parent:              row.Parent,
		FirstRunID:          row.FirstRunID,
		RolledFromRunID:     row.RolledFromRunID,
		ResetFromRunID:      row.ResetFromRunID,
		Annotations:         row.Annotations,
		IndexedAttributes:   row.IndexedAttributes,
		UserMetadata:        row.UserMetadata,
		ReleaseName:         row.ReleaseName,
		Behavior:            row.Behavior,
		PinnedBuild:         row.PinnedBuild,
		BuildOverride:       row.BuildOverride,
		ActivityID:          row.ActivityID,
		ActivityType:        row.ActivityType,
		AffinityQueue:       row.AffinityQueue,
		AffinityWorker:      row.AffinityWorker,
		SessionBinding:      row.SessionBinding,
		SpeculativeTask:     row.SpeculativeWorkflowTask,
		PriorityKey:         row.PriorityKey,
		VirtualTime:         row.VirtualTime,
		MutableState:        row.MutableState,
		HistoryLength:       row.HistoryLength,
		HistoryBytes:        row.HistoryBytes,
		Version:             row.Version,
		ExecutionExpiration: row.ExecutionExpiration,
		StartTime:           row.StartTime,
		CloseTime:           row.CloseTime,
		StartedByPrincipal:  row.StartedByPrincipal,
		LastWorkerPrincipal: row.LastWorkerPrincipal,
		ClosedByPrincipal:   row.ClosedByPrincipal,
	}
}
