//go:build integration

package conformance_test

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"net"
	"os"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/hambosto/chronos/internal/bootstrap"
	"github.com/hambosto/chronos/internal/configuration"
	"github.com/hambosto/chronos/sdk/client"
	sdkclient "github.com/hambosto/chronos/sdk/client"
	"github.com/hambosto/chronos/sdk/converter"
	"github.com/hambosto/chronos/sdk/worker"
	"github.com/hambosto/chronos/sdk/workflow"
)

// StopTimerServer stops one running harness server and
// waits for its Run to return (timer-test lifecycle helper).
func (h *Harness) StopTimerServer(cancel context.CancelFunc, runErr chan error) {
	h.t.Helper()
	cancel()
	select {
	case err := <-runErr:
		if err != nil {
			h.t.Errorf("server run: %v", err)
		}
	case <-time.After(15 * time.Second):
		h.t.Error("server did not stop")
	}
}

// TimerClient builds one SDK client against the harness
// server (timer-test lifecycle helper).
func (h *Harness) TimerClient(addr, identity string) *sdkclient.Client {
	h.t.Helper()
	cl, err := sdkclient.New(&sdkclient.Options{
		Host:      addr,
		Namespace: h.Namespace(),
		APIKey:    h.Plaintext(),
		Identity:  identity,
	})
	if err != nil {
		h.t.Fatalf("client New: %v", err)
	}
	h.t.Cleanup(func() { _ = cl.Close() })
	return cl
}

// RunTimerWorker starts one test worker in the background
// and registers its stop with the harness cleanup.
func (h *Harness) RunTimerWorker(cl *sdkclient.Client, queue, identity string, register func(*worker.Worker) error) (*worker.Worker, chan struct{}) {
	h.t.Helper()
	w, err := worker.New(cl, queue, worker.Options{Identity: identity})
	if err != nil {
		h.t.Fatalf("worker New: %v", err)
	}
	if err := register(w); err != nil {
		h.t.Fatal(err)
	}
	done := make(chan struct{})
	go func() {
		_ = w.Run(context.Background())
		close(done)
	}()
	h.t.Cleanup(func() {
		w.Stop()
		select {
		case <-done:
		case <-time.After(10 * time.Second):
			h.t.Error("worker did not stop")
		}
	})
	return w, done
}

// TestConformance_W07_timers proves durable user timers (W07,
// section 7.5): Sleep parks on a server timer row and wakes on
// TimerFired with no worker memory held, and a canceled timer
// records TimerCanceled, never fires, and resolves its future
// with ErrCanceled.
func TestConformance_W07_timers(t *testing.T) {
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
	// Registered before workers so LIFO cleanup stops workers
	// (holding long-polls) before the server shutdown.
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
	cl := h.TimerClient(addr, "timer-test")
	h.RunTimerWorker(cl, "timer-queue", "timer-worker", func(w *worker.Worker) error {
		if err := w.RegisterWorkflow("Sleep300", func(wctx workflow.Context, _ any) (any, error) {
			if err := workflow.Sleep(wctx, 300*time.Millisecond); err != nil {
				return nil, err
			}
			return "slept", nil
		}); err != nil {
			return err
		}
		return w.RegisterWorkflow("CancelTimerWF", func(wctx workflow.Context, _ any) (any, error) {
			timer := workflow.NewTimer(wctx, 30*time.Second)
			timer.Cancel()
			if err := timer.Get(wctx); err == nil {
				return nil, fmt.Errorf("canceled timer Get returned nil error")
			} else if !errors.Is(err, workflow.ErrCanceled) {
				return nil, err
			}
			return "canceled", nil
		})
	})

	sleepHandle, err := cl.ExecuteWorkflow(ctx, &sdkclient.WorkflowOptions{
		ID:           "sleep-1",
		TaskQueue:    "timer-queue",
		WorkflowType: "Sleep300",
		Args:         []any{"in"},
		RequestID:    "sleep-req-1",
	})
	if err != nil {
		t.Fatalf("execute sleep: %v", err)
	}
	var slept string
	sleepCtx, sleepCancel := context.WithTimeout(ctx, 30*time.Second)
	defer sleepCancel()
	if err := sleepHandle.Get(sleepCtx, &slept); err != nil {
		t.Fatalf("sleep workflow: %v", err)
	}
	if slept != "slept" {
		t.Errorf("sleep result = %q, want slept", slept)
	}
	history, err := cl.GetHistory(ctx, "sleep-1")
	if err != nil {
		t.Fatal(err)
	}
	h.AssertTimerHistory(history, "sleep-1", 1, 0, int64(300*time.Millisecond))

	cancelHandle, err := cl.ExecuteWorkflow(ctx, &sdkclient.WorkflowOptions{
		ID:           "cancel-1",
		TaskQueue:    "timer-queue",
		WorkflowType: "CancelTimerWF",
		Args:         []any{"in"},
		RequestID:    "cancel-req-1",
	})
	if err != nil {
		t.Fatalf("execute cancel: %v", err)
	}
	var canceled string
	cancelCtx, cancelCancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancelCancel()
	if err := cancelHandle.Get(cancelCtx, &canceled); err != nil {
		t.Fatalf("cancel workflow: %v", err)
	}
	if canceled != "canceled" {
		t.Errorf("cancel result = %q, want canceled", canceled)
	}
	cancelHistory, err := cl.GetHistory(ctx, "cancel-1")
	if err != nil {
		t.Fatal(err)
	}
	h.AssertTimerHistory(cancelHistory, "cancel-1", 0, 1, 0)
}

