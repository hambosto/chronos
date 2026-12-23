package execution

import (
	"context"
	"time"
	"uuid"
)

// Key identifies one execution row.
type Key struct {
	NamespaceID uuid.UUID
	WorkflowID  string
	RunID       uuid.UUID
}

// Tx is the transaction-scoped surface handed to transition
// functions. The persistence adapter for this slice supplies a Tx
// bound to the open transaction (WithTx binding, section 18a.6);
// execution declares only the surface its transitions call and
// never imports pgx or any driver type. The full surface (claim/
// lock/insert/update/catalog/queue/timer/notify/history) is the
// delegation surface from section 18a.6; the load-bearing methods
// are shown here.
type Tx interface {
	// Now returns the transaction timestamp fetched from PostgreSQL.
	Now() time.Time
	// ClaimCurrent inserts the current pointer if absent, serializing
	// concurrent starts per workflow ID before the lock.
	ClaimCurrent(ctx context.Context, in Current) error
	// LockCurrent locks the current-execution row for update.
	LockCurrent(ctx context.Context, in CurrentKey) (Current, error)
	// LockExecution locks one execution row for update.
	LockExecution(ctx context.Context, in Key) (Execution, error)
	// NotifyTasks issues the in-transaction chronos_tasks wakeup.
	NotifyTasks(ctx context.Context, payload string) error
}

// Persistence is the execution slice's narrow view of persistence,
// declared by the consumer (this package), never by the persistence
// package (section 18.2). The product adapter in internal/bootstrap
// wires it over the repository bundle (section 17.1).
type Persistence interface {
	Transact(ctx context.Context, fn func(context.Context, Tx) error) error
}
