package workflow_test

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/hambosto/chronos/sdk/internal/coroutine"
	"github.com/hambosto/chronos/sdk/workflow"
	"go.uber.org/goleak"
)

// TestMain verifies no goroutines leak from scheduler tests
// (section 18a.9: goleak in TestMain for goroutine packages).
func TestMain(m *testing.M) {
	goleak.VerifyTestMain(m)
}

// RunYieldWorkload runs one yield-fan-out workload and returns
// the deterministic resume order: the root coroutine fans out
// ten children that yield, proving FIFO resume order
// regardless of goroutine scheduling (section 18.2: exported
// test helper, no assigned closures).
func RunYieldWorkload(t *testing.T) []int {
	t.Helper()
	order := []int{}
	sched := workflow.NewScheduler(workflow.ExecutionInfo{WorkflowID: "w"}, time.Unix(0, 0))
	sched.Spawn(func(ctx workflow.Context) {
		for i := range 10 {
			index := i
			workflow.Go(ctx, func(c workflow.Context) {
				order = append(order, index)
				workflow.Yield(c)
				order = append(order, index+100)
			})
		}
	})
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := sched.Run(ctx); err != nil {
		t.Fatalf("run: %v", err)
	}
	return order
}

// RunTimerCase arms one timer against recorded feeding and
// returns the emitted commands, the unconsumed recorded count,
// and the Get outcome (section 18.2: exported test helper, no
// assigned closures).
func RunTimerCase(t *testing.T, recorded []workflow.RecordedTimer, d time.Duration) (cmds []workflow.Command, left int, getErr error) {
	t.Helper()
	sched := workflow.NewScheduler(workflow.ExecutionInfo{WorkflowID: "w"}, time.Unix(0, 0))
	sched.SetRecordedTimers(recorded)
	sched.Spawn(func(ctx workflow.Context) {
		getErr = workflow.NewTimer(ctx, d).Get(ctx)
	})
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := sched.RunToBoundary(ctx); err != nil {
		t.Fatalf("run: %v", err)
	}
	if sched.BoundaryReached() {
		getErr = nil // teardown artifact, not a Get outcome
	}
	return sched.Commands(), sched.UnconsumedTimers(), getErr
}

// TestSchedulerDeterministicOrder proves repeated runs of
// generated coroutine workloads produce identical order (M2.5
// Accept): spawn order + yield FIFO is fixed.
func TestSchedulerDeterministicOrder(t *testing.T) {
	t.Parallel()
	first := RunYieldWorkload(t)
	for run := range 5 {
		got := RunYieldWorkload(t)
		if len(got) != len(first) {
			t.Fatalf("run %d order length %d, want %d (%v)", run, len(got), len(first), got)
		}
		for i := range first {
			if got[i] != first[i] {
				t.Fatalf("run %d order[%d] = %d, want %d (first %v, got %v)", run, i, got[i], first[i], first, got)
			}
		}
	}
	// Deterministic interleave: each spawned child's first pass
	// and post-yield pass complete before the spawner continues
	// (spawn requeues the spawner behind the child), so the
	// order is [0 100 1 101 ... 9 109] on every run.
	for i := range 10 {
		if first[2*i] != i {
			t.Fatalf("order[%d] = %d, want %d (%v)", 2*i, first[2*i], i, first)
		}
		if first[2*i+1] != i+100 {
			t.Fatalf("order[%d] = %d, want %d (%v)", 2*i+1, first[2*i+1], i+100, first)
		}
	}
}

// TestSchedulerStress proves 10,000 coroutines run without
// deadlock under -race (M2.5 Accept).
func TestSchedulerStress(t *testing.T) {
	t.Parallel()
	const total = 10000
	sched := workflow.NewScheduler(workflow.ExecutionInfo{WorkflowID: "stress"}, time.Unix(0, 0))
	count := 0
	sched.Spawn(func(ctx workflow.Context) {
		for range total {
			workflow.Go(ctx, func(c workflow.Context) {
				count++
			})
		}
	})
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := sched.Run(ctx); err != nil {
		t.Fatalf("stress run: %v", err)
	}
	if count != total {
		t.Errorf("count = %d, want %d", count, total)
	}
}

// TestSchedulerPanicRecovery proves a coroutine panic becomes a
// task failure error and never crashes the process (M2.5).
func TestSchedulerPanicRecovery(t *testing.T) {
	t.Parallel()
	sched := workflow.NewScheduler(workflow.ExecutionInfo{WorkflowID: "panic"}, time.Unix(0, 0))
	sched.Spawn(func(ctx workflow.Context) {
		panic("boom")
	})
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	err := sched.Run(ctx)
	var panicErr *coroutine.PanicError
	if !errors.As(err, &panicErr) {
		t.Fatalf("run err = %v, want PanicError", err)
	}
	if panicErr.Value != "boom" {
		t.Errorf("panic value = %v, want boom", panicErr.Value)
	}
	// Process alive: a second scheduler runs cleanly.
	clean := workflow.NewScheduler(workflow.ExecutionInfo{WorkflowID: "clean"}, time.Unix(0, 0))
	ran := false
	clean.Spawn(func(ctx workflow.Context) { ran = true })
	if err := clean.Run(ctx); err != nil {
		t.Fatalf("clean run: %v", err)
	}
	if !ran {
		t.Error("clean scheduler did not run after panic")
	}
}

// TestSchedulerPrimitives proves futures/channels/mutex/waitgroup
// park/wake semantics deterministically (M2.5 surface).
func TestSchedulerPrimitives(t *testing.T) {
	t.Parallel()
	sched := workflow.NewScheduler(workflow.ExecutionInfo{WorkflowID: "prim"}, time.Unix(0, 0))
	channel := workflow.NewChannel[string](1)
	channel.SetWake(sched.Wake)
	wg := workflow.NewWaitGroup()
	wg.SetWake(sched.Wake)
	mu := workflow.NewMutex()
	mu.SetWake(sched.Wake)
	future, settable := workflow.NewSettableFuture[int]()
	future.SetWake(sched.Wake)
	var results []string
	sched.Spawn(func(ctx workflow.Context) {
		workflow.Go(ctx, func(c workflow.Context) {
			if err := channel.Send(c, "one"); err != nil {
				results = append(results, "send err")
				return
			}
			wg.Done()
			if err := settable.Set(42); err != nil {
				results = append(results, "set err")
			}
		})
		workflow.Go(ctx, func(c workflow.Context) {
			if err := mu.Lock(c); err != nil {
				return
			}
			results = append(results, "locked")
			mu.Unlock()
		})
		value, ok, err := channel.Receive(ctx)
		if err != nil || !ok {
			results = append(results, fmt.Sprintf("recv err %v ok %v", err, ok))
			return
		}
		results = append(results, value)
		wg.Add(1)
		workflow.Go(ctx, func(c workflow.Context) {
			got, err := future.Get(c)
			if err == nil {
				results = append(results, fmt.Sprintf("future=%d", got))
			}
			wg.Done()
		})
		if err := wg.Wait(ctx); err != nil {
			results = append(results, "wait err")
		}
	})
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := sched.Run(ctx); err != nil {
		t.Fatalf("primitives run: %v", err)
	}
	joined := fmt.Sprint(results)
	if joined == "" || results[0] != "locked" {
		t.Errorf("results = %v, want locked first", results)
	}
	foundFuture := false
	for _, entry := range results {
		if entry == "future=42" {
			foundFuture = true
		}
	}
	if !foundFuture {
		t.Errorf("results = %v, want future=42 present", results)
	}
}
