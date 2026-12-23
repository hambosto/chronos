package repository

import (
	"chronos/design/sketches/internal/persistence"
	"chronos/design/sketches/internal/persistence/repository/execution"
	"chronos/design/sketches/internal/persistence/repository/history"
	"chronos/design/sketches/internal/persistence/repository/queue"
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

// Transact runs fn in one PostgreSQL transaction, binding the
// generated queries once with WithTx. This is the ONLY place a
// transaction is opened; domain repositories never open their own.
// The transaction timestamp is fetched from the database inside the
// transaction (generated SelectNowNs; now() is transaction-constant,
// section 18.6, DECISIONS section 62). Rollback after Commit is a
// deliberate no-op error (section 18a.6).
func (b *Bundle) Transact(ctx context.Context, fn func(context.Context, persistence.Tx) error) error {
	tx, err := b.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return fmt.Errorf("repository: begin tx: %w", err)
	}
	defer func() {
		_ = tx.Rollback(context.WithoutCancel(ctx)) //nolint:errcheck // no-op after Commit; covers panic unwinding
	}()
	qtx := b.queries.WithTx(tx)
	nowNs, err := qtx.SelectNowNs(ctx)
	if err != nil {
		return fmt.Errorf("repository: select now: %w", err)
	}
	repos := Repositories{
		Executions: execution.New(qtx),
		History:    history.New(qtx),
		TaskQueues: queue.New(qtx),
		now:        time.Unix(0, nowNs).UTC(),
	}
	if err := fn(ctx, repos); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("repository: commit tx: %w", err)
	}
	return nil
}
