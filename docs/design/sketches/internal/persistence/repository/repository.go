// Package repository sketches the per-domain repository bundle
// (section 18.7). Each domain package owns one concern
// (namespace, execution, history, queue, timer, outbox, catalog,
// settings, worker, …) split across <domain>.go plus
// <domain>_<concern>.go files (section 18.1) — never one gigantic
// file per domain. The bundle's Transact is the ONLY transaction
// site: it opens the pgx transaction once, binds the generated
// queries once with WithTx, and hands fn a Tx whose per-domain
// repositories all share that one transaction (section 4: one
// transaction per state change). Repository packages are created
// only by the task implementing that domain (no placeholders).
//
// Files (section 18.1): repository.go (Bundle, New, Repositories + Tx methods delegating 1:1 to per-domain repositories), repository_transact.go (Transact, the only transaction site).
package repository

import (
	"time"

	"chronos/design/sketches/internal/persistence/query"
	"chronos/design/sketches/internal/persistence/repository/execution"
	"chronos/design/sketches/internal/persistence/repository/history"
	"chronos/design/sketches/internal/persistence/repository/queue"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Now returns the transaction timestamp fetched from PostgreSQL by
// Transact (section 18.6, DECISIONS section 62): the one instant every
// stamp and expiry derivation in this transaction uses.
func (r Repositories) Now() time.Time { return r.now }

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
