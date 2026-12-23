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
