package workflow

import (
	"time"
)

// ApplicationErrorOptions carries optional ApplicationError fields.
type ApplicationErrorOptions struct {
	NonRetryable   bool
	NextRetryDelay time.Duration
	Category       ApplicationErrorCategory
}

// ApplicationError is a business failure returned by workflow code.
type ApplicationError struct {
	message        string
	errType        string
	isNonRetryable bool
	nextRetryDelay time.Duration
	category       ApplicationErrorCategory
}

// NewApplicationError creates an ApplicationError. An
// ApplicationErrorUnknown category (the Options zero value) means
// ApplicationErrorNormal.
func NewApplicationError(message, errType string, opts ApplicationErrorOptions) *ApplicationError {
	category := opts.Category
	if category == ApplicationErrorUnknown {
		category = ApplicationErrorNormal
	}
	return &ApplicationError{
		message:        message,
		errType:        errType,
		isNonRetryable: opts.NonRetryable,
		nextRetryDelay: opts.NextRetryDelay,
		category:       category,
	}
}

// Error returns the application error message.
func (e *ApplicationError) Error() string { return e.message }

// Type returns the application error type.
func (e *ApplicationError) Type() string { return e.errType }

// IsNonRetryable reports whether retries are disabled for this error.
func (e *ApplicationError) IsNonRetryable() bool { return e.isNonRetryable }

// Category returns the application error category.
func (e *ApplicationError) Category() ApplicationErrorCategory { return e.category }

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
	StartToCloseTimeout    time.Duration
	ScheduleToCloseTimeout time.Duration
	RetryPolicy            *RetryPolicy
}

// WithActivityOptions returns a context carrying activity options.
func WithActivityOptions(ctx Context, opts ActivityOptions) Context { return ctx }

// ExecuteActivity schedules an activity and returns its future. The
// registry core is dynamic (any); use ExecuteActivityAs for typing.
func ExecuteActivity(ctx Context, activity any, args ...any) Future[any] {
	return Future[any]{}
}

// ExecuteActivityAs is the generic typed facade over ExecuteActivity.
func ExecuteActivityAs[T any](ctx Context, activity any, args ...any) Future[T] {
	return Future[T]{}
}

// ExecuteChildWorkflow starts a child workflow.
func ExecuteChildWorkflow(ctx Context, fn any, args ...any) Future[any] {
	return Future[any]{}
}