// AssertTimerHistory checks dense event IDs and the expected
// TimerStarted/TimerFired/TimerCanceled counts for timer "1".
func (h *Harness) AssertTimerHistory(history []sdkclient.HistoryEvent, label string, wantFired, wantCanceled int, wantDurationNs int64) {
	h.t.Helper()
	fired, canceled := 0, 0
	for i, event := range history {
		if event.EventID != int64(i+1) {
			h.t.Errorf("%s: event %d id = %d, want dense %d", label, i, event.EventID, i+1)
		}
		switch event.Type {
		case "TimerStarted":
			var attrs struct {
				TimerID                 string `json:"timer_id"`
				StartToFireNs           int64  `json:"start_to_fire_timeout_ns"`
				WorkflowTaskCompletedID int64  `json:"workflow_task_completed_event_id"`
			}
			if err := json.Unmarshal(event.Data.Data, &attrs); err != nil {
				h.t.Fatalf("%s: TimerStarted attrs: %v", label, err)
			}
			if attrs.TimerID != "1" {
				h.t.Errorf("%s: TimerStarted timer_id = %q, want 1", label, attrs.TimerID)
			}
			if attrs.WorkflowTaskCompletedID <= 0 {
				h.t.Errorf("%s: TimerStarted workflow_task_completed_event_id = %d, want > 0", label, attrs.WorkflowTaskCompletedID)
			}
			if wantDurationNs > 0 && attrs.StartToFireNs != wantDurationNs {
				h.t.Errorf("%s: TimerStarted timeout = %d ns, want %d", label, attrs.StartToFireNs, wantDurationNs)
			}
		case "TimerFired":
			fired++
			var attrs struct {
				TimerID        string `json:"timer_id"`
				StartedEventID int64  `json:"started_event_id"`
			}
			if err := json.Unmarshal(event.Data.Data, &attrs); err != nil {
				h.t.Fatalf("%s: TimerFired attrs: %v", label, err)
			}
			if attrs.TimerID != "1" || attrs.StartedEventID <= 0 {
				h.t.Errorf("%s: TimerFired attrs = %+v, want timer 1 with started id", label, attrs)
			}
		case "TimerCanceled":
			canceled++
		}
	}
	if fired != wantFired || canceled != wantCanceled {
		h.t.Errorf("%s: fired=%d canceled=%d, want fired=%d canceled=%d", label, fired, canceled, wantFired, wantCanceled)
	}
}

