// Package workflow is the deterministic workflow API sketch (section 9.2/9.7).
//
// Files (section 18.1): workflow.go (Context), workflow_activity.go (application-error family at top, RetryPolicy, ActivityOptions, activity execution, Future), workflow_timer.go (Sleep, Timer), workflow_runtime.go (ErrCanceled/CanceledError/TimeoutError at top, Go, Now, Logger, Info, query/update handlers), workflow_compensation.go (CompensationPlan).
package workflow

import (
	"context"
	"errors"
	"time"
)

// ErrCanceled reports a workflow context canceled by request.
var ErrCanceled = errors.New("workflow: canceled")

// Context is the workflow-internal trusted context. It is not a
// context.Context and must never be converted into one (section
// 7.3 determinism): workflow code blocks on futures/channels
// owned by the scheduler, never on goroutines or wall-clock waits.
type Context interface {
	// Done closes on cancellation.
	Done() <-chan struct{}
	// Err returns nil until Done closes.
	Err() error
	// Deadline returns the task deadline when the scheduler set one.
	Deadline() (time.Time, bool)
	// Value returns scheduler-scoped values.
	Value(key any) any
	// Now returns replay time (event timestamps; section 7.3).
	Now() time.Time
}

// Info identifies the executing workflow (section 7.3).
type Info = ExecutionInfo

// ExecutionContext is the M2.4 fresh-task context: cancellation
// rides the worker's task context; Now is the task's started
// event time carried in history (deterministic per replay).
type ExecutionContext struct {
	ctx  context.Context
	info Info
	now  time.Time
}

// NewExecutionContext wraps a task context for workflow code. A
// nil ctx degrades to a never-cancelling context instead of
// panicking on first use (zero-value safety, section 18.3 spirit).
func NewExecutionContext(ctx context.Context, info Info, now time.Time) ExecutionContext { //nolint:contextcheck // nil-ctx guard substitutes Background; documented zero-value safety
	if ctx == nil {
		ctx = context.Background()
	}
	return ExecutionContext{ctx: ctx, info: info, now: now}
}

// Done returns the cancellation channel.
func (c ExecutionContext) Done() <-chan struct{} {
	if c.ctx == nil {
		return nil
	}
	return c.ctx.Done()
}

// Err returns the cancellation cause (ErrCanceled-shaped).
func (c ExecutionContext) Err() error {
	if c.ctx == nil {
		return nil
	}
	if err := c.ctx.Err(); err != nil {
		return ErrCanceled
	}
	return nil
}

// Deadline returns the task deadline.
func (c ExecutionContext) Deadline() (time.Time, bool) {
	if c.ctx == nil {
		return time.Time{}, false
	}
	return c.ctx.Deadline()
}

// Value returns context values (scheduler values land M2.5).
func (c ExecutionContext) Value(key any) any {
	if c.ctx == nil {
		return nil
	}
	return c.ctx.Value(key)
}

// Now returns the task's event time (replay-deterministic).
func (c ExecutionContext) Now() time.Time { return c.now }

// Info returns the executing workflow identity.
func (c ExecutionContext) Info() ExecutionInfo { return c.info }
