//go:build integration

package conformance_test

import (
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"net"
	"slices"
	"testing"
	"time"

	"github.com/hambosto/chronos/internal/bootstrap"
	"github.com/hambosto/chronos/internal/configuration"
	sdkclient "github.com/hambosto/chronos/sdk/client"
	"github.com/hambosto/chronos/sdk/worker"
	"github.com/hambosto/chronos/sdk/workflow"
)

// TestConformance_A02_timer_restart proves due activity timers
// survive a full server restart (section 7.5): a
// schedule-to-start row armed before the stop fires after the
// new server boots on the same database.
func TestConformance_A02_timer_restart(t *testing.T) {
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
	cl, err := sdkclient.New(sdkclient.Options{
		Host:      addr,
		Namespace: h.Namespace(),
		APIKey:    h.Plaintext(),
		Identity:  "restart-test",
	})
	if err != nil {
		t.Fatalf("client New: %v", err)
	}
	defer func() { _ = cl.Close() }()
	w1, err := worker.New(cl, "restart-queue", worker.Options{Identity: "restart-worker-1"})
	if err != nil {
		t.Fatalf("worker1 New: %v", err)
	}
	if err := w1.RegisterWorkflow("RestartCharge", func(wctx workflow.Context, input any) (any, error) {
		ctx2 := workflow.WithActivityOptions(wctx, &workflow.ActivityOptions{
			ScheduleToStartTimeout: 600 * time.Millisecond,
			StartToCloseTimeout:    30 * time.Second,
		})
		_, err := workflow.ExecuteActivity(ctx2, "NeverDispatched2", input).Get(wctx)
		return nil, err
	}); err != nil {
		t.Fatal(err)
	}
	w1Done := make(chan error, 1)
	go func() { w1Done <- w1.Run(ctx) }()
	if _, err := cl.ExecuteWorkflow(ctx, &sdkclient.WorkflowOptions{
		ID:           "restart-1",
		TaskQueue:    "restart-queue",
		WorkflowType: "RestartCharge",
		Args:         []any{"in"},
		RequestID:    "restart-req-1",
	}); err != nil {
		t.Fatalf("execute restart: %v", err)
	}
	// Wait until the activity is scheduled (STS row armed).
	scheduledDeadline := time.Now().Add(15 * time.Second)
	for {
		history, herr := cl.GetHistory(ctx, "restart-1")
		found := herr == nil && slices.ContainsFunc(history, func(e sdkclient.HistoryEvent) bool {
			return e.Type == "ActivityScheduled"
		})
		if found {
			break
		}
		if time.Now().After(scheduledDeadline) {
			t.Fatal("activity never scheduled before restart")
		}
		time.Sleep(100 * time.Millisecond)
	}
	// Stop the worker first (its long-polls would hold the HTTP
	// shutdown), then the whole server with the STS timer
	// pending; let the fire time pass while down, then boot a
	// fresh server on the same database and address.
	w1.Stop()
	select {
	case <-w1Done:
	case <-time.After(10 * time.Second):
		t.Fatal("worker1 did not stop")
	}
	runCancel1()
	select {
	case <-runErr1:
	case <-time.After(15 * time.Second):
		t.Fatal("server1 did not stop")
	}
	time.Sleep(900 * time.Millisecond)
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
	t.Cleanup(func() {
		runCancel2()
		select {
		case <-runErr2:
		case <-time.After(10 * time.Second):
			t.Error("server2 did not stop")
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
			t.Fatalf("server2 never listened on %s: %v", addr, dialErr)
		}
		time.Sleep(100 * time.Millisecond)
	}
	w2, err := worker.New(cl, "restart-queue", worker.Options{Identity: "restart-worker-2"})
	if err != nil {
		t.Fatalf("worker2 New: %v", err)
	}
	if err := w2.RegisterWorkflow("RestartCharge", func(wctx workflow.Context, input any) (any, error) {
		ctx2 := workflow.WithActivityOptions(wctx, &workflow.ActivityOptions{
			ScheduleToStartTimeout: 600 * time.Millisecond,
			StartToCloseTimeout:    30 * time.Second,
		})
		_, err := workflow.ExecuteActivity(ctx2, "NeverDispatched2", input).Get(wctx)
		return nil, err
	}); err != nil {
		t.Fatal(err)
	}
	w2Done := make(chan error, 1)
	go func() { w2Done <- w2.Run(ctx) }()
	t.Cleanup(func() {
		w2.Stop()
		select {
		case <-w2Done:
		case <-time.After(10 * time.Second):
			t.Error("worker2 did not stop")
		}
	})
	// The overdue STS timer fires under server2: history gains
	// ActivityTimedOut without any dispatch.
	deadline := time.Now().Add(30 * time.Second)
	for {
		history, herr := cl.GetHistory(ctx, "restart-1")
		if herr == nil {
			for _, event := range history {
				if event.Type != "ActivityTimedOut" {
					continue
				}
				var attrs struct {
					Failure jsontext.Value `json:"failure"`
				}
				if err := json.Unmarshal(event.Data.Data, &attrs); err != nil {
					t.Fatal(err)
				}
				var failure struct {
					Kind string `json:"kind"`
				}
				if err := json.Unmarshal(attrs.Failure, &failure); err != nil {
					t.Fatal(err)
				}
				if failure.Kind != "SCHEDULE_TO_START" {
					t.Errorf("restart timeout kind = %q, want SCHEDULE_TO_START", failure.Kind)
				}
				return
			}
		}
		if time.Now().After(deadline) {
			t.Fatal("overdue timer never fired after restart")
		}
		time.Sleep(200 * time.Millisecond)
	}
}
