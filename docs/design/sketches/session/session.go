package session

import (
	"chronos/design/sketches/workflow"
	"errors"
	"time"
)

// ErrFailed reports a failed host session.
var ErrFailed = errors.New("session: failed")

// Options configures one host session. CreationTimeout and
// ExecutionTimeout are required and have no defaults.
type Options struct {
	CreationTimeout  time.Duration // required; 0 is invalid
	ExecutionTimeout time.Duration // required; 0 is invalid
	HeartbeatTimeout time.Duration // 0 means the 20s default
}

// Session is one live host session on a worker.
type Session struct{}

// Create reserves a host session on the ambient worker. It runs
// inside workflow code, so it takes workflow.Context (section 9.7).
func Create(ctx workflow.Context, opts Options) (*Session, error) {
	if opts.CreationTimeout <= 0 {
		return nil, errors.New("session: creation timeout is required")
	}
	if opts.ExecutionTimeout <= 0 {
		return nil, errors.New("session: execution timeout is required")
	}
	return &Session{}, nil
}

// Complete releases the session slot on its host worker.
func (s *Session) Complete(ctx workflow.Context) error { return nil }
