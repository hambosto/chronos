package execution

import (
	"context"
	"errors"
	"fmt"

	"github.com/hambosto/chronos/internal/persistence/query"
	"github.com/jackc/pgx/v5"
)

// GetCurrent returns the current execution row for a workflow ID.
func (r Repository) GetCurrent(ctx context.Context, namespaceID [16]byte, workflowID string) (query.CurrentExecution, error) {
	row, err := r.q.GetCurrentExecution(ctx, query.GetCurrentExecutionParams{
		NamespaceID: namespaceID, WorkflowID: workflowID,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return query.CurrentExecution{}, err
		}
		return query.CurrentExecution{}, fmt.Errorf("execution: get current: %w", err)
	}
	return row, nil
}

// GetByRequestID returns the execution started by a transport
// request_id (dedupe, section 7.1).
func (r Repository) GetByRequestID(ctx context.Context, namespaceID [16]byte, workflowID, requestID string) (query.Execution, bool) {
	row, err := r.q.GetExecutionByRequestID(ctx, query.GetExecutionByRequestIDParams{
		NamespaceID: namespaceID, WorkflowID: workflowID, RequestID: []byte(requestID),
	})
	if err != nil {
		return query.Execution{}, false
	}
	return row, true
}

// Insert inserts one execution row inside the caller's transaction.
func (r Repository) Insert(ctx context.Context, params query.InsertExecutionParams) error {
	if err := r.q.InsertExecution(ctx, params); err != nil {
		return fmt.Errorf("execution: insert: %w", err)
	}
	return nil
}

// UpsertCurrent points current_executions at runID (insert or replace
// via the generated ON CONFLICT upsert).
func (r Repository) UpsertCurrent(ctx context.Context, params query.InsertCurrentExecutionParams) error {
	if err := r.q.InsertCurrentExecution(ctx, params); err != nil {
		return fmt.Errorf("execution: upsert current: %w", err)
	}
	return nil
}
