package persistence

import (
	"context"
	"time"
)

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

// ClaimRequest is one workflow-task claim attempt.
type ClaimRequest struct {
	NamespaceID string
	Queue       string
	Limit       int32
}

// ClaimedTask is one claimed workflow task.
type ClaimedTask struct {
	ID         string
	WorkflowID string
	RunID      string
	Attempt    int
}

// Event is one history event value.
type Event struct {
	ID   int64
	Type string
	Data []byte
}
