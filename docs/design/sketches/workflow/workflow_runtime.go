package workflow

import (
	"errors"
	"time"

	"go.uber.org/zap"
)

// ErrCanceled is matched by CanceledError unwrapping in workflow code.
var ErrCanceled = errors.New("workflow: canceled")

// ApplicationErrorCategory classifies an ApplicationError for metrics.
type ApplicationErrorCategory int

const (
	// ApplicationErrorUnknown is the zero value; constructors treat it
	// as ApplicationErrorNormal, an explicit setting is required to
	// choose any other category (section 18.1 enum rule).
	ApplicationErrorUnknown ApplicationErrorCategory = iota
	// ApplicationErrorNormal is the default error category.
	ApplicationErrorNormal
	// ApplicationErrorExpected marks expected business failures,
	// excluded from error metrics and error logs.
	ApplicationErrorExpected
)

// CanceledError reports workflow cancellation. It matches ErrCanceled
// with errors.Is (section 9.7 unwrap rule).
type CanceledError struct{ Reason string }

// Is reports whether target is ErrCanceled.
func (e *CanceledError) Is(target error) bool { return target == ErrCanceled }

// Error returns the cancellation message.
func (e *CanceledError) Error() string { return "workflow canceled: " + e.Reason }

// TimeoutError reports a workflow or activity timeout.
type TimeoutError struct{ Kind string }

// Error returns the timeout message.
func (e *TimeoutError) Error() string { return "timeout: " + e.Kind }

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
