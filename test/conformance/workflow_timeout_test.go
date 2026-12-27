//go:build integration

package conformance_test

import (
	"context"
	"encoding/json/v2"
	"net"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/hambosto/chronos/internal/bootstrap"
	"github.com/hambosto/chronos/internal/configuration"
	"github.com/hambosto/chronos/sdk/client"
	sdkclient "github.com/hambosto/chronos/sdk/client"
	"github.com/hambosto/chronos/sdk/worker"
	"github.com/hambosto/chronos/sdk/workflow"
)

// TestConformance_W13_timeouts proves workflow-level timeouts
// (W13 timeouts, DECISIONS section 70(4)): execution timeout
// closes the chain with ExecutionTimedOut, run timeout
// defaults to the execution timeout, workflow-task timeout
// defaults to 10s with a 120s maximum and records
// WorkflowTaskTimedOut (client-recorded and worker-recorded
// on deadline), and timeout rows survive a server restart.
func TestConformance_W13_timeouts(t *testing.T) {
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
	runCtx, runCancel := context.WithCancel(ctx)
	runErr := make(chan error, 1)
	go func() { runErr <- h.Server().Run(runCtx) }()
	t.Cleanup(func() { h.StopTimerServer(runCancel, runErr) })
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
	cl := h.TimerClient(addr, "w13-test")
	h.RunTimerWorker(cl, "w13-queue", "w13-worker", func(w *worker.Worker) error {
		if err := w.RegisterWorkflow("BlockLong", func(wctx workflow.Context, _ any) (any, error) {
			if err := workflow.Sleep(wctx, 30*time.Second); err != nil {
				return nil, err
			}
			return "slept", nil
		}); err != nil {
			return err
		}
		if err := w.RegisterWorkflow("BusyYield", func(wctx workflow.Context, _ any) (any, error) {
			// Finite cooperative spin: exceeds the 1s task
			// timeout, then drains on scheduler teardown.
			for range 2_000_000 {
				workflow.Yield(wctx)
			}
			return "done", nil
		}); err != nil {
			return err
		}
		return w.RegisterWorkflow("Quick", func(wctx workflow.Context, _ any) (any, error) {
			return "quick-done", nil
		})
	})

	// Execution timeout: chain closes with ExecutionTimedOut.
	execHandle, err := cl.ExecuteWorkflow(ctx, &sdkclient.WorkflowOptions{
		ID:               "exec-to-1",
		TaskQueue:        "w13-queue",
		WorkflowType:     "BlockLong",
		Args:             []any{"in"},
		RequestID:        "exec-to-req-1",
		ExecutionTimeout: time.Second,
	})
	if err != nil {
		t.Fatalf("execute exec-to: %v", err)
	}
	var execResult string
	execCtx, execCancel := context.WithTimeout(ctx, 30*time.Second)
	defer execCancel()
	if err := execHandle.Get(execCtx, &execResult); err == nil {
		t.Error("execution-timeout workflow Get returned nil error")
	}
	h.AssertExecutionTimedOut(cl, ctx, "exec-to-1", "EXECUTION")
	if desc, derr := cl.DescribeWorkflow(ctx, "exec-to-1"); derr != nil || desc.Status != "timed_out" {
		t.Errorf("exec-to describe = %v (%v), want timed_out", desc.Status, derr)
	}

	// Run timeout only.
	runHandle, err := cl.ExecuteWorkflow(ctx, &sdkclient.WorkflowOptions{
		ID:           "run-to-1",
		TaskQueue:    "w13-queue",
		WorkflowType: "BlockLong",
		Args:         []any{"in"},
		RequestID:    "run-to-req-1",
		RunTimeout:   time.Second,
	})
	if err != nil {
		t.Fatalf("execute run-to: %v", err)
	}
	var runResult string
	runCtx2, runCancel2 := context.WithTimeout(ctx, 30*time.Second)
	defer runCancel2()
	if err := runHandle.Get(runCtx2, &runResult); err == nil {
		t.Error("run-timeout workflow Get returned nil error")
	}
	h.AssertExecutionTimedOut(cl, ctx, "run-to-1", "RUN")

	// Run timeout defaults to the execution timeout (stored
	// row; both timers due together, execution row first).
	if _, err := cl.ExecuteWorkflow(ctx, &sdkclient.WorkflowOptions{
		ID:               "default-to-1",
		TaskQueue:        "w13-queue",
		WorkflowType:     "BlockLong",
		Args:             []any{"in"},
		RequestID:        "default-to-req-1",
		ExecutionTimeout: 2 * time.Second,
	}); err != nil {
		t.Fatalf("execute default-to: %v", err)
	}
	pool, err := pgxpool.New(ctx, h.DSN())
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	var storedRunTimeout, storedExecTimeout *int32
	if err := pool.QueryRow(ctx, `
		SELECT run_timeout_s, execution_timeout_s FROM executions
		WHERE namespace_id = $1 AND workflow_id = 'default-to-1'`, h.NamespaceID(),
	).Scan(&storedRunTimeout, &storedExecTimeout); err != nil {
		t.Fatal(err)
	}
	if storedExecTimeout == nil || *storedExecTimeout != 2 || storedRunTimeout == nil || *storedRunTimeout != 2 {
		t.Errorf("stored timeouts exec=%v run=%v, want both 2 (run defaults to execution)", storedExecTimeout, storedRunTimeout)
	}
	h.AssertExecutionTimedOut(cl, ctx, "default-to-1", "EXECUTION")

	// Validation: task timeout above the 120s maximum and
	// negative execution timeout are rejected at start.
	if _, err := cl.ExecuteWorkflow(ctx, &sdkclient.WorkflowOptions{
		ID:           "bad-task-to",
		TaskQueue:    "w13-queue",
		WorkflowType: "Quick",
		Args:         []any{"in"},
		RequestID:    "bad-task-to-req",
		TaskTimeout:  121 * time.Second,
	}); err == nil {
		t.Error("start with 121s task timeout accepted, want rejection")
	}
	if _, err := cl.ExecuteWorkflow(ctx, &sdkclient.WorkflowOptions{
		ID:               "bad-exec-to",
		TaskQueue:        "w13-queue",
		WorkflowType:     "Quick",
		Args:             []any{"in"},
		RequestID:        "bad-exec-to-req",
		ExecutionTimeout: -time.Second,
	}); err == nil {
		t.Error("start with negative execution timeout accepted, want rejection")
	}

	// Client-recorded workflow-task timeout: raw poll, record
	// the timeout, attempt increments, worker completes the
	// rescheduled task. Zero task timeout defaults to 10s.
	if _, err := cl.ExecuteWorkflow(ctx, &sdkclient.WorkflowOptions{
		ID:           "task-to-1",
		TaskQueue:    "raw-w13-queue",
		WorkflowType: "Quick",
		Args:         []any{"in"},
		RequestID:    "task-to-req-1",
	}); err != nil {
		t.Fatalf("execute task-to: %v", err)
	}
	pollCtx, pollCancel := context.WithTimeout(ctx, 30*time.Second)
	first, err := cl.PollWorkflowTask(pollCtx, "raw-w13-queue", "raw-poller", 30*time.Second)
	pollCancel()
	if err != nil || len(first.Token) == 0 {
		t.Fatalf("poll task-to task: %v token=%d", err, len(first.Token))
	}
	if first.TaskTimeout != 10*time.Second {
		t.Errorf("default task timeout = %v, want 10s", first.TaskTimeout)
	}
	if first.Attempt != 1 {
		t.Errorf("first claim attempt = %d, want 1", first.Attempt)
	}
	if err := cl.TimeoutWorkflowTask(ctx, first.Token); err != nil {
		t.Fatalf("record task timeout: %v", err)
	}
	taskHistory, err := cl.GetHistory(ctx, "task-to-1")
	if err != nil {
		t.Fatal(err)
	}
	taskTimedOut := 0
	for _, event := range taskHistory {
		if event.Type != "WorkflowTaskTimedOut" {
			continue
		}
		taskTimedOut++
		var attrs struct {
			ScheduledEventID int64  `json:"scheduled_event_id"`
			StartedEventID   int64  `json:"started_event_id"`
			TimeoutType      string `json:"timeout_type"`
		}
		if err := json.Unmarshal(event.Data.Data, &attrs); err != nil {
			t.Fatalf("WorkflowTaskTimedOut attrs: %v", err)
		}
		if attrs.TimeoutType != "START_TO_CLOSE" {
			t.Errorf("WorkflowTaskTimedOut timeout_type = %q, want START_TO_CLOSE", attrs.TimeoutType)
		}
		if attrs.ScheduledEventID != first.ScheduledEventID || attrs.StartedEventID != first.StartedEventID {
			t.Errorf("WorkflowTaskTimedOut ids = %d/%d, want %d/%d", attrs.ScheduledEventID, attrs.StartedEventID, first.ScheduledEventID, first.StartedEventID)
		}
	}
	if taskTimedOut != 1 {
		t.Errorf("WorkflowTaskTimedOut count = %d, want 1", taskTimedOut)
	}
	pollCtx2, pollCancel2 := context.WithTimeout(ctx, 30*time.Second)
	second, err := cl.PollWorkflowTask(pollCtx2, "raw-w13-queue", "raw-poller", 30*time.Second)
	pollCancel2()
	if err != nil || len(second.Token) == 0 {
		t.Fatalf("poll task-to attempt 2: %v token=%d", err, len(second.Token))
	}
	if second.Attempt != 2 {
		t.Errorf("second claim attempt = %d, want 2", second.Attempt)
	}
	resultPayload, err := cl.Converter().ToPayload("quick-done")
	if err != nil {
		t.Fatalf("encode quick result: %v", err)
	}
	if err := cl.CompleteWorkflowTask(ctx, second.Token, []sdkclient.Command{{
		Kind:   "CompleteWorkflow",
		Result: resultPayload,
	}}); err != nil {
		t.Fatalf("complete task-to attempt 2: %v", err)
	}

	// Worker-recorded task timeout: a workflow that never
	// reaches a task boundary blows the 1s task timeout and
	// the worker records WorkflowTaskTimedOut itself.
	if _, err := cl.ExecuteWorkflow(ctx, &sdkclient.WorkflowOptions{
		ID:           "busy-1",
		TaskQueue:    "w13-queue",
		WorkflowType: "BusyYield",
		Args:         []any{"in"},
		RequestID:    "busy-req-1",
		TaskTimeout:  time.Second,
	}); err != nil {
		t.Fatalf("execute busy: %v", err)
	}
	busyDeadline := time.Now().Add(20 * time.Second)
	for {
		busyHistory, herr := cl.GetHistory(ctx, "busy-1")
		found := herr == nil && slices.ContainsFunc(busyHistory, func(e client.HistoryEvent) bool {
			return e.Type == "WorkflowTaskTimedOut"
		})
		if found {
			break
		}
		if time.Now().After(busyDeadline) {
			t.Fatal("worker never recorded WorkflowTaskTimedOut for busy workflow")
		}
		time.Sleep(200 * time.Millisecond)
	}

	// Server-recorded workflow-task timeout: raw-poll a 1s task
	// timeout workflow, abandon the claim (worker killed), and
	// assert the server-side timer emits WorkflowTaskTimedOut
	// and reschedules at attempt 2 with no worker involved
	// (upstream WorkflowTaskTimeoutTask START_TO_CLOSE).
	if _, err := cl.ExecuteWorkflow(ctx, &sdkclient.WorkflowOptions{
		ID:           "srv-task-to-1",
		TaskQueue:    "raw-srv-w13-queue",
		WorkflowType: "Quick",
		Args:         []any{"in"},
		RequestID:    "srv-task-to-req-1",
		TaskTimeout:  time.Second,
	}); err != nil {
		t.Fatalf("execute srv-task-to: %v", err)
	}
	srvPollCtx, srvPollCancel := context.WithTimeout(ctx, 30*time.Second)
	srvFirst, err := cl.PollWorkflowTask(srvPollCtx, "raw-srv-w13-queue", "raw-poller", 30*time.Second)
	srvPollCancel()
	if err != nil || len(srvFirst.Token) == 0 {
		t.Fatalf("poll srv-task-to task: %v token=%d", err, len(srvFirst.Token))
	}
	srvDeadline := time.Now().Add(20 * time.Second)
	srvTimedOut := false
	for {
		srvHistory, herr := cl.GetHistory(ctx, "srv-task-to-1")
		if herr == nil && slices.ContainsFunc(srvHistory, func(e client.HistoryEvent) bool {
			return e.Type == "WorkflowTaskTimedOut"
		}) {
			srvTimedOut = true
			break
		}
		if time.Now().After(srvDeadline) {
			t.Fatal("server never recorded WorkflowTaskTimedOut for abandoned claim")
		}
		time.Sleep(200 * time.Millisecond)
	}
	if !srvTimedOut {
		t.Fatal("server-side WorkflowTaskTimedOut missing")
	}
	srvPollCtx2, srvPollCancel2 := context.WithTimeout(ctx, 30*time.Second)
	srvSecond, err := cl.PollWorkflowTask(srvPollCtx2, "raw-srv-w13-queue", "raw-poller", 30*time.Second)
	srvPollCancel2()
	if err != nil || len(srvSecond.Token) == 0 {
		t.Fatalf("poll srv-task-to attempt 2: %v token=%d", err, len(srvSecond.Token))
	}
	if srvSecond.Attempt != 2 {
		t.Errorf("server-timed-out claim attempt = %d, want 2", srvSecond.Attempt)
	}
}

