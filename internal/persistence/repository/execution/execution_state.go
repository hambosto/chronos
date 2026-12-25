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

// LockExecution locks one execution row for update-effective state changes.
func (r Repository) LockExecution(ctx context.Context, in execution.Key) (query.Execution, error) {
	row, err := r.q.LockExecution(ctx, query.LockExecutionParams{
		NamespaceID: in.NamespaceID,
		WorkflowID:  in.WorkflowID,
		RunID:       in.RunID,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return query.Execution{}, persistence.ErrNoRows
		}
		return query.Execution{}, fmt.Errorf("execution: lock: %w", err)
	}
	return row, nil
}

// UpdateState applies a state write at the expected db_version
// (optimistic concurrency, section 4.2): zero rows affected means the
// version moved under the caller.
func (r Repository) UpdateState(ctx context.Context, req *execution.Write) error {
	affected, err := r.q.UpdateExecutionState(ctx, query.UpdateExecutionStateParams{
		State:               req.Row.State,
		Status:              req.Row.Status,
		Paused:              req.Row.Paused,
		PauseInfo:           req.Row.PauseInfo,
		NextEventID:         req.Row.NextEventID,
		DbVersion:           req.Row.DBVersion,
		Attempt:             req.Row.Attempt,
		Annotations:         req.Row.Annotations,
		IndexedAttributes:   req.Row.IndexedAttributes,
		MutableState:        req.Row.MutableState,
		HistoryLength:       req.Row.HistoryLength,
		HistoryBytes:        req.Row.HistoryBytes,
		CloseTime:           req.Row.CloseTime,
		StartedByPrincipal:  req.Row.StartedByPrincipal,
		LastWorkerPrincipal: req.Row.LastWorkerPrincipal,
		ClosedByPrincipal:   req.Row.ClosedByPrincipal,
		NamespaceID:         req.Row.NamespaceID,
		WorkflowID:          req.Row.WorkflowID,
		RunID:               req.Row.RunID,
		ExpectedDbVersion:   req.ExpectedDBVersion,
	})
	if err != nil {
		return fmt.Errorf("execution: update state: %w", err)
	}
	if affected == 0 {
		return persistence.ErrVersionConflict
	}
	return nil
}