// ReadTimerEvents reads stagger-* TimerStarted/TimerFired
// rows from durable history (latency-gate measurement).
func (h *Harness) ReadTimerEvents(pool *pgxpool.Pool) (map[string]time.Time, []time.Duration) {
	h.t.Helper()
	const Query = `
		SELECT workflow_id, event_type, event_time, data->>'timer_id',
		       (data->>'start_to_fire_timeout_ns')::bigint
		FROM history_events
		WHERE namespace_id = $1 AND workflow_id LIKE 'stagger-%'
		  AND event_type IN ('TimerStarted', 'TimerFired')
		ORDER BY event_id`
	rows, err := pool.Query(context.Background(), Query, h.NamespaceID())
	if err != nil {
		h.t.Fatal(err)
	}
	defer rows.Close()
	started := map[string]time.Time{}
	durations := map[string]int64{}
	firedAt := map[string]time.Time{}
	for rows.Next() {
		var workflowID, eventType, timerID string
		var eventTime time.Time
		var durNs *int64
		if err := rows.Scan(&workflowID, &eventType, &eventTime, &timerID, &durNs); err != nil {
			h.t.Fatal(err)
		}
		key := workflowID + "/" + timerID
		if eventType == "TimerStarted" {
			started[key] = eventTime
			if durNs != nil {
				durations[key] = *durNs
			}
		} else {
			firedAt[key] = eventTime
		}
	}
	var lags []time.Duration
	for key, firedTs := range firedAt {
		if startTs, ok := started[key]; ok {
			lags = append(lags, firedTs.Sub(startTs)-time.Duration(durations[key]))
		}
	}
	return started, lags
}

// TestConformance_W07_restart proves a pending user timer
// survives a full server restart (section 7.5): the row fires
// under the replacement server and the workflow completes.
func TestConformance_W07_restart(t *testing.T) {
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
	cl := h.TimerClient(addr, "timer-restart-test")
	w1, w1Done := h.RunTimerWorker(cl, "timer-restart-queue", "restart-worker-1", func(w *worker.Worker) error {
		return w.RegisterWorkflow("Sleep1500", func(wctx workflow.Context, _ any) (any, error) {
			if err := workflow.Sleep(wctx, 1500*time.Millisecond); err != nil {
				return nil, err
			}
			return "slept", nil
		})
	})
	handle, err := cl.ExecuteWorkflow(ctx, &sdkclient.WorkflowOptions{
		ID:           "sleep-restart-1",
		TaskQueue:    "timer-restart-queue",
		WorkflowType: "Sleep1500",
		Args:         []any{"in"},
		RequestID:    "sleep-restart-req-1",
	})
	if err != nil {
		t.Fatalf("execute restart sleep: %v", err)
	}
	// Wait until TimerStarted is recorded (row armed), then stop
	// the server and let the due time pass while it is down.
	startedDeadline := time.Now().Add(15 * time.Second)
	for {
		history, herr := cl.GetHistory(ctx, "sleep-restart-1")
		found := herr == nil && slices.ContainsFunc(history, func(e client.HistoryEvent) bool {
			return e.Type == "TimerStarted"
		})
		if found {
			break
		}
		if time.Now().After(startedDeadline) {
			t.Fatal("timer never started before restart")
		}
		time.Sleep(100 * time.Millisecond)
	}
	// Stop worker1 first: its long-polls would hold the HTTP
	// shutdown (A02 restart pattern).
	w1.Stop()
	select {
	case <-w1Done:
	case <-time.After(10 * time.Second):
		t.Fatal("worker1 did not stop")
	}
	h.StopTimerServer(runCancel1, runErr1)
	time.Sleep(1800 * time.Millisecond)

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
	h.RunTimerWorker(cl, "timer-restart-queue", "restart-worker-2", func(w *worker.Worker) error {
		return w.RegisterWorkflow("Sleep1500", func(wctx workflow.Context, _ any) (any, error) {
			if err := workflow.Sleep(wctx, 1500*time.Millisecond); err != nil {
				return nil, err
			}
			return "slept", nil
		})
	})

	var result string
	getCtx, getCancel := context.WithTimeout(ctx, 30*time.Second)
	defer getCancel()
	if err := handle.Get(getCtx, &result); err != nil {
		t.Fatalf("restart sleep workflow: %v", err)
	}
	if result != "slept" {
		t.Errorf("restart result = %q, want slept", result)
	}
	history, err := cl.GetHistory(ctx, "sleep-restart-1")
	if err != nil {
		t.Fatal(err)
	}
	h.AssertTimerHistory(history, "sleep-restart-1", 1, 0, int64(1500*time.Millisecond))
}

