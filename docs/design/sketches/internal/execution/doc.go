// Package execution sketches the pure workflow state machine core (section 4/18.2).
//
// The core is deterministic functions on values: no I/O, no database
// drivers, no wall-clock reads, no goroutines, no system-clock
// abstraction (time enters only as the database timestamp on inputs;
// see TransitionFunc). Persistence sits behind the consumer-declared
// ExecutionPersistence port below.
//
// Files (section 18.1): execution.go (ExecutionKey, Tx, ExecutionPersistence port), execution_state.go (State, Event, Command), execution_transition.go (TransitionFunc) — core values and the pure transition never share a file with the persistence port.
package execution
