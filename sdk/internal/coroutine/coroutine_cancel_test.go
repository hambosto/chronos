package coroutine_test

import (
	"context"
	"testing"
	"time"

	"github.com/hambosto/chronos/sdk/internal/coroutine"
	"go.uber.org/goleak"
)

// TestMain verifies no goroutines leak (section 18a.9).
func TestMain(m *testing.M) {
	goleak.VerifyTestMain(m)
}

// TestCancelJoinsCoroutines proves ctx cancellation joins
// coroutines before Run returns: a cooperative parked coroutine
// must have exited (its post-park code must not run) when Run
// returns, and no writes to captured variables may race.
func TestCancelJoinsCoroutines(t *testing.T) {
	t.Parallel()
	sched := coroutine.New()
	parked := make(chan struct{}, 1)
	continued := false
	sched.Spawn(func(ctx coroutine.Scope) {
		// Signal "about to park" via a side channel the test
		// reads, then park (no sleeps, section 18.6).
		select {
		case parked <- struct{}{}:
		default:
		}
		if err := ctx.Park(); err != nil {
			return // teardown: disciplined workflow code exits here
		}
		continued = true // must never run after cancel-teardown
	})
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- sched.Run(ctx) }()
	<-parked
	cancel()
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("Run returned nil error after cancel")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Run did not return after cancel")
	}
	if continued {
		t.Fatal("coroutine continued past teardown (join missing)")
	}
}
