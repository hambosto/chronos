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
// persistence_errors.go owns only the not-found sentinel: the one place driver
// not-found becomes a port error (section 18.2 boundary translation).
var ErrNoRows = errors.New("persistence: no rows")

// HistoryStore is the shared default-store port every history
// backend implements (PostgreSQL generated queries).
// Slices declare only the narrow methods they
// call, composed from this contract (section 18.2).
type HistoryStore interface {
	// Transact runs fn inside one backend transaction at the given
	// database timestamp (section 18.6: adapters never read the
	// application wall-clock; now is the DB now() input). The adapter
	// binds its generated queries to Tx (pgx WithTx) and commits
	// only if fn returns nil.
	Transact(ctx context.Context, now time.Time, fn func(context.Context, Tx) error) error
}

// Tx is the backend-neutral transaction surface handed to a
// transaction function. Implementations translate driver errors to
// persistence.ErrNoRows; callers never see driver types.
type Tx interface {
	// ClaimWorkflowTask claims one due workflow task for queue.
	ClaimWorkflowTask(ctx context.Context, req ClaimRequest) (ClaimedTask, error)
	// AppendEvents appends history events inside this transaction.
	AppendEvents(ctx context.Context, events []Event) error
}
