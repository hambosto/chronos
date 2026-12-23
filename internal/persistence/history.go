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

// HistoryStore is the shared default-store port the PostgreSQL adapter
// implements. Slices declare only the narrow methods they call, composed
// from this contract (section 18.2).
type HistoryStore interface {
	// Transact runs fn inside one PostgreSQL transaction at the given
	// database timestamp (section 18.6: adapters never read the
	// application wall-clock; now is the DB now() input). The adapter
	// binds its generated queries to Tx and commits only if fn
	// returns nil.
	Transact(ctx context.Context, now time.Time, fn func(context.Context, Tx) error) error
}

// Tx is the transaction surface handed to a transaction function; the
// PostgreSQL adapter translates pgx errors to persistence.ErrNoRows, so
// callers never see driver types.
type Tx interface {
	// ClaimWorkflowTask claims one due workflow task for queue.
	ClaimWorkflowTask(ctx context.Context, req ClaimRequest) (ClaimedTask, error)
	// AppendEvents appends history events inside this transaction.
	AppendEvents(ctx context.Context, events []Event) error
}
