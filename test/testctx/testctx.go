// Package testctx mirrors the upstream test-context discipline
// (chrono testconformance parity strategy): one timeout-bearing
// context per test, derived from t.Context(), so cleanup,
// cancellation, and await deadlines share a single owner.
package testctx

import (
	"context"
	"os"
	"sync"
	"testing"
	"time"
)

// DefaultTimeout bounds one test context unless a test asks for
// more via WithTimeout.
const DefaultTimeout = 90 * time.Second

// maxTimeout caps the total lifetime of a default context from
// its creation; EnsureRemaining never extends past it.
const maxTimeout = 2 * time.Minute

const timeoutEnvVar = "CHRONOS_TEST_TIMEOUT"

type contextState struct {
	ctx       context.Context
	cancel    context.CancelFunc
	deadline  time.Time
	createdAt time.Time
	mu        sync.Mutex
	explicit  bool
}

var contexts sync.Map //nolint:gochecknoglobals // one context store per test binary (upstream testcontext parity)

// For returns the test context for tb. The first call creates it
// and fixes its timeout; later calls return the current context.
// A different explicit timeout after creation fails the test
// instead of being silently ignored (upstream testcontext).
func For(tb testing.TB, opts ...Option) context.Context {
	tb.Helper()
	var cfg config
	for _, opt := range opts {
		opt(&cfg)
	}
	state := stateFor(tb)
	state.mu.Lock()
	defer state.mu.Unlock()
	now := time.Now()
	if state.ctx == nil {
		timeout := cfg.timeout
		if timeout == 0 {
			timeout = EffectiveTimeout()
		}
		deadline := now.Add(timeout)
		if goDeadline, ok := GoTestDeadline(tb); ok && goDeadline.Before(deadline) {
			deadline = goDeadline
		}
		state.deadline = deadline
		state.explicit = cfg.timeout != 0
		state.createdAt = now
		ctx, cancel := context.WithDeadline(tb.Context(), deadline)
		state.ctx = ctx
		state.cancel = cancel
		return ctx
	}
	if cfg.timeout != 0 && !state.explicit {
		tb.Fatalf("testctx: explicit timeout %v after default context created (deadline %v)", cfg.timeout, state.deadline)
	}
	return state.ctx
}

// EnsureRemaining replaces tb's context when less than want
// remains, extending it up to createdAt+max(default,
// maxTimeout). Explicit-timeout contexts are never extended past
// their ceiling.
func EnsureRemaining(tb testing.TB, want time.Duration) context.Context {
	tb.Helper()
	state := stateFor(tb)
	state.mu.Lock()
	defer state.mu.Unlock()
	if state.ctx == nil {
		return For(tb)
	}
	if state.explicit {
		return state.ctx
	}
	remaining := time.Until(state.deadline)
	if remaining >= want {
		return state.ctx
	}
	now := time.Now()
	ceiling := state.createdAt.Add(max(EffectiveTimeout(), maxTimeout))
	deadline := now.Add(want)
	if deadline.After(ceiling) {
		deadline = ceiling
	}
	if goDeadline, ok := GoTestDeadline(tb); ok && goDeadline.Before(deadline) {
		deadline = goDeadline
	}
	state.deadline = deadline
	ctx, cancel := context.WithDeadline(tb.Context(), deadline)
	oldCancel := state.cancel
	state.ctx = ctx
	state.cancel = cancel
	if oldCancel != nil {
		oldCancel()
	}
	return ctx
}

// GoTestDeadline returns the deadline imposed by go test
// -timeout, if any. tb.Context() does not carry it; only
// testing.T.Deadline does.
func GoTestDeadline(tb testing.TB) (time.Time, bool) {
	deadliner, hasDeadline := tb.(interface {
		Deadline() (time.Time, bool)
	})
	if !hasDeadline {
		return time.Time{}, false
	}
	defer func() { _ = recover() }()
	return deadliner.Deadline()
}

// StateFor returns (creating if needed) the context state for tb.
func stateFor(tb testing.TB) *contextState {
	if v, ok := contexts.Load(tb); ok {
		return v.(*contextState)
	}
	st := &contextState{}
	actual, _ := contexts.LoadOrStore(tb, st)
	if s, ok := actual.(*contextState); ok {
		return s
	}
	return st
}

// EffectiveTimeout resolves the default timeout from the
// CHRONOS_TEST_TIMEOUT env override.
func EffectiveTimeout() time.Duration {
	if s := os.Getenv(timeoutEnvVar); s != "" {
		if d, err := time.ParseDuration(s); err == nil && d > 0 {
			return d
		}
	}
	return DefaultTimeout
}

type config struct {
	timeout time.Duration
}

// Option configures For.
type Option func(*config)

// WithTimeout sets an explicit per-test ceiling (never extended
// by EnsureRemaining).
func WithTimeout(d time.Duration) Option {
	return func(c *config) { c.timeout = d }
}

// Default returns the effective default timeout For would use.
func Default() time.Duration {
	return EffectiveTimeout()
}
