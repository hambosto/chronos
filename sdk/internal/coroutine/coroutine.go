// Package coroutine is the deterministic workflow scheduler
// (section 9.2/9.5, section 18a.5): exactly one dispatcher
// goroutine owns the ready queue; each workflow coroutine parks
// on its private resume channel whenever it yields; the
// dispatcher's send is the happens-before edge that makes the
// single-runnable invariant race-free. Panics are recovered in
// the coroutine wrapper and reported as task failures — never a
// crash. Teardown aborts and joins every coroutine.
package coroutine

import (
	"context"
	"errors"
	"slices"
	"sync"
)

// ErrSchedulerStopped reports a park attempted after teardown
// began (the task is being abandoned; the coroutine must exit).
var ErrSchedulerStopped = errors.New("coroutine: scheduler stopped")

// PanicError carries a recovered coroutine panic to the caller,
// which converts it to a workflow-task failure (section 7.2.6).
type PanicError struct {
	// Value is the recovered panic value.
	Value any
}

// Error returns the panic summary.
func (e *PanicError) Error() string { return "coroutine panic" }

// Scope is the scheduler-scoped surface handed to coroutines.
// The workflow package adapts its Context onto it; the two are
// never conflated (section 9.7).
type Scope interface {
	// Done closes on task cancellation/teardown.
	Done() <-chan struct{}
	// Err returns nil until Done closes.
	Err() error
	// Park yields to the dispatcher until woken (future ready,
	// channel value, timer fire) or the task is torn down.
	// Parking is the only legal blocking point (section 18a.5).
	Park() error
	// Yield cooperatively requeues behind other ready work.
	Yield()
	// Spawn registers a new coroutine (runs after the current
	// one parks/finishes, in spawn order).
	Spawn(fn Coroutine)
	// ID is the coroutine's stable spawn index.
	ID() int
}

// Coroutine is one workflow coroutine body.
type Coroutine func(ctx Scope)

// EventKind classifies a dispatcher message.
type EventKind int

const (
	// EventYield is a cooperative yield (ready again now).
	EventYield EventKind = iota
	// EventParked is a blocking park until woken.
	EventParked
	// EventSpawn asks the dispatcher to start a coroutine.
	EventSpawn
	// EventFinished reports a coroutine body returned.
	EventFinished
	// EventPanicked reports a recovered coroutine panic.
	EventPanicked
)

// Event is one dispatcher message from a coroutine (section
// 18a.5: a yield sends on the shared events channel, then
// receives from its private resume channel).
type Event struct {
	// Kind classifies the message.
	Kind EventKind
	// ID is the sending coroutine's index.
	ID int
	// Spawn carries the new body for EventSpawn.
	Spawn Coroutine
	// PanicValue carries the recovered panic.
	PanicValue any
}

// Parked is one coroutine slot (dispatcher-owned while parked).
type Parked struct {
	id     int
	resume chan struct{}
	scope  *Runner
}

// Runner is the Scope implementation bound to one coroutine.
type Runner struct {
	sched  *Scheduler
	id     int
	resume chan struct{}
	done   chan struct{}
}

// Done returns the teardown channel.
func (c *Runner) Done() <-chan struct{} { return c.done }

// Err returns ErrSchedulerStopped after teardown begins.
func (c *Runner) Err() error {
	select {
	case <-c.done:
		return ErrSchedulerStopped
	default:
		return nil
	}
}

// ID returns the coroutine index.
func (c *Runner) ID() int { return c.id }

// Park sends EventParked then blocks on the private resume
// channel or teardown — never on a real channel/mutex.
func (c *Runner) Park() error {
	select {
	case c.sched.events <- Event{Kind: EventParked, ID: c.id}:
	case <-c.done:
		return ErrSchedulerStopped
	}
	select {
	case <-c.resume:
		return nil
	case <-c.done:
		return ErrSchedulerStopped
	}
}

