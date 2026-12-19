// Package engine sketches the pure workflow state machine core (section 4/18.2).
//
// The core is deterministic functions on values: no I/O, no database
// drivers, no wall-clock, no goroutines. Persistence sits behind the
// consumer-declared ExecutionStore port below.
package engine

import (
	"chronos/design/sketches/internal/clock"
	"context"
)

// ExecutionKey identifies one execution row.
type ExecutionKey struct {
	NamespaceID string
	WorkflowID  string
	RunID       string
}

// Tx is the transaction-scoped write surface handed to Apply's function.
type Tx struct {
	// implemented by internal/store/postgres; opaque here by design
	_ [0]func()
}

// ExecutionStore is engine's narrow view of persistence, declared by
// the consumer (engine), never by the store package (G-010).
type ExecutionStore interface {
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
// events out. It performs no I/O and reads time only from the Clock.
type TransitionFunc func(clk clock.Clock, s State, cmds []Command) (State, []Event, error)
