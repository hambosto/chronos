package execution

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/hambosto/chronos/internal/execution"
	"github.com/hambosto/chronos/internal/persistence"
	"github.com/hambosto/chronos/internal/persistence/query"
)

// LockCurrent locks the current execution row, if one exists.
func (r Repository) LockCurrent(ctx context.Context, in execution.CurrentKey) (query.CurrentExecution, error) {
	row, err := r.q.LockCurrentExecution(ctx, query.LockCurrentExecutionParams{
		NamespaceID: in.NamespaceID,
		WorkflowID:  in.WorkflowID,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return query.CurrentExecution{}, persistence.ErrNoRows
		}
		return query.CurrentExecution{}, fmt.Errorf("execution: lock current: %w", err)
	}
	return row, nil
}

// Current resolves the current pointer without locking.
func (r Repository) Current(ctx context.Context, in execution.CurrentKey) (query.CurrentExecution, error) {
	row, err := r.q.GetCurrentExecution(ctx, query.GetCurrentExecutionParams{
		NamespaceID: in.NamespaceID,
		WorkflowID:  in.WorkflowID,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return query.CurrentExecution{}, persistence.ErrNoRows
		}
		return query.CurrentExecution{}, fmt.Errorf("execution: current: %w", err)
	}
	return row, nil
}

// ClaimCurrent inserts the current pointer for our run if absent
// (ON CONFLICT DO NOTHING): the insert waits on a concurrent winner's
// transaction, so the following LockCurrent serializes starts per
// workflow ID even when no current row exists yet.
func (r Repository) ClaimCurrent(ctx context.Context, current *execution.Current) error {
	if err := r.q.ClaimCurrentExecution(ctx, query.ClaimCurrentExecutionParams{
		NamespaceID: current.NamespaceID,
		WorkflowID:  current.WorkflowID,
		RunID:       current.RunID,
		State:       current.State,
		Status:      current.Status,
	}); err != nil {
		return fmt.Errorf("execution: claim current: %w", err)
	}
	return nil
}

// LockClosedExecutions locks retained closed executions for one workflow ID.
func (r Repository) LockClosedExecutions(ctx context.Context, in execution.WorkflowKey) ([]query.Execution, error) {
	rows, err := r.q.LockClosedExecutions(ctx, query.LockClosedExecutionsParams{
		NamespaceID: in.NamespaceID,
		WorkflowID:  in.WorkflowID,
	})
	if err != nil {
		return nil, fmt.Errorf("execution: lock closed: %w", err)
	}
	return rows, nil
}

// GetByRequestID returns the execution started by a transport request_id.
func (r Repository) GetByRequestID(ctx context.Context, in execution.RequestIDKey) (query.Execution, error) {
	row, err := r.q.GetExecutionByRequestID(ctx, query.GetExecutionByRequestIDParams{
		NamespaceID: in.NamespaceID,
		WorkflowID:  in.WorkflowID,
		RequestID:   []byte(in.RequestID),
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return query.Execution{}, persistence.ErrNoRows
		}
		return query.Execution{}, fmt.Errorf("execution: get by request id: %w", err)
	}
	return row, nil
}

// InsertRow inserts one execution row from the core domain value.
func (r Repository) InsertRow(ctx context.Context, row *execution.Execution) error {
	if err := r.q.InsertExecution(ctx, query.InsertExecutionParams{
		NamespaceID:             row.NamespaceID,
		WorkflowID:              row.WorkflowID,
		RunID:                   row.RunID,
		Kind:                    row.Kind,
		WorkflowType:            row.WorkflowType,
		TaskQueue:               row.TaskQueue,
		State:                   row.State,
		Status:                  row.Status,
		Paused:                  row.Paused,
		PauseInfo:               row.PauseInfo,
		NextEventID:             row.NextEventID,
		DbVersion:               row.DBVersion,
		ExecutionTimeoutS:       row.ExecutionTimeoutS,
		RunTimeoutS:             row.RunTimeoutS,
		TaskTimeoutS:            row.TaskTimeoutS,
		StartDelayS:             row.StartDelayS,
		RetryPolicy:             row.RetryPolicy,
		Attempt:                 row.Attempt,
		Parent:                  row.Parent,
		FirstRunID:              row.FirstRunID,
		RolledFromRunID:         row.RolledFromRunID,
		ResetFromRunID:          row.ResetFromRunID,
		Annotations:             row.Annotations,
		IndexedAttributes:       row.IndexedAttributes,
		UserMetadata:            row.UserMetadata,
		ReleaseName:             row.ReleaseName,
		Behavior:                row.Behavior,
		PinnedBuild:             row.PinnedBuild,
		BuildOverride:           row.BuildOverride,
		ActivityID:              row.ActivityID,
		ActivityType:            row.ActivityType,
		AffinityQueue:           row.AffinityQueue,
		AffinityWorker:          row.AffinityWorker,
		SessionBinding:          row.SessionBinding,
		SpeculativeWorkflowTask: row.SpeculativeTask,
		PriorityKey:             row.PriorityKey,
		VirtualTime:             row.VirtualTime,
		ExecutionExpiration:     row.ExecutionExpiration,
		MutableState:            row.MutableState,
		HistoryLength:           row.HistoryLength,
		HistoryBytes:            row.HistoryBytes,
		Version:                 row.Version,
		StartTime:               row.StartTime,
		CloseTime:               row.CloseTime,
	}); err != nil {
		return fmt.Errorf("execution: insert: %w", err)
	}
	return nil
}

// UpsertCurrent points current_executions at runID (insert or replace
// via the generated ON CONFLICT upsert).
func (r Repository) UpsertCurrent(ctx context.Context, current *execution.Current) error {
	if err := r.q.InsertCurrentExecution(ctx, query.InsertCurrentExecutionParams{
		NamespaceID: current.NamespaceID,
		WorkflowID:  current.WorkflowID,
		RunID:       current.RunID,
		State:       current.State,
		Status:      current.Status,
	}); err != nil {
		return fmt.Errorf("execution: upsert current: %w", err)
	}
	return nil
}

// Snapshot reads one execution row by key without locking.
func (r Repository) Snapshot(ctx context.Context, in execution.Key) (query.Execution, error) {
	row, err := r.q.GetExecution(ctx, query.GetExecutionParams{
		NamespaceID: in.NamespaceID,
		WorkflowID:  in.WorkflowID,
		RunID:       in.RunID,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return query.Execution{}, persistence.ErrNoRows
		}
		return query.Execution{}, fmt.Errorf("execution: snapshot: %w", err)
	}
	return row, nil
}
