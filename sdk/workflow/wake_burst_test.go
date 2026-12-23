package workflow_test

import (
	"context"
	"testing"
	"time"

	"github.com/hambosto/chronos/sdk/workflow"
)

// TestWakeBurstNotDropped proves resolving more parked futures
// than the old wake buffer (64) in one burst loses no wakes:
// all 80 waiters complete.
func TestWakeBurstNotDropped(t *testing.T) {
	t.Parallel()
	const waiters = 80
	sched := workflow.NewScheduler(workflow.ExecutionInfo{WorkflowID: "burst"}, time.Unix(0, 0))
	var settabbles []*workflow.SettableFuture[int]
	var futures []*workflow.Future[int]
	for range waiters {
		f, s := workflow.NewSettableFuture[int]()
		futures = append(futures, f)
		settabbles = append(settabbles, s)
		f.SetWake(sched.Wake)
	}
	got := 0
	sched.Spawn(func(ctx workflow.Context) {
		for i := range waiters {
			workflow.Go(ctx, func(c workflow.Context) {
				if _, err := futures[i].Get(c); err == nil {
					got++
				}
			})
		}
		workflow.Go(ctx, func(c workflow.Context) {
			for _, s := range settabbles {
				if err := s.Set(1); err != nil {
					return
				}
			}
		})
	})
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if err := sched.Run(ctx); err != nil {
		t.Fatalf("run (lost wakes?): %v; got=%d/%d", err, got, waiters)
	}
	if got != waiters {
		t.Fatalf("got %d/%d results", got, waiters)
	}
}
