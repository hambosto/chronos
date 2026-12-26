package repository

import (
	"context"
	"errors"
	"fmt"
	"uuid"

	"github.com/hambosto/chronos/internal/execution"
	"github.com/hambosto/chronos/internal/persistence"
)

// Current delegates (section 18.2): the current-execution pointer
// methods of the execution slice's Transaction, each delegating
// 1:1 to the execution or namespace repository bound to this
// transaction.

// ClaimCurrent inserts the current pointer for our run if absent.
func (r Repositories) ClaimCurrent(ctx context.Context, in *execution.Current) error {
	if err := r.Executions.ClaimCurrent(ctx, in); err != nil {
		return fmt.Errorf("repository: claim current: %w", err)
	}
	return nil
}

// LockCurrent locks the current-execution row for one workflow ID.
func (r Repositories) LockCurrent(ctx context.Context, in execution.CurrentKey) (execution.Current, error) {
	row, err := r.Executions.LockCurrent(ctx, in)
	if err != nil {
		return execution.Current{}, fmt.Errorf("repository: lock current: %w", err)
	}
	return execution.Current{
		NamespaceID: row.NamespaceID,
		WorkflowID:  row.WorkflowID,
		RunID:       row.RunID,
		State:       row.State,
		Status:      row.Status,
	}, nil
}

// CurrentRun resolves the current pointer without locking.
func (r Repositories) CurrentRun(ctx context.Context, in execution.CurrentKey) (execution.Current, error) {
	row, err := r.Executions.Current(ctx, in)
	if err != nil {
		return execution.Current{}, fmt.Errorf("repository: current run: %w", err)
	}
	return execution.Current{
		NamespaceID: row.NamespaceID,
		WorkflowID:  row.WorkflowID,
		RunID:       row.RunID,
		State:       row.State,
		Status:      row.Status,
	}, nil
}

// UpsertCurrent points current_executions at the given run.
func (r Repositories) UpsertCurrent(ctx context.Context, in *execution.Current) error {
	if err := r.Executions.UpsertCurrent(ctx, in); err != nil {
		return fmt.Errorf("repository: upsert current: %w", err)
	}
	return nil
}

// NamespaceID resolves a namespace name to its UUID. Deleted
// and soft-deleted namespaces do not resolve (§7.13/§7.30: a
// confirmed-deleted namespace immediately stops accepting
// new workflows); deprecated namespaces still resolve.
func (r Repositories) NamespaceID(ctx context.Context, name string) (uuid.UUID, error) {
	row, err := r.Namespaces.GetByName(ctx, name)
	if err != nil {
		if errors.Is(err, persistence.ErrNoRows) {
			return uuid.UUID{}, persistence.ErrNoRows
		}
		return uuid.UUID{}, fmt.Errorf("repository: namespace id: %w", err)
	}
	if row.State == "deleted" || row.State == "soft_deleted" {
		return uuid.UUID{}, persistence.ErrNoRows
	}
	return row.ID, nil
}

// NamespaceIDByName resolves any namespace state (including
// deleted) for existence checks in delivery paths.
func (r Repositories) NamespaceIDByName(ctx context.Context, name string) (uuid.UUID, error) {
	row, err := r.Namespaces.GetByName(ctx, name)
	if err != nil {
		if errors.Is(err, persistence.ErrNoRows) {
			return uuid.UUID{}, persistence.ErrNoRows
		}
		return uuid.UUID{}, fmt.Errorf("repository: namespace id by name: %w", err)
	}
	return row.ID, nil
}
