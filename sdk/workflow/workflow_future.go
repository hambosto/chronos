package workflow

import (
	"errors"
	"fmt"
	"slices"
	"sync"
	"time"

	"github.com/hambosto/chronos/sdk/internal/coroutine"
)

// ErrSettableClosed reports setting a closed future.
var ErrSettableClosed = errors.New("workflow: future already set")

// ApplicationError is the workflow application-failure carrier
// (section 18a.2: fields unexported, constructor-only, category
// zero maps to Normal).
type ApplicationError struct {
	cause          error
	message        string
	errType        string
	category       ApplicationErrorCategory
	nextRetryDelay time.Duration
	nonRetryable   bool
}

// ApplicationErrorCategory classifies an ApplicationError.
type ApplicationErrorCategory int

const (
	// ApplicationErrorUnknown is the zero value (maps to Normal).
	ApplicationErrorUnknown ApplicationErrorCategory = iota
	// ApplicationErrorNormal is the default category.
	ApplicationErrorNormal
	// ApplicationErrorExpected marks expected business failures.
	ApplicationErrorExpected
)

// NewApplicationError builds an ApplicationError. The Unknown
// category maps to Normal (section 18a.2).
func NewApplicationError(message, errType string, nonRetryable bool) *ApplicationError {
	return &ApplicationError{
		message:      message,
		errType:      errType,
		nonRetryable: nonRetryable,
		category:     ApplicationErrorNormal,
	}
}

// ApplicationErrorOptions carries the options form
// (section 9.7): Cause chains, Category defaults Normal.
type ApplicationErrorOptions struct {
	Cause          error
	Details        string
	NonRetryable   bool
	NextRetryDelay time.Duration
	Category       ApplicationErrorCategory
}

// NewApplicationErrorWithOptions builds an ApplicationError
// from options (section 9.7). Message/type ride the error
// value; Details is retained for converter encoding.
func NewApplicationErrorWithOptions(message, errType string, opts ApplicationErrorOptions) *ApplicationError {
	category := opts.Category
	if category == ApplicationErrorUnknown {
		category = ApplicationErrorNormal
	}
	return &ApplicationError{
		cause:          opts.Cause,
		message:        message,
		errType:        errType,
		nonRetryable:   opts.NonRetryable,
		nextRetryDelay: opts.NextRetryDelay,
		category:       category,
	}
}

// Error returns the application error message.
func (e *ApplicationError) Error() string {
	if e.errType != "" {
		return e.errType + ": " + e.message
	}
	return e.message
}

// Type returns the application error type name.
func (e *ApplicationError) Type() string { return e.errType }

// IsNonRetryable reports whether retry must not happen.
func (e *ApplicationError) IsNonRetryable() bool { return e.nonRetryable }

// Category returns the error category.
func (e *ApplicationError) Category() ApplicationErrorCategory { return e.category }

// NextRetryDelay returns the server retry override carried
// by this error (zero = policy-computed backoff, Appendix B).
func (e *ApplicationError) NextRetryDelay() time.Duration { return e.nextRetryDelay }

// WithNextRetryDelay returns a copy carrying a next-retry-delay
// override (Appendix B): the server uses it instead of the
// computed backoff interval for this failure.
func (e *ApplicationError) WithNextRetryDelay(delay time.Duration) *ApplicationError {
	copied := *e
	copied.nextRetryDelay = delay
	return &copied
}

// Unwrap returns the underlying cause when present.
func (e *ApplicationError) Unwrap() error { return e.cause }

// Future is one in-flight async result of type T (section
// 18a.8: erased storage, typed at Get; Get parks, never blocks
// on a real channel). Safe for concurrent coroutine use within
// one scheduler execution; do not share across schedulers.
type Future[T any] struct {
	value   any
	err     error
	wake    func(id int)
	waiters []int
	mu      sync.Mutex
	set     bool
}

// Get blocks by parking until the result is set, then returns
// the typed value: a stored error passes through, a nil value
// yields the zero T, and a type mismatch yields a TypeMismatch
// ApplicationError (never a panic, section 18a.8).
func (f *Future[T]) Get(ctx Context) (T, error) {
	var zero T
	scope, ok := ctx.(*SchedulerScope)
	if !ok {
		return zero, ErrNoScheduler
	}
	for {
		f.mu.Lock()
		if f.set {
			value := f.value
			setErr := f.err
			f.mu.Unlock()
			if setErr != nil {
				return zero, setErr
			}
			if value == nil {
				return zero, nil
			}
			typed, isTyped := value.(T)
			if !isTyped {
				return zero, NewApplicationError("activity result type mismatch", "TypeMismatch", true)
			}
			return typed, nil
		}
		f.waiters = append(f.waiters, scope.scope.ID())
		f.mu.Unlock()
		if err := scope.scope.Park(); err != nil {
			// Remove our stale waiter entry (teardown path).
			f.mu.Lock()
			if i := slices.Index(f.waiters, scope.scope.ID()); i >= 0 {
				f.waiters = slices.Delete(f.waiters, i, i+1)
			}
			f.mu.Unlock()
			return zero, fmt.Errorf("get: %w", err)
		}
	}
}

