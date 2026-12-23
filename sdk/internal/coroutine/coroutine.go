package coroutine

import (
	"context"
	"errors"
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

// parked is one coroutine slot (dispatcher-owned while parked).
type parked struct {
	id     int
	resume chan struct{}
	scope  *scope
}

// scope is the Scope implementation bound to one coroutine.
type scope struct {
	sched  *Scheduler
	id     int
	resume chan struct{}
	done   chan struct{}
}

// Done returns the teardown channel.
func (c *scope) Done() <-chan struct{} { return c.done }

// Err returns ErrSchedulerStopped after teardown begins.
func (c *scope) Err() error {
	select {
	case <-c.done:
		return ErrSchedulerStopped
	default:
		return nil
	}
}

// ID returns the coroutine index.
func (c *scope) ID() int { return c.id }

// Park sends EventParked then blocks on the private resume
// channel or teardown — never on a real channel/mutex.
func (c *scope) Park() error {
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
func (c *scope) Yield() {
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
func (c *scope) Spawn(fn Coroutine) {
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
	wake       chan int
	done       chan struct{}
	parkedList []parked
	nextID     int
	wg         sync.WaitGroup
}

// New creates an empty scheduler.
func New() *Scheduler {
	return &Scheduler{
		events: make(chan Event),
		wake:   make(chan int, 64),
		done:   make(chan struct{}),
	}
}

// Spawn registers one coroutine. Coroutines never start until Run.
func (s *Scheduler) Spawn(fn Coroutine) {
	s.coroutines = append(s.coroutines, fn)
}

// Wake makes a parked coroutine runnable again (SDK primitives
// call it when a future resolves, a channel delivers, or a timer
// fires). Waking an unknown/finished ID is a no-op.
func (s *Scheduler) Wake(id int) {
	select {
	case s.wake <- id:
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
	if ctx == nil {
		return ErrSchedulerStopped
	}
	ready := make([]parked, 0, len(s.coroutines))
	for _, fn := range s.coroutines {
		ready = append(ready, s.start(fn))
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
			// Blocked: wait for a wake or cancellation.
			select {
			case id := <-s.wake:
				ready = append(ready, s.takeParked(id)...)
			case <-ctx.Done():
				s.teardown(ready)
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
			s.teardown(append([]parked{current}, ready...))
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
				ready = append(ready, s.start(event.Spawn))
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
			s.teardown(append([]parked{current}, ready...))
			return ctx.Err()
		}
		if panicErr != nil {
			running = false
		}
	}
	s.teardown(ready)
	s.wg.Wait()
	return panicErr
}

// start launches one coroutine goroutine parked on its resume
// channel until the dispatcher resumes it.
func (s *Scheduler) start(fn Coroutine) parked {
	id := s.nextID
	s.nextID++
	sc := &scope{
		sched:  s,
		id:     id,
		resume: make(chan struct{}),
		done:   s.done,
	}
	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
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
	}()
	return parked{id: id, resume: sc.resume, scope: sc}
}

// takeParked removes one parked coroutine by ID (dispatcher-only).
func (s *Scheduler) takeParked(id int) []parked {
	for index, entry := range s.parkedList {
		if entry.id == id {
			s.parkedList = append(s.parkedList[:index], s.parkedList[index+1:]...)
			return []parked{entry}
		}
	}
	return nil
}

// teardown closes the done channel and resumes every survivor so
// parked coroutines observe teardown and exit (joined by Run).
func (s *Scheduler) teardown(ready []parked) {
	select {
	case <-s.done:
	default:
		close(s.done)
	}
	for _, entry := range ready {
		select {
		case entry.resume <- struct{}{}:
		default:
		}
	}
	for _, entry := range s.parkedList {
		select {
		case entry.resume <- struct{}{}:
		default:
		}
	}
	s.parkedList = nil
}
