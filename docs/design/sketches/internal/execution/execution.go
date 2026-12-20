// Package execution sketches the pure workflow state machine core (section 4/18.2).
//
// The core is deterministic functions on values: no I/O, no database
// drivers, no wall-clock reads, no goroutines, no system-clock
// abstraction (time enters only as the database timestamp on inputs;
// see TransitionFunc). Persistence sits behind the consumer-declared
// ExecutionPersistence port below.
package execution

import (
	"context"
	"time"
)

// ExecutionKey identifies one execution row.
type ExecutionKey struct {
	NamespaceID string
	WorkflowID  string
	RunID       string
}

// Tx is the transaction-scoped write surface handed to Apply's function.
type Tx struct {
	// implemented by internal/persistence/postgres; opaque here by design
	_ [0]func()
}

// ExecutionPersistence is engine's narrow view of persistence, declared by
// the consumer (engine), never by the persistence package (G-010).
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
