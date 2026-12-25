// Package session is the host-session API sketch (section 9.4, A14).
//
// Files (section 18.1): session.go (sentinels at top, Session, Create, Complete, Options).
package session

import (
	"errors"

	"chronos/design/sketches/workflow"
)

// ErrFailed reports a failed host session.
var ErrFailed = errors.New("session: failed")

// ErrCreationTimeoutRequired reports a missing creation timeout.
var ErrCreationTimeoutRequired = errors.New("session: creation timeout is required")

// ErrExecutionTimeoutRequired reports a missing execution timeout.
var ErrExecutionTimeoutRequired = errors.New("session: execution timeout is required")

// Session is one live host session on a worker.
type Session struct{}

// Create reserves a host session on the ambient worker. It runs
// inside workflow code, so it takes workflow.Context (section 9.7).
func Create(ctx workflow.Context, opts Options) (*Session, error) {
	if opts.CreationTimeout <= 0 {
		return nil, ErrCreationTimeoutRequired
	}
	if opts.ExecutionTimeout <= 0 {
		return nil, ErrExecutionTimeoutRequired
	}
	return &Session{}, nil
}

// Complete releases the session slot on its host worker.
func (s *Session) Complete(ctx workflow.Context) error { return nil }
