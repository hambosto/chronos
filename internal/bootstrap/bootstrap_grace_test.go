package bootstrap_test

import (
	"context"
	"testing"
	"time"

	"github.com/hambosto/chronos/internal/bootstrap"
)

// blockingService mimics Server.Run: it only returns when its
// context is cancelled.
type blockingService struct{}

func (blockingService) Name() string { return "blocker" }
func (blockingService) Run(ctx context.Context) error {
	<-ctx.Done()
	return ctx.Err()
}

// TestGraceTimerArmsAtShutdown proves the grace bound starts at
// shutdown, not at boot: a healthy service running longer than
// grace must not be terminated; after cancel, Run returns
// promptly (drain within grace).
func TestGraceTimerArmsAtShutdown(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		done <- bootstrap.Run(ctx, []bootstrap.Service{blockingService{}}, 300*time.Millisecond)
	}()
	select {
	case err := <-done:
		t.Fatalf("Run returned early after grace (300ms) with healthy service: %v", err)
	case <-time.After(900 * time.Millisecond):
	}
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("post-cancel Run: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Run did not return after cancel")
	}
}
