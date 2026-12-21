package workflow

import (
	"errors"
	"time"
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
