//go:build integration

package conformance_test

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"net"
	"sync/atomic"
	"testing"
	"time"

	sdkclient "github.com/hambosto/chronos/sdk/client"
	"github.com/hambosto/chronos/sdk/converter"
	"github.com/hambosto/chronos/sdk/worker"
	"github.com/hambosto/chronos/sdk/workflow"
)

// errRetryBoom is the retry-scenario activity failure.
var errRetryBoom = errors.New("retry boom")

// TestConformance_A01_retry proves the A01 activity retry
// policy (section 7.4, Appendix B): exact exponential backoff
// with no server jitter and silent retries (no events until
// the final outcome), exhaustion, non-retryable error types,
// next-retry-delay override, no-policy terminal failure, and
// invalid policy rejection at schedule time.
func TestConformance_A01_retry(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := listener.Addr().String()
	if err := listener.Close(); err != nil {
		t.Fatal(err)
	}
	h := NewHarness(t, addr)
	ctx := h.Context()
	server := h.Server()
	runCtx, runCancel := context.WithCancel(ctx)
	runErr := make(chan error, 1)
	go func() { runErr <- server.Run(runCtx) }()
	t.Cleanup(func() {
		runCancel()
		select {
		case err := <-runErr:
			if err != nil {
				t.Errorf("server run: %v", err)
			}
		case <-time.After(10 * time.Second):
			t.Error("server did not stop")
		}
	})
	for i := 0; i < 50; i++ {
		conn, dialErr := net.DialTimeout("tcp", addr, time.Second)
		if dialErr == nil {
			if err := conn.Close(); err != nil {
				t.Errorf("close listener probe: %v", err)
			}
			break
		}
		if i == 49 {
			t.Fatalf("server never listened on %s: %v", addr, dialErr)
		}
		time.Sleep(100 * time.Millisecond)
	}
	cl, err := sdkclient.New(&sdkclient.Options{
		Host:      addr,
		Namespace: h.Namespace(),
		APIKey:    h.Plaintext(),
		Identity:  "retry-test",
	})
	if err != nil {
		t.Fatalf("client New: %v", err)
	}
	defer func() { _ = cl.Close() }()

	var flakyCalls atomic.Int32
	flakyTimes := make(chan time.Time, 16)
	var alwaysCalls atomic.Int32
	var fatalCalls atomic.Int32
	var delayCalls atomic.Int32
	delayTimes := make(chan time.Time, 4)
	var plainCalls atomic.Int32

	w, err := worker.New(cl, "retry-queue", worker.Options{Identity: "retry-worker"})
	if err != nil {
		t.Fatalf("worker New: %v", err)
	}
	if err := w.RegisterWorkflow("RetryCharge", func(wctx workflow.Context, input any) (any, error) {
		ctx2 := workflow.WithActivityOptions(wctx, &workflow.ActivityOptions{
			StartToCloseTimeout: 30 * time.Second,
			RetryPolicy: &workflow.RetryPolicy{
				InitialInterval:    100 * time.Millisecond,
				BackoffCoefficient: 2,
				MaximumInterval:    250 * time.Millisecond,
				MaximumAttempts:    4,
			},
		})
		result, err := workflow.ExecuteActivity(ctx2, "FlakyAct", input).Get(wctx)
		if err != nil {
			return nil, err
		}
		return fmt.Sprintf("flaky:%v", result), nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := w.RegisterActivity("FlakyAct", func(_ context.Context, _ any) (any, error) {
		flakyTimes <- time.Now() // test-only stamp (DECISIONS section 60)
		if flakyCalls.Add(1) < 4 {
			return nil, errRetryBoom
		}
		return "recovered", nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := w.RegisterWorkflow("ExhaustCharge", func(wctx workflow.Context, input any) (any, error) {
		ctx2 := workflow.WithActivityOptions(wctx, &workflow.ActivityOptions{
			StartToCloseTimeout: 30 * time.Second,
			RetryPolicy: &workflow.RetryPolicy{
				InitialInterval: 50 * time.Millisecond,
				MaximumAttempts: 3,
			},
		})
		_, err := workflow.ExecuteActivity(ctx2, "AlwaysFail", input).Get(wctx)
		return nil, err
	}); err != nil {
		t.Fatal(err)
	}
	if err := w.RegisterActivity("AlwaysFail", func(_ context.Context, _ any) (any, error) {
		alwaysCalls.Add(1)
		return nil, errRetryBoom
	}); err != nil {
		t.Fatal(err)
	}
	if err := w.RegisterWorkflow("FatalCharge", func(wctx workflow.Context, input any) (any, error) {
		ctx2 := workflow.WithActivityOptions(wctx, &workflow.ActivityOptions{
			StartToCloseTimeout: 30 * time.Second,
			RetryPolicy: &workflow.RetryPolicy{
				InitialInterval:        50 * time.Millisecond,
				MaximumAttempts:        5,
				NonRetryableErrorTypes: []string{"FatalError"},
			},
		})
		_, err := workflow.ExecuteActivity(ctx2, "FatalAct", input).Get(wctx)
		return nil, err
	}); err != nil {
		t.Fatal(err)
	}
	if err := w.RegisterActivity("FatalAct", func(_ context.Context, _ any) (any, error) {
		fatalCalls.Add(1)
		return nil, workflow.NewApplicationError("nope", "FatalError", false)
	}); err != nil {
		t.Fatal(err)
	}
	if err := w.RegisterWorkflow("DelayCharge", func(wctx workflow.Context, input any) (any, error) {
		ctx2 := workflow.WithActivityOptions(wctx, &workflow.ActivityOptions{
			StartToCloseTimeout: 30 * time.Second,
			RetryPolicy: &workflow.RetryPolicy{
				InitialInterval: 50 * time.Millisecond,
				MaximumAttempts: 5,
			},
		})
		result, err := workflow.ExecuteActivity(ctx2, "DelayAct", input).Get(wctx)
		if err != nil {
			return nil, err
		}
		return fmt.Sprintf("delay:%v", result), nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := w.RegisterActivity("DelayAct", func(_ context.Context, _ any) (any, error) {
		delayTimes <- time.Now()
		if delayCalls.Add(1) == 1 {
			return nil, workflow.NewApplicationError("slow", "SlowError", false).WithNextRetryDelay(2 * time.Second)
		}
		return "eventually", nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := w.RegisterWorkflow("PlainCharge", func(wctx workflow.Context, input any) (any, error) {
		ctx2 := workflow.WithActivityOptions(wctx, &workflow.ActivityOptions{
			StartToCloseTimeout: 30 * time.Second,
		})
		_, err := workflow.ExecuteActivity(ctx2, "PlainAct", input).Get(wctx)
		return nil, err
	}); err != nil {
		t.Fatal(err)
	}
	if err := w.RegisterActivity("PlainAct", func(_ context.Context, _ any) (any, error) {
		plainCalls.Add(1)
		return nil, errRetryBoom
	}); err != nil {
		t.Fatal(err)
	}
	wDone := make(chan error, 1)
	go func() { wDone <- w.Run(ctx) }()
	t.Cleanup(func() {
		w.Stop()
		select {
		case <-wDone:
		case <-time.After(10 * time.Second):
			t.Error("worker did not stop")
		}
	})

	// Retry then succeed: silent retries, exact backoff gaps.
	flakyHandle, err := cl.ExecuteWorkflow(ctx, &sdkclient.WorkflowOptions{
		ID:           "flaky-1",
		TaskQueue:    "retry-queue",
		WorkflowType: "RetryCharge",
		Args:         []any{"in"},
		RequestID:    "flaky-req-1",
	})
	if err != nil {
		t.Fatalf("execute flaky: %v", err)
	}
	var flakyResult string
	flakyCtx, flakyCancel := context.WithTimeout(ctx, 30*time.Second)
	defer flakyCancel()
	if err := flakyHandle.Get(flakyCtx, &flakyResult); err != nil {
		t.Fatalf("flaky get: %v", err)
	}
	if flakyResult != "flaky:recovered" {
		t.Errorf("flaky result = %q, want %q", flakyResult, "flaky:recovered")
	}
	if calls := flakyCalls.Load(); calls != 4 {
		t.Errorf("flaky calls = %d, want 4", calls)
	}
	gaps := []time.Duration{}
	prev := <-flakyTimes
	for i := 0; i < 3; i++ {
		at := <-flakyTimes
		gaps = append(gaps, at.Sub(prev))
		prev = at
	}
	// Backoff: 100ms, 200ms, 250ms cap (lower bounds with slack).
	minGaps := []time.Duration{
		90 * time.Millisecond,
		180 * time.Millisecond,
		220 * time.Millisecond,
	}
	for i, minGap := range minGaps {
		if gaps[i] < minGap {
			t.Errorf("retry gap %d = %v, want >= %v", i, gaps[i], minGap)
		}
	}
	flakyHistory, err := cl.GetHistory(ctx, "flaky-1")
	if err != nil {
		t.Fatal(err)
	}
	var schedCount, startCount, completeCount, failCount int
	startAttempt := int64(-1)
	for _, event := range flakyHistory {
		switch event.Type {
		case "ActivityScheduled":
			schedCount++
		case "ActivityStarted":
			startCount++
			var attrs struct {
				Attempt int64 `json:"attempt"`
			}
			if err := json.Unmarshal(event.Data.Data, &attrs); err == nil {
				startAttempt = attrs.Attempt
			}
		case "ActivityCompleted":
			completeCount++
		case "ActivityFailed":
			failCount++
		}
	}
	if schedCount != 1 || startCount != 1 || completeCount != 1 || failCount != 0 {
		t.Errorf("flaky events sched=%d start=%d complete=%d fail=%d, want 1/1/1/0",
			schedCount, startCount, completeCount, failCount)
	}
	if startAttempt != 4 {
		t.Errorf("started attempt = %d, want 4 (final attempt only)", startAttempt)
	}

	// Exhaustion: terminal failure with recorded retry state.
	exhaustHandle, err := cl.ExecuteWorkflow(ctx, &sdkclient.WorkflowOptions{
		ID:           "exhaust-1",
		TaskQueue:    "retry-queue",
		WorkflowType: "ExhaustCharge",
		Args:         []any{"in"},
		RequestID:    "exhaust-req-1",
	})
	if err != nil {
		t.Fatalf("execute exhaust: %v", err)
	}
	var exhaustResult string
	exhaustCtx, exhaustCancel := context.WithTimeout(ctx, 30*time.Second)
	defer exhaustCancel()
	if err := exhaustHandle.Get(exhaustCtx, &exhaustResult); err == nil {
		t.Error("exhausted workflow Get returned nil error")
	}
	if calls := alwaysCalls.Load(); calls != 3 {
		t.Errorf("always-fail calls = %d, want 3 (max attempts incl first)", calls)
	}

	// Non-retryable type: one attempt, terminal immediately.
	fatalHandle, err := cl.ExecuteWorkflow(ctx, &sdkclient.WorkflowOptions{
		ID:           "fatal-1",
		TaskQueue:    "retry-queue",
		WorkflowType: "FatalCharge",
		Args:         []any{"in"},
		RequestID:    "fatal-req-1",
	})
	if err != nil {
		t.Fatalf("execute fatal: %v", err)
	}
	var fatalResult string
	fatalCtx, fatalCancel := context.WithTimeout(ctx, 30*time.Second)
	defer fatalCancel()
	if err := fatalHandle.Get(fatalCtx, &fatalResult); err == nil {
		t.Error("fatal workflow Get returned nil error")
	}
	if calls := fatalCalls.Load(); calls != 1 {
		t.Errorf("fatal calls = %d, want 1 (non-retryable)", calls)
	}

	// Next-retry-delay override beats computed backoff (50ms).
	delayHandle, err := cl.ExecuteWorkflow(ctx, &sdkclient.WorkflowOptions{
		ID:           "delay-1",
		TaskQueue:    "retry-queue",
		WorkflowType: "DelayCharge",
		Args:         []any{"in"},
		RequestID:    "delay-req-1",
	})
	if err != nil {
		t.Fatalf("execute delay: %v", err)
	}
	var delayResult string
	delayCtx, delayCancel := context.WithTimeout(ctx, 30*time.Second)
	defer delayCancel()
	if err := delayHandle.Get(delayCtx, &delayResult); err != nil {
		t.Fatalf("delay get: %v", err)
	}
	if delayResult != "delay:eventually" {
		t.Errorf("delay result = %q, want %q", delayResult, "delay:eventually")
	}
	first := <-delayTimes
	second := <-delayTimes
	if gap := second.Sub(first); gap < 1800*time.Millisecond {
		t.Errorf("override gap = %v, want >= 1.8s", gap)
	}

	// No policy: first failure is terminal.
	plainHandle, err := cl.ExecuteWorkflow(ctx, &sdkclient.WorkflowOptions{
		ID:           "plain-1",
		TaskQueue:    "retry-queue",
		WorkflowType: "PlainCharge",
		Args:         []any{"in"},
		RequestID:    "plain-req-1",
	})
	if err != nil {
		t.Fatalf("execute plain: %v", err)
	}
	var plainResult string
	plainCtx, plainCancel := context.WithTimeout(ctx, 30*time.Second)
	defer plainCancel()
	if err := plainHandle.Get(plainCtx, &plainResult); err == nil {
		t.Error("plain workflow Get returned nil error")
	}
	if calls := plainCalls.Load(); calls != 1 {
		t.Errorf("plain calls = %d, want 1 (no policy)", calls)
	}

	// Terminal retry states recorded on ActivityFailed.
	for _, tc := range []struct {
		id        string
		wantState string
	}{
		{
			"exhaust-1",
			"maximum_attempts_reached",
		},
		{
			"fatal-1",
			"non_retryable_failure",
		},
		{
			"plain-1",
			"retry_policy_not_set",
		},
	} {
		history, err := cl.GetHistory(ctx, tc.id)
		if err != nil {
			t.Fatal(err)
		}
		state := ""
		failed := 0
		for _, event := range history {
			if event.Type != "ActivityFailed" {
				continue
			}
			failed++
			var attrs struct {
				RetryState string `json:"retry_state"`
			}
			if err := json.Unmarshal(event.Data.Data, &attrs); err == nil {
				state = attrs.RetryState
			}
		}
		if failed != 1 || state != tc.wantState {
			t.Errorf("%s: failed=%d retry_state=%q, want 1/%q", tc.id, failed, state, tc.wantState)
		}
	}

	// Invalid policies rejected at schedule time (raw RPC).
	if _, err := cl.ExecuteWorkflow(ctx, &sdkclient.WorkflowOptions{
		ID:           "raw-1",
		TaskQueue:    "raw-retry-queue",
		WorkflowType: "RetryCharge",
		Args:         []any{"in"},
		RequestID:    "raw-req-1",
	}); err != nil {
		t.Fatalf("execute raw: %v", err)
	}
	wtCtx, wtCancel := context.WithTimeout(ctx, 30*time.Second)
	defer wtCancel()
	wt, err := cl.PollWorkflowTask(wtCtx, "raw-retry-queue", "raw-poller", 30*time.Second)
	if err != nil || len(wt.Token) == 0 {
		t.Fatalf("poll raw task: %v token=%d", err, len(wt.Token))
	}
	badNegative := []byte(`{"activity_id":"b1","activity_type":"FlakyAct","task_queue":"raw-retry-queue","input":"in","start_to_close_timeout_ns":30000000000,"retry_policy":{"initial_interval_ns":-5,"backoff_coefficient":2,"maximum_interval_ns":100000000000,"maximum_attempts":3},"priority":3}`)
	badCmd := sdkclient.Command{
		Kind: "ScheduleActivity",
		Result: converter.Payload{
			Metadata: map[string]string{"encoding": "json"},
			Data:     badNegative,
		},
	}
	if err := cl.CompleteWorkflowTask(ctx, wt.Token, []sdkclient.Command{badCmd}); err == nil {
		t.Error("negative initial interval accepted, want rejection")
	}
	badMaxBelowInit := []byte(`{"activity_id":"b1","activity_type":"FlakyAct","task_queue":"raw-retry-queue","input":"in","start_to_close_timeout_ns":30000000000,"retry_policy":{"initial_interval_ns":1000000000,"backoff_coefficient":2,"maximum_interval_ns":10,"maximum_attempts":3},"priority":3}`)
	badCmd.Result.Data = badMaxBelowInit
	if err := cl.CompleteWorkflowTask(ctx, wt.Token, []sdkclient.Command{badCmd}); err == nil {
		t.Error("maximum below initial accepted, want rejection")
	}
}