// recoveryW13 is the restart-recovery half (kept separate so
// its server stop/start does not disturb the rows above).
func TestConformance_W13_timeouts_restart(t *testing.T) {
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
	runCtx1, runCancel1 := context.WithCancel(ctx)
	runErr1 := make(chan error, 1)
	go func() { runErr1 <- h.Server().Run(runCtx1) }()
	for i := 0; i < 50; i++ {
		conn, dialErr := net.DialTimeout("tcp", addr, time.Second)
		if dialErr == nil {
			if err := conn.Close(); err != nil {
				t.Errorf("close listener probe: %v", err)
			}
			break
		}
		if i == 49 {
			t.Fatalf("server1 never listened on %s: %v", addr, dialErr)
		}
		time.Sleep(100 * time.Millisecond)
	}
	cl := h.TimerClient(addr, "w13-restart-test")
	if _, err := cl.ExecuteWorkflow(ctx, &sdkclient.WorkflowOptions{
		ID:               "restart-to-1",
		TaskQueue:        "w13-restart-queue",
		WorkflowType:     "BlockLong",
		Args:             []any{"in"},
		RequestID:        "restart-to-req-1",
		ExecutionTimeout: 3 * time.Second,
	}); err != nil {
		t.Fatalf("execute restart-to: %v", err)
	}
	// Stop the server before the due time; let it pass while
	// down; the replacement server fires the overdue row.
	h.StopTimerServer(runCancel1, runErr1)
	time.Sleep(3500 * time.Millisecond)
	cfg, err := configuration.Load(configuration.Options{Overrides: map[string]any{
		"persistence.dsn": h.DSN(),
		"server.addr":     addr,
		"logging.level":   "error",
	}})
	if err != nil {
		t.Fatal(err)
	}
	server2, err := bootstrap.NewServer(ctx, &cfg)
	if err != nil {
		t.Fatalf("server2 New: %v", err)
	}
	runCtx2, runCancel2 := context.WithCancel(ctx)
	runErr2 := make(chan error, 1)
	go func() { runErr2 <- server2.Run(runCtx2) }()
	t.Cleanup(func() { h.StopTimerServer(runCancel2, runErr2) })
	for i := 0; i < 50; i++ {
		conn, dialErr := net.DialTimeout("tcp", addr, time.Second)
		if dialErr == nil {
			if err := conn.Close(); err != nil {
				t.Errorf("close listener probe: %v", err)
			}
			break
		}
		if i == 49 {
			t.Fatalf("server2 never listened on %s: %v", addr, dialErr)
		}
		time.Sleep(100 * time.Millisecond)
	}
	h.AssertExecutionTimedOut(cl, ctx, "restart-to-1", "EXECUTION")
}