// TestConformance_W07_latency is the dedicated no-race latency
// gate (DECISIONS section 71): 10,000 timers outstanding across
// 100 executions with dues staggered over a 150s window must
// each fire within 100ms of their due time at idle (reference
// timer-latency semantics, section 7.5). It runs only under
// make timerlatency (CHRONOS_TIMER_LATENCY=1, no -race); the
// -race conformance rows assert firing correctness and restart
// survival without the latency bound. Timers are armed by raw
// poll/complete calls (test-owned tokens, clean completions):
// no worker is involved, so no outstanding task can buffer a
// fire out of the measurement. Direct DB reads measure event
// times (public GetHistory serves one 1000-event page, far
// short of this scenario).
func TestConformance_W07_latency(t *testing.T) {
	if os.Getenv("CHRONOS_TIMER_LATENCY") != "1" {
		t.Skip("latency gate runs via make timerlatency (no-race)")
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := listener.Addr().String()
	if err := listener.Close(); err != nil {
		t.Fatal(err)
	}
	h := NewHarnessWithTimeout(t, addr, 300*time.Second)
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
	cl := h.TimerClient(addr, "timer-latency-test")
	const Workflows = 100
	const TimersEach = 100
	const Step = 1500 * time.Millisecond
	for i := range Workflows {
		id := fmt.Sprintf("stagger-%d", i)
		if _, err := cl.ExecuteWorkflow(ctx, &sdkclient.WorkflowOptions{
			ID:           id,
			TaskQueue:    "timer-latency-queue",
			WorkflowType: "StaggeredTimers",
			Args:         []any{"in"},
			RequestID:    id + "-req",
		}); err != nil {
			t.Fatalf("execute %s: %v", id, err)
		}
	}
	// Arm by claiming tasks in dispatcher order (whichever
	// execution a claim returns), completing each cleanly.
	for armed := 0; armed < Workflows; armed++ {
		pollCtx, pollCancel := context.WithTimeout(ctx, 30*time.Second)
		task, err := cl.PollWorkflowTask(pollCtx, "timer-latency-queue", "latency-arm", 30*time.Second)
		pollCancel()
		if err != nil || len(task.Token) == 0 {
			t.Fatalf("poll arm task %d: %v token=%d", armed, err, len(task.Token))
		}
		commands := make([]sdkclient.Command, 0, TimersEach)
		for j := range TimersEach {
			attrs, mErr := json.Marshal(map[string]any{
				"timer_id":                 strconv.Itoa(j + 1),
				"start_to_fire_timeout_ns": int64(time.Duration(j+1) * Step),
			}, json.Deterministic(true))
			if mErr != nil {
				t.Fatal(mErr)
			}
			commands = append(commands, sdkclient.Command{
				Kind: "StartTimer",
				Result: converter.Payload{
					Metadata: map[string]string{"encoding": "json"},
					Data:     attrs,
				},
			})
		}
		if err := cl.CompleteWorkflowTask(ctx, task.Token, commands); err != nil {
			t.Fatalf("arm %s timers: %v", task.WorkflowID, err)
		}
	}
	t.Logf("all timers armed")
	pool, err := pgxpool.New(ctx, h.DSN())
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	deadline := time.Now().Add(240 * time.Second)
	for {
		_, lags := h.ReadTimerEvents(pool)
		if len(lags) == Workflows*TimersEach {
			var maxLag time.Duration
			for _, lag := range lags {
				if lag > maxLag {
					maxLag = lag
				}
				if lag < 0 {
					t.Errorf("timer lag %v < 0 (fired before due)", lag)
				}
			}
			t.Logf("max timer fire lag over %d timers: %v", len(lags), maxLag)
			if maxLag > 100*time.Millisecond {
				t.Errorf("max timer fire lag = %v, want <= 100ms", maxLag)
			}
			return
		}
		if time.Now().After(deadline) {
			var maxLag time.Duration
			for _, lag := range lags {
				maxLag = max(maxLag, lag)
			}
			t.Fatalf("only %d/%d timers fired before deadline (partial max lag %v)", len(lags), Workflows*TimersEach, maxLag)
		}
		time.Sleep(500 * time.Millisecond)
	}
}
