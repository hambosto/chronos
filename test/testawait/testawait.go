// Package testawait provides context-bounded polling assertions
// for the Chronos conformance suite, mirroring the upstream
// await discipline: each attempt runs to completion before the
// next starts (no overlapping-attempt races), attempt failures
// are collected on the attempt T and reported on timeout, and
// the parent context always wins.
//
// Only use the attempt T for assertions inside the callback;
// using the real *testing.T (or suite assertions) is misuse and
// is detected immediately.
package testawait

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/hambosto/chronos/test/testctx"
)

// Defaults mirror upstream: a 10s per-attempt soft deadline and
// a 10s hard grace after cancellation before an attempt is
// declared deadlocked.
const (
	defaultAttemptTimeout      = 10 * time.Second
	defaultHardDeadlockTimeout = 10 * time.Second
	postAwaitReserve           = 10 * time.Second
)

const (
	attemptTimeoutEnvVar = "CHRONOS_AWAIT_ATTEMPT_TIMEOUT"
	hardDeadlockEnvVar   = "CHRONOS_AWAIT_HARD_DEADLOCK_TIMEOUT"
)

type attemptFailed struct{}

// T is passed to the condition callback. It intercepts assertion
// failures so the polling loop can retry instead of failing the
// test. Only use T for assertions (require.*, assert.*, Errorf,
// Fatalf); never for anything else.
type T struct {
	tb     testing.TB
	ctx    context.Context
	errors []string
	failed bool
}

// TB returns the test handle running the await loop.
func (t *T) TB() testing.TB { return t.tb }

// Context returns the await-scoped context for the current
// attempt.
func (t *T) Context() context.Context {
	if t.ctx != nil {
		return t.ctx
	}
	return t.tb.Context()
}

// Require returns assertions bound to the current attempt.
func (t *T) Require() *require.Assertions { return require.New(t) }

// AssertionT returns the current attempt as an assertion target.
func (t *T) AssertionT() require.TestingT { return t }

// Fail marks the current attempt as failed without stopping it.
func (t *T) Fail() { t.failed = true }

// Error records an error message for the timeout report.
func (t *T) Error(args ...any) {
	t.Fail()
	t.errors = append(t.errors, strings.TrimSuffix(fmt.Sprintln(args...), "\n"))
}

// Errorf records a formatted error for the timeout report.
func (t *T) Errorf(format string, args ...any) {
	t.Fail()
	t.errors = append(t.errors, fmt.Sprintf(format, args...))
}

// FailNow marks the attempt failed and stops it (require.*
// calls this). Unlike testing.TB.FailNow, it does not mark the
// test failed.
func (t *T) FailNow() {
	t.Fail()
	panic(attemptFailed{})
}

// Fatal records an error and stops this attempt.
func (t *T) Fatal(args ...any) {
	t.errors = append(t.errors, strings.TrimSuffix(fmt.Sprintln(args...), "\n"))
	t.FailNow()
}

// Fatalf records a formatted error and stops this attempt.
func (t *T) Fatalf(format string, args ...any) {
	t.Errorf(format, args...)
	t.FailNow()
}

// Failed reports whether this attempt has failed.
func (t *T) Failed() bool { return t.failed }

// Helper marks the calling function as a test helper.
func (t *T) Helper() {
	if t.tb != nil {
		t.tb.Helper()
	}
}

// Name returns the owning test name.
func (t *T) Name() string { return t.tb.Name() }

// Cleanup registers cleanup on the owning test.
func (t *T) Cleanup(f func()) { t.tb.Cleanup(f) }

// Setenv sets an env var on the owning test.
func (t *T) Setenv(key, value string) { t.tb.Setenv(key, value) }

// SkipNow skips the owning test.
func (t *T) SkipNow() { t.tb.SkipNow() }

// Run delegates to the owning test.
func (t *T) Run(name string, f func(t *testing.T)) bool {
	if r, ok := t.tb.(interface {
		Run(string, func(*testing.T)) bool
	}); ok {
		return r.Run(name, f)
	}
	panic("testawait: owning TB has no Run")
}

// TempDir returns a temp dir from the owning test.
func (t *T) TempDir() string { return t.tb.TempDir() }

