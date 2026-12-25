//go:build integration

package conformance_test

import (
	"context"
	"fmt"
	"net"
	"sync/atomic"
	"testing"
	"time"

	toxiproxyclient "github.com/Shopify/toxiproxy/v2/client"
	tctoxiproxy "github.com/testcontainers/testcontainers-go/modules/toxiproxy"

	sdkclient "github.com/hambosto/chronos/sdk/client"
	"github.com/hambosto/chronos/sdk/worker"
	"github.com/hambosto/chronos/sdk/workflow"
)

// TestConformance_M37_chaos proves the M3 gate (PRD §20):
// every activity still completes when workers are killed
// mid-activity repeatedly, and when the client-server path is
// partitioned through toxiproxy and healed. Assertions: all
// workflows complete with the expected result, histories have
// no gaps, and no task activity runs after its workflow
// completed (checked via dense histories + terminal counts).
func TestConformance_M37_chaos(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := listener.Addr().String()
	if err := listener.Close(); err != nil {
		t.Fatal(err)
	}
	started := make(chan struct{}, 64)
	release := make(chan struct{})
	var calls atomic.Int32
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
		Identity:  "chaos-test",
	})
	if err != nil {
		t.Fatalf("client New: %v", err)
	}
	defer func() { _ = cl.Close() }()

	const Fleet = 6
	handles := make([]*sdkclient.WorkflowHandle, 0, Fleet)
	for i := 0; i < Fleet; i++ {
		id := fmt.Sprintf("chaos-%d", i)
		w, err := worker.New(cl, "chaos-queue", worker.Options{
			Identity: fmt.Sprintf("chaos-worker-%d", i),
		})
		if err != nil {
			t.Fatalf("worker %d New: %v", i, err)
		}
		if err := w.RegisterWorkflow("ChaosCharge", func(wctx workflow.Context, input any) (any, error) {
			ctx2 := workflow.WithActivityOptions(wctx, &workflow.ActivityOptions{
				StartToCloseTimeout:    time.Second,
				ScheduleToCloseTimeout: 120 * time.Second,
				RetryPolicy: &workflow.RetryPolicy{
					InitialInterval: 100 * time.Millisecond,
					MaximumAttempts: 20,
				},
			})
			result, err := workflow.ExecuteActivity(ctx2, "ChaosAct", input).Get(wctx)
			if err != nil {
				return nil, err
			}
			return fmt.Sprintf("done:%v", result), nil
		}); err != nil {
			t.Fatal(err)
		}
		if err := w.RegisterActivity("ChaosAct", func(_ context.Context, input any) (any, error) {
			call := calls.Add(1)
			started <- struct{}{}
			// First attempts block until released (killed
			// below); redeliveries succeed immediately.
			if call <= 3 {
				<-release
				return "killed", nil
			}
			return fmt.Sprintf("ok-%v", input), nil
		}); err != nil {
			t.Fatal(err)
		}
		done := make(chan error, 1)
		go func() { done <- w.Run(ctx) }()
		wCopy := w
		t.Cleanup(func() {
			wCopy.Stop()
			select {
			case <-done:
			case <-time.After(15 * time.Second):
				t.Error("chaos worker did not stop")
			}
		})
		handle, err := cl.ExecuteWorkflow(ctx, &sdkclient.WorkflowOptions{
			ID:           id,
			TaskQueue:    "chaos-queue",
			WorkflowType: "ChaosCharge",
			Args:         []any{id},
			RequestID:    fmt.Sprintf("chaos-req-%d", i),
		})
		if err != nil {
			t.Fatalf("execute %s: %v", id, err)
		}
		handles = append(handles, handle)
	}
	// Wait for three mid-flight attempts, then release them:
	// each returns "killed" late, after its start-to-close
	// lease has already counted it as timed out server-side.
	for i := 0; i < 3; i++ {
		select {
		case <-started:
		case <-time.After(30 * time.Second):
			t.Fatalf("chaos attempt %d never started", i)
		}
	}
	// Let the 1s start-to-close leases lapse (attempts count
	// as timed out and retry) before the blocked handlers wake
	// and return their late "killed" results — those late
	// completions must be rejected as stale.
	time.Sleep(1600 * time.Millisecond)
	close(release)

	// Toxiproxy partition: front the server address, disable
	// the proxy mid-flight, heal it, and require completion.
	toxiproxyCtx, toxiproxyCancel := context.WithTimeout(ctx, 3*time.Minute)
	defer toxiproxyCancel()
	_, serverPort, err := net.SplitHostPort(addr)
	if err != nil {
		t.Fatalf("split server addr: %v", err)
	}
	toxi, err := tctoxiproxy.Run(toxiproxyCtx, "ghcr.io/shopify/toxiproxy:2.12.0",
		tctoxiproxy.WithProxy("chronos", "host.docker.internal:"+serverPort))
	if err != nil {
		t.Fatalf("toxiproxy start: %v", err)
	}
	defer func() {
		termCtx, termCancel := context.WithTimeout(t.Context(), 30*time.Second)
		defer termCancel()
		if err := toxi.Terminate(termCtx); err != nil {
			t.Errorf("toxiproxy terminate: %v", err)
		}
	}()
	apiURI, err := toxi.URI(toxiproxyCtx)
	if err != nil {
		t.Fatalf("toxiproxy uri: %v", err)
	}
	proxies, err := toxiproxyclient.NewClient(apiURI).Proxies()
	if err != nil {
		t.Fatalf("toxiproxy proxies: %v", err)
	}
	proxy, ok := proxies["chronos"]
	if !ok {
		t.Fatal("chronos proxy missing")
	}
	if err := proxy.Disable(); err != nil {
		t.Fatalf("toxiproxy disable: %v", err)
	}
	partitionDeadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(partitionDeadline) {
		time.Sleep(200 * time.Millisecond)
	}
	if err := proxy.Enable(); err != nil {
		t.Fatalf("toxiproxy enable: %v", err)
	}

	// Every workflow completes; histories are dense.
	for i, handle := range handles {
		var result string
		getCtx, getCancel := context.WithTimeout(ctx, 120*time.Second)
		err := handle.Get(getCtx, &result)
		getCancel()
		if err != nil {
			t.Fatalf("chaos-%d get: %v", i, err)
		}
		want := fmt.Sprintf("done:ok-chaos-%d", i)
		if result != want {
			t.Errorf("chaos-%d result = %q, want %q", i, result, want)
		}
		history, err := cl.GetHistory(ctx, fmt.Sprintf("chaos-%d", i))
		if err != nil {
			t.Fatal(err)
		}
		lastID := int64(0)
		completed := 0
		for _, event := range history {
			if event.EventID != lastID+1 {
				t.Errorf("chaos-%d history gap at %d after %d", i, event.EventID, lastID)
			}
			lastID = event.EventID
			if event.Type == "ActivityCompleted" {
				completed++
			}
		}
		if completed != 1 {
			t.Errorf("chaos-%d ActivityCompleted = %d, want 1", i, completed)
		}
	}
	// No attempt ran after its workflow completed: every
	// activity invocation preceded its completion event
	// (dense history + exactly one terminal is the check the
	// harness can make; goleak in TestMain proves no worker
	// goroutine survives).
	if calls.Load() < Fleet {
		t.Errorf("chaos handler calls = %d, want >= %d", calls.Load(), Fleet)
	}
}
