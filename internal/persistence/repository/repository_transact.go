package repository

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/hambosto/chronos/internal/persistence"
	"github.com/hambosto/chronos/internal/persistence/repository/apikey"
	"github.com/hambosto/chronos/internal/persistence/repository/catalog"
	"github.com/hambosto/chronos/internal/persistence/repository/execution"
	"github.com/hambosto/chronos/internal/persistence/repository/history"
	"github.com/hambosto/chronos/internal/persistence/repository/namespace"
	"github.com/hambosto/chronos/internal/persistence/repository/queue"
)

// RollbackTimeout bounds the post-commit rollback attempt.
const RollbackTimeout = 10 * time.Second

// Transact runs fn in one PostgreSQL transaction, binding the generated
// queries once with WithTx. This is the ONLY place a transaction is
// opened; domain repositories never open their own. The transaction
// timestamp is fetched from the database inside the transaction
// (generated SelectNowNs; now() is transaction-constant, section 18.6,
// DECISIONS section 62) — no caller ever supplies a clock value.
// Rollback after Commit is a deliberate no-op error (section 18a.6).
func (b *Bundle) Transact(ctx context.Context, apply func(context.Context, Repositories) error) error {
	if ctx == nil {
		return fmt.Errorf("repository: %w", persistence.ErrNilContext)
	}
	txn, err := b.pool.Pool().BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.ReadCommitted})
	if err != nil {
		return fmt.Errorf("repository: begin tx: %w", err)
	}
	defer func() {
		// Bounded rollback: WithoutCancel strips the deadline,
		// so re-bound it — a wedged connection must not hold the
		// handler (and shutdown drain) forever.
		rollbackCtx, cancelRollback := context.WithTimeout(context.WithoutCancel(ctx), RollbackTimeout)
		defer cancelRollback()
		_ = txn.Rollback(rollbackCtx) //nolint:errcheck // no-op after Commit; covers panic unwinding
	}()
	qtx := b.queries.WithTx(txn)
	nowNs, err := qtx.SelectNowNs(ctx)
	if err != nil {
		return fmt.Errorf("repository: select now: %w", err)
	}
	repos := Repositories{
		APIKeys:    apikey.New(qtx),
		Catalog:    catalog.New(qtx),
		Executions: execution.New(qtx),
		History:    history.New(qtx),
		Namespaces: namespace.New(qtx),
		TaskQueues: queue.New(qtx),
		now:        time.Unix(0, nowNs).UTC(),
	}
	if err := apply(ctx, repos); err != nil {
		return err
	}
	if err := txn.Commit(ctx); err != nil {
		return fmt.Errorf("repository: commit tx: %w", err)
	}
	return nil
}
