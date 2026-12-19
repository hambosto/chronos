// Package session is the host-session API sketch (section 9.4, A14).
package session

import (
	"context"
	"errors"
	"time"
)

// ErrFailed reports a failed host session.
var ErrFailed = errors.New("session failed")

// Options configures one host session. CreationTimeout and
// ExecutionTimeout are required and have no defaults.
type Options struct {
	CreationTimeout  time.Duration
	ExecutionTimeout time.Duration
	HeartbeatTimeout time.Duration // 0 means the 20s default
}

// Session is one live host session on a worker.
type Session struct{}

// Create reserves a host session on the ambient worker.
func Create(ctx context.Context, opts Options) (*Session, error) {
	if opts.CreationTimeout <= 0 {
		return nil, errors.New("session: CreationTimeout is required")
	}
	if opts.ExecutionTimeout <= 0 {
		return nil, errors.New("session: ExecutionTimeout is required")
	}
	return &Session{}, nil
}

// Complete releases the session slot on its host worker.
func (s *Session) Complete(ctx context.Context) error { return nil }

// Complete releases s. It mirrors the method for callers holding only a session value.
func Complete(ctx context.Context, s *Session) error {
	if s == nil {
		return errors.New("session: nil session")
	}
	return s.Complete(ctx)
}
