// Package scheduler sketches the deterministic coroutine scheduler
// contract (section 18a.5). It declares the public contract only.
//
// Invariants the product implementation must keep:
//   - exactly one dispatcher goroutine owns the ready queue;
//   - each coroutine goroutine parks on a private resume channel and
//     only the dispatcher ever sends on it (the happens-before edge);
//   - coroutines yield before parking by sending on the shared events
//     channel, in fixed (spawn, deadline, sequence) order;
//   - panics are recovered in the coroutine wrapper and reported to
//     the dispatcher, never escaping the goroutine;
//   - teardown aborts and joins every parked coroutine, so -race and
//     goleak prove zero survivors.
package scheduler

import "context"

// Ctx is the scheduler-scoped cancellation surface handed to coroutines.
type Ctx interface {
	Done() <-chan struct{}
	Err() error
}

// Coroutine is one workflow coroutine body.
type Coroutine func(ctx Ctx)

// Scheduler owns coroutine scheduling for one workflow task execution.
type Scheduler struct {
	coroutines []Coroutine
}

// New creates an empty scheduler.
func New() *Scheduler { return &Scheduler{} }

// Spawn registers one coroutine. Coroutines never start until Run.
func (s *Scheduler) Spawn(fn Coroutine) { s.coroutines = append(s.coroutines, fn) }

// Run executes spawned coroutines deterministically until all finish,
// ctx ends, or one panics (reported as an error, never a crash).
func (s *Scheduler) Run(ctx context.Context) error { return nil }