// SettableFuture is the producing side of a Future.
type SettableFuture[T any] struct {
	future *Future[T]
}

// NewSettableFuture creates a settable future pair.
func NewSettableFuture[T any]() (*Future[T], *SettableFuture[T]) {
	future := &Future[T]{}
	return future, &SettableFuture[T]{future: future}
}

// Set resolves the future with a value (second Set errors).
func (s *SettableFuture[T]) Set(value T) error {
	return s.Resolve(value, nil)
}

// SetError resolves the future with an error.
func (s *SettableFuture[T]) SetError(err error) error {
	return s.Resolve(nil, err)
}

// ResolveFirst resolves the future with a value or error on the
// sole-setter path (GoFuture): the first resolver wins and later
// resolutions are no-ops, so the spawning coroutine needs no
// error handling. Public Set/SetError keep checked semantics.
func (s *SettableFuture[T]) ResolveFirst(value any, err error) {
	future := s.future
	future.mu.Lock()
	if future.set {
		future.mu.Unlock()
		return
	}
	future.set = true
	future.value = value
	future.err = err
	waiters := future.waiters
	future.waiters = nil
	wake := future.wake
	future.mu.Unlock()
	if wake != nil {
		for _, id := range waiters {
			wake(id)
		}
	}
}

// Resolve resolves the future with a value or error; a second
// resolution returns ErrSettableClosed.
func (s *SettableFuture[T]) Resolve(value any, err error) error {
	future := s.future
	future.mu.Lock()
	if future.set {
		future.mu.Unlock()
		return ErrSettableClosed
	}
	future.set = true
	future.value = value
	future.err = err
	waiters := future.waiters
	future.waiters = nil
	wake := future.wake
	future.mu.Unlock()
	if wake != nil {
		for _, id := range waiters {
			wake(id)
		}
	}
	return nil
}

// SetWake installs the scheduler wake callback (runtime wiring).
func (f *Future[T]) SetWake(wake func(id int)) {
	f.mu.Lock()
	f.wake = wake
	f.mu.Unlock()
}

// Ready reports whether the future has been resolved (Selector
// branches poll this; section 7.3).
func (f *Future[T]) Ready() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.set
}

// Selector picks the first ready branch deterministically
// (section 7.3): branches are tried in slice order; the first
// ready branch's case runs, others stay pending for later
// selects. Branch readiness comes from Future.Ready /
// Channel.Ready under their locks; resolution wakes the
// selecting coroutine via the primitives' wake callbacks, which
// the runtime wires to the scheduler. Timer branches land M4.1.
type Selector struct {
	cases []func() bool
}

// NewSelector builds a selector over branch-ready predicates.
func NewSelector(cases ...func() bool) *Selector {
	return &Selector{cases: cases}
}

// Select parks until some branch is ready, then runs the first
// ready branch (deterministic slice order) and returns its index.
func (s *Selector) Select(ctx Context) (int, error) {
	scope, ok := ctx.(*SchedulerScope)
	if !ok {
		return -1, ErrNoScheduler
	}
	for {
		for index, ready := range s.cases {
			if ready() {
				return index, nil
			}
		}
		if err := scope.scope.Park(); err != nil {
			return -1, fmt.Errorf("select: %w", err)
		}
	}
}

// GoFuture launches fn on a spawned coroutine and returns a
// future for its result (deterministic child execution). The
// caller wires the future's wake to the scheduler (tests and
// the M2.6 runtime do); until then Get parks until Set wakes it.
func GoFuture[T any](ctx Context, task func(Context) (T, error)) *Future[T] {
	future, settable := NewSettableFuture[T]()
	scope, ok := ctx.(*SchedulerScope)
	if !ok {
		// No dispatcher owns this call: resolve with the
		// no-scheduler error so Get fails typed, never parks.
		settable.ResolveFirst(nil, ErrNoScheduler)
		return future
	}
	parent := scope
	scope.scope.Spawn(func(inner coroutine.Scope) {
		result, err := task(&SchedulerScope{
			scope:           inner,
			now:             parent.now,
			info:            parent.info,
			sched:           parent.sched,
			activityOptions: parent.activityOptions,
		})
		settable.ResolveFirst(result, err)
	})
	return future
}
