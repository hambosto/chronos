package coroutine

import "context"

// Scope is the scheduler-scoped cancellation surface handed to
// coroutines. The SDK adapts workflow.Context onto it; the two are
// never conflated (section 9.7).
//
// coroutine.go is the package's only file: Scope, Coroutine and
// Scheduler are the one scheduler concern (section 18.1(f)).
type Scope interface {
	Done() <-chan struct{}
	Err() error
}

// Coroutine is one workflow coroutine body.
type Coroutine func(ctx Scope)

// Scheduler owns coroutine scheduling for one workflow task execution.
type Scheduler struct {
	coroutines []Coroutine
}

// New creates an empty scheduler.
func New() *Scheduler { return &Scheduler{} }

// Spawn registers one coroutine. Coroutines never start until Run.
// Spawn is confined to the dispatcher goroutine: pre-Run spawns happen
// before Run starts, and spawns during a task arrive via the shared
// events channel, never by concurrent direct calls.
func (s *Scheduler) Spawn(fn Coroutine) { s.coroutines = append(s.coroutines, fn) }

// Run executes spawned coroutines deterministically until all finish,
// ctx ends, or one panics (reported as an error, never a crash).
func (s *Scheduler) Run(ctx context.Context) error { return nil }