// Chdir changes dir on the owning test.
func (t *T) Chdir(dir string) { t.tb.Chdir(dir) }

// Parallel delegates to the owning test (parallel tests only).
func (t *T) Parallel() {
	if p, ok := t.tb.(interface{ Parallel() }); ok {
		p.Parallel()
		return
	}
	panic("testawait: owning TB has no Parallel")
}

// Log logs on the owning test.
func (t *T) Log(args ...any) { t.tb.Log(args...) }

// Logf logs formatted on the owning test.
func (t *T) Logf(format string, args ...any) { t.tb.Logf(format, args...) }

// Skip skips the owning test with a message.
func (t *T) Skip(args ...any) { t.tb.Skip(args...) }

// Skipf skips the owning test with a formatted message.
func (t *T) Skipf(format string, args ...any) { t.tb.Skipf(format, args...) }

// Deadline delegates to the owning test when supported.
func (t *T) Deadline() (time.Time, bool) {
	if d, ok := t.tb.(interface {
		Deadline() (time.Time, bool)
	}); ok {
		return d.Deadline()
	}
	return time.Time{}, false
}

type config struct {
	timeoutMsg     string
	totalTimeout   time.Duration
	pollInterval   time.Duration
	attemptTimeout time.Duration
}

// LegacyConfig builds one legacy await config.
func legacyConfig(timeout, pollInterval time.Duration, msg string) config {
	return config{
		totalTimeout:   timeout,
		pollInterval:   pollInterval,
		attemptTimeout: envDuration(attemptTimeoutEnvVar, defaultAttemptTimeout),
		timeoutMsg:     msg,
	}
}

// Require polls condition until it succeeds (no attempt
// failures), the parent context ends, or timeout expires.
func Require(ctx context.Context, tb testing.TB, condition func(*T), timeout, pollInterval time.Duration) {
	tb.Helper()
	RunImpl(ctx, tb, condition, legacyConfig(timeout, pollInterval, ""))
}

// Requiref is Require with a timeout message.
func Requiref(ctx context.Context, tb testing.TB, condition func(*T), timeout, pollInterval time.Duration, msg string, args ...any) {
	tb.Helper()
	RunImpl(ctx, tb, condition, legacyConfig(timeout, pollInterval, fmt.Sprintf(msg, args...)))
}

// RequireTrue polls a boolean predicate until true or timeout.
// Only for side-effect-free local predicates; use Require for
// anything touching the server.
func RequireTrue(ctx context.Context, tb testing.TB, predicate func() bool, timeout, pollInterval time.Duration) {
	tb.Helper()
	Require(ctx, tb, func(at *T) {
		if !predicate() {
			at.Fail()
		}
	}, timeout, pollInterval)
}

// Rcv waits for the next value from ch, failing the test if the
// test context ends first.
func Rcv[V any](tb testing.TB, ch <-chan V) V {
	tb.Helper()
	ctx := testctx.For(tb)
	select {
	case value := <-ch:
		return value
	case <-ctx.Done():
		tb.Fatalf("context ended while waiting to receive from channel: %v", ctx.Err())
		var zero V
		return zero
	}
}

// Snd waits to send value to ch, failing the test if the test
// context ends or ch closes first.
func Snd[V any](tb testing.TB, channel chan<- V, value V) {
	tb.Helper()
	ctx := testctx.For(tb)
	defer func() {
		if recover() != nil {
			tb.Fatal("channel closed before sending a value")
		}
	}()
	select {
	case channel <- value:
	case <-ctx.Done():
		tb.Fatalf("context ended while waiting to send to channel: %v", ctx.Err())
	}
}

type attemptResult struct {
	panicVal   any
	errors     []string
	deadlocked bool
	wasFailed  bool
}

