package client

import (
	"errors"
)

// ErrWorkflowAlreadyStarted matches a start colliding with a
// running execution under the fail conflict policy.
var ErrWorkflowAlreadyStarted = errors.New("client: workflow already started")

// ErrNamespaceNotFound matches an unknown namespace.
var ErrNamespaceNotFound = errors.New("client: namespace not found")

// ErrExecutionNotFound matches an unknown workflow/run.
var ErrExecutionNotFound = errors.New("client: execution not found")

// ErrStaleTaskToken rejects completions from a superseded task
// attempt (precondition at the wire, I6).
var ErrStaleTaskToken = errors.New("client: stale task token")

// ErrResourceExhausted matches a retryable resource-exhaustion
// rejection.
var ErrResourceExhausted = errors.New("client: resource exhausted")

// ErrServer matches any wire error without a typed Go form.
var ErrServer = errors.New("client: server error")

// ErrClientClosed matches use of a closed Client.
var ErrClientClosed = errors.New("client: client closed")

// ErrContextRequired reports a missing context.
var ErrContextRequired = errors.New("client: context is required")

// ErrIdentityRequired reports a missing worker identity for poll
// calls.
var ErrIdentityRequired = errors.New("client: worker identity is required")

// ErrUpdateFailed matches a workflow update that completed with
// a failure outcome; the failure detail rides wrapped (%s).
var ErrUpdateFailed = errors.New("client: update failed")

// ErrQueryRejected matches an in-band query rejection
// (upstream QueryRejected response on a matching reject
// condition); the execution status rides QueryRejectedError.
var ErrQueryRejected = errors.New("client: query rejected")

// QueryRejectedError carries the rejected execution status.
type QueryRejectedError struct {
	Status string
}

// Error returns the rejection message with its status.
func (e *QueryRejectedError) Error() string {
	return "client: query rejected: " + e.Status
}

// Unwrap exposes ErrQueryRejected for errors.Is.
func (e *QueryRejectedError) Unwrap() error { return ErrQueryRejected }

// ServerError carries a wire error detail. It unwraps to the
// cause so context.Canceled/context.DeadlineExceeded stay
// detectable via errors.Is.
type ServerError struct {
	Cause  error
	Code   string
	Detail string
}

// Error returns the formatted server error.
func (e *ServerError) Error() string {
	if e.Cause != nil {
		return "server error " + e.Code + " (" + e.Detail + "): " + e.Cause.Error()
	}
	return "server error " + e.Code + " (" + e.Detail + ")"
}

// Unwrap returns the underlying cause, preserving ctx sentinels.
func (e *ServerError) Unwrap() error { return e.Cause }

// Is reports whether target is ErrServer.
func (e *ServerError) Is(target error) bool { return target == ErrServer }

// ApplicationError is a workflow/activity application failure with
// a type name and retryability (section 9).
type ApplicationError struct {
	// Type is the application error type name.
	Type string
	// Message is the human-readable message.
	Message string
	// NonRetryable marks the failure terminal for retry policies.
	NonRetryable bool
}

// Error returns the application error message.
func (e *ApplicationError) Error() string {
	if e.Type != "" {
		return e.Type + ": " + e.Message
	}
	return e.Message
}

// IsNonRetryable reports whether the failure must not retry.
func (e *ApplicationError) IsNonRetryable() bool { return e.NonRetryable }

// CanceledError reports a workflow canceled by request.
type CanceledError struct {
	// Details carries the cancel reason payload when present.
	Details string
}

// Error returns the canceled summary.
func (e *CanceledError) Error() string { return "canceled: " + e.Details }

// TimeoutError reports a workflow/activity timeout.
type TimeoutError struct {
	// Cause is the underlying timeout cause when present.
	Cause error
	// TimeoutType is the timeout kind (execution/run/activity...).
	TimeoutType string
}

// Error returns the timeout summary.
func (e *TimeoutError) Error() string { return "timeout: " + e.TimeoutType }

// Unwrap returns the timeout cause.
func (e *TimeoutError) Unwrap() error { return e.Cause }

// ActivityError wraps an activity failure with its identity.
type ActivityError struct {
	Cause        error
	ActivityID   string
	ActivityType string
}

// Error returns the activity failure summary.
func (e *ActivityError) Error() string {
	return "activity " + e.ActivityType + "/" + e.ActivityID + " failed"
}

// Unwrap returns the underlying activity cause.
func (e *ActivityError) Unwrap() error { return e.Cause }

// ChildWorkflowError wraps a child workflow failure
// (DECISIONS §92(13): StartedEventID, WorkflowID, RunID, Cause).
type ChildWorkflowError struct {
	Cause          error
	WorkflowID     string
	WorkflowType   string
	RunID          string
	StartedEventID int64
}

// Error returns the child failure summary.
func (e *ChildWorkflowError) Error() string {
	return "child workflow " + e.WorkflowType + "/" + e.WorkflowID + " failed"
}

// Unwrap returns the underlying child cause.
func (e *ChildWorkflowError) Unwrap() error { return e.Cause }

// IsCanceled reports whether err is a CanceledError.
func IsCanceled(err error) bool {
	_, ok := errors.AsType[*CanceledError](err)
	return ok
}
