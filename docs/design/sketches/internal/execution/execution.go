package execution

import (
	"context"
	"time"
	"uuid"
)

// ExecutionKey identifies one execution row.
type ExecutionKey struct {
	NamespaceID uuid.UUID
	WorkflowID  string
	RunID       uuid.UUID
}

// Tx is the transaction-scoped write surface handed to Apply's function.
type Tx struct {
	// implemented by internal/persistence/postgres; opaque here by design
	_ [0]func()
}

// ExecutionPersistence is the execution slice's narrow view of
// persistence, declared by the consumer (this package), never by the
// persistence package (G-010). The product adapter in
// internal/persistence/postgres translates *Tx onto the pgx transaction
// it opened (WithTx binding, section 18a.6).
type ExecutionPersistence interface {
	Apply(ctx context.Context, key ExecutionKey, expectedVersion int64, fn func(*Tx) error) error
}

// State is mutable execution state rebuilt from history.
type State struct {
	Version     int64
	NextEventID int64
}

// Event is one history event value.
type Event struct {
	ID   int64
	Type string
}

// Command is one workflow-task command value.
type Command struct {
	Kind string
}

// TransitionFunc is a pure state transition: commands in, state and
// events out. It performs no I/O and reads no wall-clock: the only
// time it may use is the server timestamp carried on the input batch
// (database now() at transaction start, section 18.6). There is no
// system-clock abstraction in Chronos; IDs are UUIDv7 values carried
// on inputs, never generated from a clock here.
type TransitionFunc func(now time.Time, s State, cmds []Command) (State, []Event, error)
