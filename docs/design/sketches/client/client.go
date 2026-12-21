package client

import (
	"errors"
	"fmt"

	"go.uber.org/zap"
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

// Client is a Chronos client. It is safe for concurrent use.
type Client struct {
	opts   Options
	logger *zap.Logger
}

// New constructs a Client. It performs no network I/O (connections are
// lazy), so it takes no context.Context.
func New(opts Options) (*Client, error) {
	if err := opts.Validate(); err != nil {
		return nil, fmt.Errorf("client options: %w", err)
	}
	logger := opts.Logger
	if logger == nil {
		logger = zap.NewNop()
	}
	return &Client{opts: opts, logger: logger}, nil
}

// Close releases client resources. It is idempotent.
func (c *Client) Close() error { return nil }
