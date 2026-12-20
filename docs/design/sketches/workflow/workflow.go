// Package workflow is the deterministic workflow API sketch (section 9.2/9.7).
package workflow

import (
	"errors"
	"time"

	"go.uber.org/zap"
)

// Context is the workflow-internal trusted context. It is not a
// context.Context and must never be converted into one.
type Context interface {
	Done() <-chan struct{}
	Err() error
	Deadline() (time.Time, bool)
	Value(key any) any
}

// ApplicationErrorCategory classifies an ApplicationError for metrics.
type ApplicationErrorCategory int

const (
	// ApplicationErrorNormal is the default error category.
	ApplicationErrorNormal ApplicationErrorCategory = iota
	// ApplicationErrorExpected marks expected business failures,
	// excluded from error metrics and error logs.
	ApplicationErrorExpected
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
	nonRetryable   bool
	nextRetryDelay time.Duration
	category       ApplicationErrorCategory
}

// NewApplicationError creates an ApplicationError.
func NewApplicationError(message, errType string, opts ApplicationErrorOptions) *ApplicationError {
	return &ApplicationError{message: message, errType: errType, nonRetryable: opts.NonRetryable, nextRetryDelay: opts.NextRetryDelay, category: opts.Category}
}

// Error returns the application error message.
func (e *ApplicationError) Error() string { return e.message }

// Type returns the application error type.
func (e *ApplicationError) Type() string { return e.errType }

// NonRetryable reports whether retries are disabled for this error.
func (e *ApplicationError) NonRetryable() bool { return e.nonRetryable }

// Category returns the application error category.
func (e *ApplicationError) Category() ApplicationErrorCategory { return e.category }

// CanceledError reports workflow cancellation.
type CanceledError struct{ Reason string }

// Error returns the cancellation message.
func (e *CanceledError) Error() string { return "workflow canceled: " + e.Reason }

// TimeoutError reports a workflow or activity timeout.
type TimeoutError struct{ Kind string }

// Error returns the timeout message.
func (e *TimeoutError) Error() string { return "timeout: " + e.Kind }

// RetryPolicy configures activity retries.
type RetryPolicy struct {
	InitialInterval    time.Duration
	BackoffCoefficient float64
	MaximumAttempts    int
}

// ActivityOptions carries per-activity execution options.
type ActivityOptions struct {
	StartToCloseTimeout    time.Duration
	ScheduleToCloseTimeout time.Duration
	RetryPolicy            *RetryPolicy
}

// WithActivityOptions returns a context carrying activity options.
func WithActivityOptions(ctx Context, opts ActivityOptions) Context { return ctx }

// Future is one in-flight async result of type T.
type Future[T any] struct {
	value any
	err   error
}

// Get blocks by yielding to the scheduler until the result is ready.
func (f Future[T]) Get(ctx Context) (T, error) {
	var zero T
	if f.err != nil {
		return zero, f.err
	}
	if f.value == nil {
		return zero, nil
	}
	typed, ok := f.value.(T)
	if !ok {
		return zero, &ApplicationError{message: "activity result type mismatch", errType: "TypeMismatch"}
	}
	return typed, nil
}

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

// Sleep suspends the workflow for d of workflow time.
func Sleep(ctx Context, d time.Duration) error { return nil }

// Timer is a pending workflow timer.
type Timer struct{}

// NewTimer creates a workflow timer.
func NewTimer(ctx Context, d time.Duration) *Timer { return &Timer{} }

// Get waits until the timer fires.
func (t *Timer) Get(ctx Context) error { return nil }

// Go launches a deterministic coroutine on the workflow scheduler.
func Go(ctx Context, fn func(Context)) {}

// Now returns deterministic workflow time.
func Now(ctx Context) time.Time { return time.Time{} }

// Logger returns the workflow logger.
func Logger(ctx Context) *zap.Logger { return zap.NewNop() }

// ExecutionInfo describes the running workflow execution. It is
// named differently from the Info accessor function in this package.
type ExecutionInfo struct {
	WorkflowID          string
	RunID               string
	IsRolloverSuggested bool
}

// Info returns the current workflow info.
func Info(ctx Context) ExecutionInfo { return ExecutionInfo{} }

// CompensationPlan runs registered compensations in reverse order on failure.
type CompensationPlan struct{}

// NewCompensationPlan creates an empty compensation plan.
func NewCompensationPlan() *CompensationPlan { return &CompensationPlan{} }

// Add registers one compensation with its arguments.
func (p *CompensationPlan) Add(fn any, args ...any) {}

// RunOnFailure runs compensations when *err is non-nil. Use deferred.
func (p *CompensationPlan) RunOnFailure(ctx Context, err *error) {}

// UpdateHandlerOptions configures an update handler.
type UpdateHandlerOptions struct {
	Validator any
}

// SetQueryHandler registers a query handler. The handler shape is
// func(input) (output, error); it is stored type-erased by the registry.
func SetQueryHandler(ctx Context, name string, handler any) error { return nil }

// SetUpdateHandler registers an update handler with a validator.
func SetUpdateHandler(ctx Context, name string, handler any, opts UpdateHandlerOptions) error {
	return nil
}

// ErrCanceled is matched by CanceledError unwrapping in workflow code.
var ErrCanceled = errors.New("workflow canceled")
