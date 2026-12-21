package repository

import (
	"chronos/design/sketches/internal/persistence/query"
	"chronos/design/sketches/internal/persistence/repository/execution"
	"chronos/design/sketches/internal/persistence/repository/history"
	"chronos/design/sketches/internal/persistence/repository/queue"
	"time"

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

	now time.Time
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
