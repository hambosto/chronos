// Package execution sketches the pure workflow state machine core (section 4/18.2).
//
// The core is deterministic functions on values: no I/O, no database
// drivers, no wall-clock reads, no goroutines, no system-clock
// abstraction (time enters only as the database timestamp on inputs;
// see TransitionFunc). Persistence sits behind the consumer-declared
// ExecutionPersistence port below.
package execution
