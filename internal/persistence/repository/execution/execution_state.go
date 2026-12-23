package execution

import (
	"context"
	"errors"
	"fmt"

	"github.com/hambosto/chronos/internal/persistence/query"
	"github.com/jackc/pgx/v5"
)

// Get returns one execution row by key. Driver not-found translates to
// the caller's sentinel at the repository boundary (section 18.2).
func (r Repository) Get(ctx context.Context, namespaceID, runID [16]byte, workflowID string) (query.Execution, error) {
	row, err := r.q.GetExecution(ctx, query.GetExecutionParams{
		NamespaceID: namespaceID,
		WorkflowID:  workflowID,
		RunID:       runID,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return query.Execution{}, err
		}
		return query.Execution{}, fmt.Errorf("execution: get: %w", err)
	}
	return row, nil
}

// UpdateState applies a state write at the expected db_version
// (optimistic concurrency, section 4.2): zero rows affected means the
// version moved under the caller.
func (r Repository) UpdateState(ctx context.Context, params query.UpdateExecutionStateParams) error {
	n, err := r.q.UpdateExecutionState(ctx, params)
	if err != nil {
		return fmt.Errorf("execution: update state: %w", err)
	}
	if n == 0 {
		return errVersionConflict
	}
	return nil
}

var errVersionConflict = errors.New("execution: db_version conflict")
