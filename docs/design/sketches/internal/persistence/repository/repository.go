package repository

import (
	"chronos/design/sketches/internal/persistence"
	"chronos/design/sketches/internal/persistence/query"
	"chronos/design/sketches/internal/persistence/repository/execution"
	"chronos/design/sketches/internal/persistence/repository/history"
	"chronos/design/sketches/internal/persistence/repository/queue"
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Repositories is the Tx-bound bundle handed to transaction
// functions. Every field is bound to the SAME pgx transaction, so
// cross-domain writes commit or roll back together (section 4).
// Domain packages are added here by the task that implements them.
type Repositories struct {
	Executions execution.Repository
	History    history.Repository
	TaskQueues queue.Repository
}

// Bundle constructs the repository bundle (wired by
// internal/bootstrap; the only concrete-wiring site, section 17.1).
type Bundle struct {
	pool    *pgxpool.Pool
	queries *query.Queries
}

// New constructs a Bundle over a pool. pool must be non-nil.
func New(pool *pgxpool.Pool) *Bundle {
	return &Bundle{pool: pool, queries: query.New(pool)}
}

var _ persistence.HistoryStore = (*Bundle)(nil)

// Transact runs fn in one PostgreSQL transaction at the given
// database timestamp (section 18.6), binding the generated queries
// once with WithTx. This is the ONLY place a transaction is opened;
// domain repositories never open their own. Rollback after Commit is
// a deliberate no-op error (section 18a.6).
func (b *Bundle) Transact(ctx context.Context, now time.Time, fn func(context.Context, persistence.Tx) error) error {
	tx, err := b.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return fmt.Errorf("repository: begin tx: %w", err)
	}
	defer func() {
		_ = tx.Rollback(context.WithoutCancel(ctx)) //nolint:errcheck // no-op after Commit; covers panic unwinding
	}()
	qtx := b.queries.WithTx(tx)
	repos := Repositories{
		Executions: execution.New(qtx),
		History:    history.New(qtx),
		TaskQueues: queue.New(qtx),
	}
	if err := fn(ctx, bundleTx{repos: repos, now: now}); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("repository: commit tx: %w", err)
	}
	return nil
}

// bundleTx adapts the Repositories bundle to the shared persistence
// Tx port. Each method delegates to exactly one domain repository;
// adding a domain means adding its repository field and (where the
// shared port needs it) one delegating method — never a new tx site.
type bundleTx struct {
	repos Repositories
	now   time.Time
}

func (t bundleTx) ClaimWorkflowTask(ctx context.Context, req persistence.ClaimRequest) (persistence.ClaimedTask, error) {
	return t.repos.TaskQueues.ClaimWorkflowTask(ctx, req, t.now)
}

func (t bundleTx) AppendEvents(ctx context.Context, events []persistence.Event) error {
	return t.repos.History.AppendEvents(ctx, events)
}
