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
		NamespaceID: in.NamespaceID, WorkflowID: in.WorkflowID, RunID: in.RunID,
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
func (r Repository) UpdateState(ctx context.Context, in execution.Write) error {
	n, err := r.q.UpdateExecutionState(ctx, query.UpdateExecutionStateParams{
		State:               in.Row.State,
		Status:              in.Row.Status,
		Paused:              in.Row.Paused,
		PauseInfo:           in.Row.PauseInfo,
		NextEventID:         in.Row.NextEventID,
		DbVersion:           in.Row.DbVersion,
		Attempt:             in.Row.Attempt,
		Annotations:         in.Row.Annotations,
		IndexedAttributes:   in.Row.IndexedAttributes,
		MutableState:        in.Row.MutableState,
		HistoryLength:       in.Row.HistoryLength,
		HistoryBytes:        in.Row.HistoryBytes,
		CloseTime:           in.Row.CloseTime,
		StartedByPrincipal:  in.Row.StartedByPrincipal,
		LastWorkerPrincipal: in.Row.LastWorkerPrincipal,
		ClosedByPrincipal:   in.Row.ClosedByPrincipal,
		NamespaceID:         in.Row.NamespaceID,
		WorkflowID:          in.Row.WorkflowID,
		RunID:               in.Row.RunID,
		ExpectedDbVersion:   in.ExpectedDbVersion,
	})
	if err != nil {
		return fmt.Errorf("execution: update state: %w", err)
	}
	if n == 0 {
		return persistence.ErrVersionConflict
	}
	return nil
}
