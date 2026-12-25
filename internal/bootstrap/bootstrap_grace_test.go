package bootstrap_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/hambosto/chronos/internal/bootstrap"
)

// BlockingService mimics Server.Run: it only returns when its
// context is cancelled.
type BlockingService struct{}

func (BlockingService) Name() string { return "blocker" }
func (BlockingService) Run(ctx context.Context) error {
	<-ctx.Done()
	return fmt.Errorf("blocker: %w", ctx.Err())
}

// TestGraceTimerArmsAtShutdown proves the grace bound starts at
// shutdown, not at boot: a healthy service running longer than
// grace must not be terminated; after cancel, Run returns
// promptly (drain within grace).
func TestGraceTimerArmsAtShutdown(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() {
		done <- bootstrap.Run(ctx, []bootstrap.Service{BlockingService{}}, 300*time.Millisecond)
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