// RunImpl executes the polling loop (exported for the suite runner).
func RunImpl(parentCtx context.Context, tb testing.TB, condition func(*T), cfg config) {
	tb.Helper()
	if tb.Failed() {
		tb.Logf("await: skipping (test already failed)")
		return
	}
	if parentCtx == nil {
		tb.Fatalf("await: nil context")
		return
	}
	parentCtx = testctx.EnsureRemaining(tb, cfg.totalTimeout+postAwaitReserve)
	deadline := time.Now().Add(cfg.totalTimeout)
	if parentDeadline, hasDeadline := parentCtx.Deadline(); hasDeadline && parentDeadline.Before(deadline) {
		deadline = parentDeadline
	}
	if testDeadline, hasDeadline := testctx.GoTestDeadline(tb); hasDeadline && testDeadline.Before(deadline) {
		deadline = testDeadline
	}
	awaitCtx, awaitCancel := context.WithDeadline(parentCtx, deadline)
	defer awaitCancel()

	var lastErrors []string
	attempts := 0
	for {
		if err := awaitCtx.Err(); err != nil && time.Now().Before(deadline) {
			reportErrors(tb, lastErrors)
			tb.Fatalf("await: context canceled before condition was satisfied: %v", err)
			return
		}
		attempts++
		attemptCtx, attemptCancel := context.WithTimeout(awaitCtx, cfg.attemptTimeout)
		at := &T{tb: tb, ctx: attemptCtx}
		res := runAttempt(at, condition, attemptCancel)
		attemptErr := attemptCtx.Err()
		attemptCancel()
		if res.panicVal != nil {
			panic(res.panicVal)
		}
		if res.deadlocked {
			reportErrors(tb, lastErrors)
			tb.Fatalf("await: condition still running %v past context cancellation - does it honor t.Context()? (%d attempts)", envDuration(hardDeadlockEnvVar, defaultHardDeadlockTimeout), attempts)
			return
		}
		lastErrors = res.errors
		if tb.Failed() {
			tb.Fatalf("await: the test was marked failed directly - use the *await.T passed to the callback, not t or suite assertion methods")
			return
		}
		if err := awaitCtx.Err(); err != nil && time.Now().Before(deadline) {
			reportErrors(tb, lastErrors)
			tb.Fatalf("await: context canceled before condition was satisfied: %v", err)
			return
		}
		if !res.wasFailed {
			return
		}
		if time.Now().After(deadline) || errors.Is(attemptErr, context.DeadlineExceeded) && awaitCtx.Err() != nil {
			break
		}
		select {
		case <-awaitCtx.Done():
		case <-time.After(cfg.pollInterval):
		}
		if time.Now().After(deadline) {
			break
		}
	}
	reportErrors(tb, lastErrors)
	msg := "await: condition not satisfied within timeout"
	if cfg.timeoutMsg != "" {
		msg += ": " + cfg.timeoutMsg
	}
	tb.Fatalf("%s (%d attempts)", msg, attempts)
}

// runAttempt executes one condition attempt on its own goroutine
// so a condition ignoring its context can be abandoned after the
// hard-deadlock grace instead of hanging until go test -timeout.
func runAttempt(attempt *T, condition func(*T), attemptCancel context.CancelFunc) attemptResult {
	done := make(chan attemptResult, 1)
	go func() {
		var res attemptResult
		defer func() {
			if recovered := recover(); recovered != nil {
				if _, ok := recovered.(attemptFailed); ok {
					res.wasFailed = true
					res.errors = attempt.errors
					done <- res
					return
				}
				res.panicVal = recovered
			}
			done <- res
		}()
		condition(attempt)
		res.wasFailed = attempt.failed
		res.errors = attempt.errors
	}()
	grace := envDuration(hardDeadlockEnvVar, defaultHardDeadlockTimeout)
	select {
	case res := <-done:
		return res
	case <-time.After(grace):
		attemptCancel()
		select {
		case res := <-done:
			return res
		case <-time.After(grace):
			return attemptResult{deadlocked: true}
		}
	}
}

// ReportErrors logs the last attempt failures.
func reportErrors(tb testing.TB, lastErrors []string) {
	tb.Helper()
	if len(lastErrors) == 0 {
		return
	}
	// Only the last few failures usually matter; report all —
	// the timeout context is already lost otherwise.
	for _, e := range lastErrors {
		tb.Logf("await attempt failed: %s", e)
	}
}

// EnvDuration parses an env duration with fallback.
func envDuration(name string, fallback time.Duration) time.Duration {
	if s := os.Getenv(name); s != "" {
		if d, err := time.ParseDuration(s); err == nil && d > 0 {
			return d
		}
	}
	return fallback
}
