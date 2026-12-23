// Package persistence sketches the shared persistence ports
// (section 18.7). Chronos standardizes on ONE backend — PostgreSQL —
// for both stores (DECISIONS section 21): the design chose depth over
// breadth, so every mechanism (LISTEN/NOTIFY wakeups, FOR UPDATE
// SKIP LOCKED claims, advisory locks, jsonb mutable state) is tuned
// to PostgreSQL instead of being lowest-common-denominator across
// five stores.
//
// Product layout (normative):
//
//	internal/persistence/        shared ports (history.go), claim
//	                             values (history_claim.go), event values
//	                             (history_event.go), config (config.go);
//	                             ErrNoRows sentinel sits at the top of
//	                             history.go — contracts only
//	  sql/                        authored SQL (where SQL is written)
//	    executions.sql
//	    queue_tasks.sql
//	    timer_tasks.sql
//	    catalog.sql
//	  query/                      sqlc-generated Go (package query) — never hand-edited
//	  migrations/                 golang-migrate SQL (DDL + schema versions)
//	  repository/                 per-domain repositories + the single
//	    Bundle.Transact site (repository_transact.go); bundle core +
//	    Tx methods on Repositories in repository.go; domain
//	    packages split by concern (task_queue.go, task_queue_claim.go, ...)
//	  pool/                       adapter: pool wiring + LISTEN wakeups only
//
// There is no persistence store wrapper, no transaction helper, and
// no retry logic: queries are constructed once over the pool, and
// transactions are bound at the call site with the generated WithTx.
package persistence

import (
	"context"
	"errors"
	"time"
)

// ErrNoRows is the not-found sentinel every repository returns.
// Adapters translate the driver not-found error (pgx.ErrNoRows) to
// this value with errors.Is-compatible wrapping, so callers never
// match driver errors directly.
//
// This file owns the not-found sentinel at its top: the one place driver
// not-found becomes a port error (section 18.2 boundary translation).
var ErrNoRows = errors.New("persistence: no rows")

// ErrVersionConflict reports a db_version compare-and-swap that found a
// newer version than the caller expected.
var ErrVersionConflict = errors.New("persistence: db_version conflict")

// HistoryStore is the shared default-store port the PostgreSQL adapter
// implements (generated queries). Slices declare only the narrow
// methods they call, composed from this contract (section 18.2).
type HistoryStore interface {
	// Transact runs fn inside one PostgreSQL transaction. The adapter
	// fetches the transaction timestamp from the database (section 18.6,
	// DECISIONS section 62) — callers never supply a clock value — binds
	// its generated queries to Tx (pgx WithTx), and commits only if fn
	// returns nil.
	Transact(ctx context.Context, fn func(context.Context, Tx) error) error
}

// Tx is the transaction surface handed to a transaction function; the
// PostgreSQL adapter translates pgx errors to persistence.ErrNoRows,
// so callers never see driver types.
type Tx interface {
	// Now returns the transaction timestamp fetched from PostgreSQL.
	Now() time.Time
	// ClaimWorkflowTask claims one due workflow task for queue.
	ClaimWorkflowTask(ctx context.Context, req ClaimRequest) (ClaimedTask, error)
	// AppendEvents appends history events inside this transaction.
	AppendEvents(ctx context.Context, events []Event) error
}