// Yield sends EventYield then blocks until resumed or torn down.
func (c *Runner) Yield() {
	select {
	case c.sched.events <- Event{Kind: EventYield, ID: c.id}:
	case <-c.done:
		return
	}
	select {
	case <-c.resume:
	case <-c.done:
	}
}

// Spawn queues a new coroutine on the dispatcher. The spawner
// parks after sending (like Yield), preserving the one-event-
// per-resume invariant the dispatcher relies on.
func (c *Runner) Spawn(fn Coroutine) {
	select {
	case c.sched.events <- Event{Kind: EventSpawn, ID: c.id, Spawn: fn}:
	case <-c.done:
		return
	}
	select {
	case <-c.resume:
	case <-c.done:
	}
}

// Scheduler owns coroutine scheduling for one workflow task
// execution (section 18a.5). Pre-Run spawns are setup-confined;
// in-task spawns arrive via the events channel, never by
// concurrent direct calls.
type Scheduler struct {
	coroutines []Coroutine
	events     chan Event
	done       chan struct{}
	doneOnce   sync.Once
	// Wake coalescing: Wake records IDs in a set (never blocks,
	// never drops) and signals wakeNotify; the dispatcher drains
	// the set when blocked. A bounded channel would lose wakes
	// under fan-in bursts (>64 resolutions in one slice).
	wakeMu     sync.Mutex
	wakeSet    map[int]struct{}
	wakeNotify chan struct{}
	parkedList []Parked
	nextID     int
	wg         sync.WaitGroup
	boundary   bool
}

// New creates an empty scheduler.
func New() *Scheduler {
	return &Scheduler{
		events:     make(chan Event),
		done:       make(chan struct{}),
		wakeSet:    map[int]struct{}{},
		wakeNotify: make(chan struct{}, 1),
	}
}

// Spawn registers one coroutine. Coroutines never start until Run.
func (s *Scheduler) Spawn(fn Coroutine) {
	s.coroutines = append(s.coroutines, fn)
}

// Wake makes a parked coroutine runnable again (SDK primitives
// call it when a future resolves, a channel delivers, or a timer
// fires). It never blocks and never drops: the ID joins the
// coalescing set (duplicates collapse) and the dispatcher drains
// the set when blocked. Waking an unknown/finished ID is a no-op
// at drain time.
func (s *Scheduler) Wake(id int) {
	s.wakeMu.Lock()
	s.wakeSet[id] = struct{}{}
	s.wakeMu.Unlock()
	select {
	case s.wakeNotify <- struct{}{}:
	default:
	}
}

// Run executes spawned coroutines deterministically until all
// finish, ctx ends, or one panics. A panic is recovered in the
// coroutine wrapper, reported once, and returned as *PanicError
// (the caller converts it to a workflow-task failure,
// section 7.2.6); it never escapes the goroutine. Teardown
// aborts and joins every coroutine before returning.
func (s *Scheduler) Run(ctx context.Context) error {
	return s.Dispatch(ctx, false)
}

// RunToBoundary executes like Run but stops at the task
// boundary: when no coroutine is runnable and the rest are
// parked on results only a later task can deliver (pending
// activity futures), it tears down and returns nil instead of
// blocking for wakes that cannot come within this task
// (section 7.2 task lifecycle). BoundaryReached then reports
// true, and parked coroutines observe teardown — their unwind
// is abandonment, never a return.
func (s *Scheduler) RunToBoundary(ctx context.Context) error {
	return s.Dispatch(ctx, true)
}

// BoundaryReached reports whether the run stopped at a task
// boundary (see RunToBoundary). It is set before teardown
// begins, so coroutines unwinding through Park observe it.
func (s *Scheduler) BoundaryReached() bool { return s.boundary }