// AssertExecutionTimedOut polls history until the workflow's
// ExecutionTimedOut event matches the expected timeout type.
func (h *Harness) AssertExecutionTimedOut(cl *sdkclient.Client, ctx context.Context, workflowID, wantType string) {
	t := h.t
	t.Helper()
	deadline := time.Now().Add(30 * time.Second)
	for {
		history, err := cl.GetHistory(ctx, workflowID)
		if err == nil {
			for _, event := range history {
				if event.Type != "ExecutionTimedOut" {
					continue
				}
				var attrs struct {
					TimeoutType string  `json:"timeout_type"`
					RetryState  string  `json:"retry_state"`
					NewRunID    *string `json:"new_run_id"`
				}
				if err := json.Unmarshal(event.Data.Data, &attrs); err != nil {
					t.Fatalf("%s ExecutionTimedOut attrs: %v", workflowID, err)
				}
				if attrs.TimeoutType != wantType {
					t.Errorf("%s timeout_type = %q, want %s", workflowID, attrs.TimeoutType, wantType)
				}
				if attrs.RetryState != "timeout" {
					t.Errorf("%s retry_state = %q, want timeout", workflowID, attrs.RetryState)
				}
				if attrs.NewRunID != nil {
					t.Errorf("%s new_run_id = %v, want null until M6.5", workflowID, *attrs.NewRunID)
				}
				return
			}
		}
		if time.Now().After(deadline) {
			t.Fatalf("%s never recorded ExecutionTimedOut", workflowID)
		}
		time.Sleep(200 * time.Millisecond)
	}
}
