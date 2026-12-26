package workflow

import (
	"errors"
	"sync"
)

// ErrCanceledSentinel is returned by Cause for a cancelled
// context with no explicit cause (section 7.8, DECISIONS
// §93(8)): the workflow package's cancellation sentinel.
var ErrCanceledSentinel = errors.New("workflow: canceled")

// CancelCauseError carries a client/external cancellation
// reason as the workflow-visible cause (section 7.8).
type CancelCauseError struct {
	Reason string
}

// Error returns the cancellation reason message.
func (e *CancelCauseError) Error() string { return e.Reason }

// Is reports this error matches ErrCanceledSentinel for
// workflow code branching on cancellation.
func (e *CancelCauseError) Is(target error) bool {
	return target == ErrCanceledSentinel
}

// CancelCauseState is the scheduler-owned cancellation cause
// cell (section 7.8): the first cause set wins; nil cause
// means plain cancel (ErrCanceled). Owned by the Scheduler
// and closed by the worker when ExecutionCancelRequested
// lands in delivered history.
type CancelCauseState struct {
	cause error
	done  chan struct{}
	once  sync.Once
	mu    sync.Mutex
}

// NewCancelCauseState constructs an unset cause cell.
func NewCancelCauseState() *CancelCauseState {
	return &CancelCauseState{done: make(chan struct{})}
}

// Set records the first cause and closes Done (first cause
// wins; later sets are no-ops, section 7.8).
func (c *CancelCauseState) Set(cause error) {
	c.once.Do(func() {
		c.mu.Lock()
		c.cause = cause
		c.mu.Unlock()
		close(c.done)
	})
}

// Done returns the cancellation channel.
func (c *CancelCauseState) Done() <-chan struct{} { return c.done }

// ForCause returns a CancelFunc recording cause on first call.
func (c *CancelCauseState) ForCause(cause error) CancelFunc {
	return func() { c.Set(cause) }
}

// Cause returns the first cause, ErrCanceled when cancelled
// without one, or nil while live (§93(8)).
func (c *CancelCauseState) Cause() error {
	select {
	case <-c.done:
		c.mu.Lock()
		defer c.mu.Unlock()
		if c.cause == nil {
			return ErrCanceledSentinel
		}
		return c.cause
	default:
		return nil
	}
}

// WithCancelCause returns a context whose first cancellation
// sets cause (retrievable via Cause; section 7.8): nil cause
// = plain cancel. The returned CancelFunc requests
// cancellation of the derived context only.
func WithCancelCause(ctx Context, cause error) (Context, CancelFunc) {
	scope, ok := ctx.(*SchedulerScope)
	if !ok || scope.sched == nil {
		return ctx, func() {}
	}
	if scope.cancelState == nil {
		return ctx, NoopCancel
	}
	// Derived scope owns its own cause cell, seeded from the
	// parent's current cause at derive time (§93(8)): child
	// cancellation never cancels the parent scope.
	childState := NewCancelCauseState()
	if parentCause := scope.cancelState.Cause(); parentCause != nil {
		childState.Set(parentCause)
	}
	child := &SchedulerScope{
		scope:           scope.scope,
		now:             scope.now,
		info:            scope.info,
		sched:           scope.sched,
		activityOptions: scope.activityOptions,
		childOptions:    scope.childOptions,
		externalOptions: scope.externalOptions,
		cancelState:     childState,
		cancelCause:     cause,
	}
	return child, childState.ForCause(cause)
}

// NoopCancel is a CancelFunc that does nothing (used when
// WithCancelCause has no scheduler to bind).
func NoopCancel() {}

// CancelFunc requests cancellation of a WithCancelCause
// context (section 7.8).
type CancelFunc func()

// Cause returns the cancellation cause for ctx: the first
// cause set, ErrCanceled when cancelled without an explicit
// cause, or nil while live (§93(8)).
func Cause(ctx Context) error {
	scope, ok := ctx.(*SchedulerScope)
	if !ok || scope == nil || scope.cancelState == nil {
		return nil
	}
	return scope.cancelState.Cause()
}

// SeedCancelCause installs the delivered-history cancel
// cause on the scheduler (worker wiring, section 7.8): the
// latest ExecutionCancelRequested reason in history becomes
// the scope cause for this task; empty reason = plain cancel.
func (s *Scheduler) SeedCancelCause(cause error) {
	if s == nil || s.cancelState == nil {
		return
	}
	s.cancelState.Set(cause)
}

// CancelState returns the scheduler's cancellation cell for
// worker seeding.
func (s *Scheduler) CancelState() *CancelCauseState { return s.cancelState }
