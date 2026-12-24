package workflow

import (
	"time"
)

// ApplicationError lives in workflow_future.go (the promoted
// impl shape): a message, type name, and non-retryable flag with
// the Unknown->Normal category mapping. The richer Options shape
// sketched here previously (NextRetryDelay) returns with the M3
// activity work that consumes it (DECISIONS §66).

// RetryPolicy configures activity retries (Appendix B). Zero fields
// take the documented defaults; MaximumAttempts 0 means unlimited
// retries (explicit parity semantics, Appendix B).
type RetryPolicy struct {
	InitialInterval        time.Duration
	BackoffCoefficient     float64
	MaximumInterval        time.Duration
	MaximumAttempts        int
	NonRetryableErrorTypes []string
}

// ActivityOptions carries per-activity execution options.
type ActivityOptions struct {
	ActivityID             string
	TaskQueue              string
	Headers                map[string]string
	ScheduleToStartTimeout time.Duration
	StartToCloseTimeout    time.Duration
	ScheduleToCloseTimeout time.Duration
	HeartbeatTimeout       time.Duration
	RetryPolicy            *RetryPolicy
	WaitForCancellation    bool
}

// WithActivityOptions returns a context carrying activity options.
func WithActivityOptions(ctx Context, opts ActivityOptions) Context { return ctx }

// ExecuteActivity schedules an activity and returns its future. The
// registry core is dynamic (any); use ExecuteActivityAs for typing.
func ExecuteActivity(ctx Context, activity any, args ...any) *Future[any] {
	return &Future[any]{}
}

// ExecuteActivityAs is the generic typed facade over ExecuteActivity.
func ExecuteActivityAs[T any](ctx Context, activity any, args ...any) *Future[T] {
	return &Future[T]{}
}

// ExecuteChildWorkflow starts a child workflow.
func ExecuteChildWorkflow(ctx Context, fn any, args ...any) Future[any] {
	return Future[any]{}
}
