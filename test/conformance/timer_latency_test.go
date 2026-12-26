//go:build integration

package conformance_test

import (
	"context"
	"encoding/json/v2"
	"fmt"
	"net"
	"os"
	"strconv"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	sdkclient "github.com/hambosto/chronos/sdk/client"
	"github.com/hambosto/chronos/sdk/converter"
)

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
