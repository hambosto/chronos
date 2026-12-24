// Package persistence holds the shared persistence contracts (section
// 18.7): the history port and transaction surface, the two-store
// configuration values, and the embedded migrations. Chronos standardizes
// on ONE backend — PostgreSQL 17 — for both stores (DECISIONS section
// 21/53): the default history/metadata store and the catalog store share
// the one database but are configured and accessed separately.
package persistence

import (
	"context"
	"errors"
	"time"
)

// ErrNilContext reports a nil context passed to a transaction function.
// Every exported entry point rejects a nil context with an error
// (section 18.3), never a panic or silent substitution.
var ErrNilContext = errors.New("persistence: context must not be nil")

// ErrNoRows is the not-found sentinel every repository returns. Adapters
// translate the driver not-found error to this value with errors.Is-
// compatible wrapping, so callers never match driver errors directly
// (section 18.2 boundary translation). It sits at the top of this file
// (section 18.4), the one place driver not-found becomes a port error.
var ErrNoRows = errors.New("persistence: no rows")

// ErrVersionConflict reports a db_version compare-and-swap that found a
// newer version than the caller expected.
var ErrVersionConflict = errors.New("persistence: db_version conflict")

// HistoryStore is the shared default-store port the PostgreSQL adapter
// implements. Slices declare only the narrow methods they call, composed
// from this contract (section 18.2).
type HistoryStore interface {
	// Transact runs fn inside one PostgreSQL transaction. The adapter
	// fetches the transaction timestamp from the database (section 18.6,
	// DECISIONS section 62) — callers never supply a clock value — binds
	// its generated queries to Tx, and commits only if fn returns nil.
	Transact(ctx context.Context, fn func(context.Context, Tx) error) error
}

// Tx is the shared transaction surface handed to transaction functions
// (section 18.2 recorded exception: the two-store contracts live once
// here). Slices that need more declare their own narrow surface and
// receive it from their own one-method Transact port; this surface
// stays limited to claim/append for the dispatcher and history slices.
// The PostgreSQL adapter translates pgx errors to persistence.ErrNoRows,
// so callers never see driver types.
type Tx interface {
	// Now returns the transaction timestamp fetched from PostgreSQL by
	// Transact (section 18.6, DECISIONS section 62).
	Now() time.Time
	// ClaimWorkflowTask claims one due workflow task for queue.
	ClaimWorkflowTask(ctx context.Context, req ClaimRequest) (ClaimedTask, error)
	// ClaimActivityTask claims one due activity task for queue.
	ClaimActivityTask(ctx context.Context, req ClaimRequest) (ClaimedTask, error)
	// AppendEvents appends history events inside this transaction.
	AppendEvents(ctx context.Context, events []Event) error
}