// Dispatch runs spawned coroutines deterministically; the
// boundary flag selects RunToBoundary stopping (see
// RunToBoundary). Run and RunToBoundary are its two callers.
func (s *Scheduler) Dispatch(ctx context.Context, boundary bool) error {
	if ctx == nil {
		return ErrSchedulerStopped
	}
	ready := make([]Parked, 0, len(s.coroutines))
	for _, fn := range s.coroutines {
		ready = append(ready, s.Start(fn))
	}
	s.coroutines = nil
	var panicErr error
	finished := 0
	total := len(ready)
	running := true
	for running {
		if len(ready) == 0 {
			if panicErr != nil || finished >= total {
				break
			}
			if boundary {
				s.boundary = true
				break
			}
			// Blocked: wait for a wake or cancellation. Drain
			// the whole coalesced set (IDs in wake order are
			// nondeterministic from map iteration, so sort for
			// reproducibility: lower IDs parked earlier).
			select {
			case <-s.wakeNotify:
				s.wakeMu.Lock()
				ids := make([]int, 0, len(s.wakeSet))
				for id := range s.wakeSet {
					ids = append(ids, id)
				}
				clear(s.wakeSet)
				s.wakeMu.Unlock()
				slices.Sort(ids)
				for _, id := range ids {
					ready = append(ready, s.TakeParked(id)...)
				}
			case <-ctx.Done():
				s.Teardown(ready)
				s.wg.Wait()
				return ctx.Err()
			}
			continue
		}
		current := ready[0]
		ready = ready[1:]
		// Resume the head; its events send is the
		// happens-before edge (section 18a.5).
		select {
		case current.resume <- struct{}{}:
		case <-ctx.Done():
			s.Teardown(append([]Parked{current}, ready...))
			s.wg.Wait()
			return ctx.Err()
		}
		select {
		case event := <-s.events:
			switch event.Kind {
			case EventYield:
				ready = append(ready, current)
			case EventParked:
				s.parkedList = append(s.parkedList, current)
			case EventSpawn:
				total++
				ready = append(ready, s.Start(event.Spawn))
				ready = append(ready, current)
			case EventFinished:
				finished++
			case EventPanicked:
				if panicErr == nil {
					panicErr = &PanicError{Value: event.PanicValue}
				}
				finished++
			}
		case <-ctx.Done():
			s.Teardown(append([]Parked{current}, ready...))
			s.wg.Wait()
			return ctx.Err()
		}
		if panicErr != nil {
			running = false
		}
	}
	s.Teardown(ready)
	s.wg.Wait()
	return panicErr
}

// Start launches one coroutine goroutine parked on its resume
// channel until the dispatcher resumes it.
func (s *Scheduler) Start(fn Coroutine) Parked {
	id := s.nextID
	s.nextID++
	sc := &Runner{
		sched:  s,
		id:     id,
		resume: make(chan struct{}),
		done:   s.done,
	}
	s.wg.Go(func() {
		defer func() {
			if recovered := recover(); recovered != nil {
				select {
				case s.events <- Event{Kind: EventPanicked, ID: id, PanicValue: recovered}:
				case <-s.done:
				}
				return
			}
			select {
			case s.events <- Event{Kind: EventFinished, ID: id}:
			case <-s.done:
			}
		}()
		// Initial park: the dispatcher resumes us before any user
		// code runs, so exactly one coroutine is ever runnable.
		select {
		case <-sc.resume:
		case <-s.done:
			return
		}
		fn(sc)
	})
	return Parked{id: id, resume: sc.resume, scope: sc}
}

// TakeParked removes one parked coroutine by ID (dispatcher-only).
func (s *Scheduler) TakeParked(id int) []Parked {
	for index, entry := range s.parkedList {
		if entry.id == id {
			s.parkedList = append(s.parkedList[:index], s.parkedList[index+1:]...)
			return []Parked{entry}
		}
	}
	return nil
}

// Teardown closes the done channel so every parked coroutine
// observes teardown and exits (joined by Run). Resume sends are
// deliberately absent: every blocking select in Runner already
// includes done, and a resume racing done could return a nil
// Park result past teardown.
func (s *Scheduler) Teardown(ready []Parked) {
	s.doneOnce.Do(func() { close(s.done) })
	s.parkedList = nil
}
