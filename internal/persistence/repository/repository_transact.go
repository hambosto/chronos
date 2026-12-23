package repository

import (
	"context"
	"fmt"
	"time"

	"github.com/hambosto/chronos/internal/persistence"
	"github.com/hambosto/chronos/internal/persistence/repository/apikey"
	"github.com/hambosto/chronos/internal/persistence/repository/catalog"
	"github.com/hambosto/chronos/internal/persistence/repository/execution"
	"github.com/hambosto/chronos/internal/persistence/repository/history"
	"github.com/hambosto/chronos/internal/persistence/repository/namespace"
	"github.com/hambosto/chronos/internal/persistence/repository/queue"
	"github.com/jackc/pgx/v5"
)

// Transact runs fn in one PostgreSQL transaction at the given database
// timestamp (section 18.6), binding the generated queries once with
// WithTx. This is the ONLY place a transaction is opened; domain
// repositories never open their own. Rollback after Commit is a
// deliberate no-op error (section 18a.6).
func (b *Bundle) Transact(ctx context.Context, now time.Time, fn func(context.Context, persistence.Tx) error) error {
	if ctx == nil {
		return fmt.Errorf("repository: %w", persistence.ErrNilContext)
	}
	tx, err := b.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.ReadCommitted})
	if err != nil {
		return fmt.Errorf("repository: begin tx: %w", err)
	}
	defer func() {
		_ = tx.Rollback(context.WithoutCancel(ctx)) //nolint:errcheck // no-op after Commit; covers panic unwinding
	}()
	qtx := b.queries.WithTx(tx)
	repos := Repositories{
		ApiKeys:    apikey.New(qtx),
		Catalog:    catalog.New(qtx),
		Executions: execution.New(qtx),
		History:    history.New(qtx),
		Namespaces: namespace.New(qtx),
		TaskQueues: queue.New(qtx),
		now:        now,
	}
	if err := fn(ctx, repos); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("repository: commit tx: %w", err)
	}
	return nil
}
