package client

import (
	"errors"
	"fmt"
)

// ErrWorkflowAlreadyStarted matches a start that collided with a running execution.
var ErrWorkflowAlreadyStarted = errors.New("client: workflow already started")

// ErrNamespaceNotFound matches an unknown namespace.
var ErrNamespaceNotFound = errors.New("client: namespace not found")

// ErrStaleTaskToken rejects completions from a superseded task attempt.
var ErrStaleTaskToken = errors.New("client: stale task token")

// ErrResourceExhausted matches a retryable resource-exhaustion rejection.
var ErrResourceExhausted = errors.New("client: resource exhausted")

// ErrServer matches any wire error without a typed Go form.
var ErrServer = errors.New("client: server error")

// ErrClientClosed matches use of a closed Client.
var ErrClientClosed = errors.New("client: client closed")

// ServerError carries a wire error detail. It unwraps to the cause, so
// context.Canceled and context.DeadlineExceeded stay detectable.
type ServerError struct {
	Code   string
	Detail string
	Cause  error
}

// Error returns the formatted server error.
func (e *ServerError) Error() string {
	return fmt.Sprintf("server error %s (%s): %v", e.Code, e.Detail, e.Cause)
}

// Unwrap returns the underlying cause.
func (e *ServerError) Unwrap() error { return e.Cause }

// Is reports whether target is ErrServer.
func (e *ServerError) Is(target error) bool { return target == ErrServer }

// ErrContextRequired reports a missing context.
var ErrContextRequired = errors.New("client: context is required")

// ErrNegativeRPCTimeout reports a negative RPC timeout.
var ErrNegativeRPCTimeout = errors.New("client: rpc timeout must not be negative")

// ErrWorkerHeartbeatIntervalRange reports an out-of-range worker heartbeat interval.
var ErrWorkerHeartbeatIntervalRange = errors.New("client: worker heartbeat interval must be negative (disable) or between 1s and 60s")

// ErrWorkerHeartbeatIntervalTooSmall reports a worker heartbeat interval below the minimum.
var ErrWorkerHeartbeatIntervalTooSmall = errors.New("client: worker heartbeat interval below the 1s minimum")
