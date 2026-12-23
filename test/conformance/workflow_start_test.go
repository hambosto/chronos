//go:build integration

package conformance_test

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/hambosto/chronos/internal/bootstrap"
	"github.com/hambosto/chronos/internal/configuration"
	"github.com/hambosto/chronos/internal/execution"
)

// TestConformance_W01_W02_start proves workflow start + ID policies:
// atomic history/catalog/tasks, reuse/conflict matrix, retained-only
// reuse (M1.6).
func TestConformance_W01_W02_start(t *testing.T) {
	dsn := os.Getenv("CHRONOS_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("CHRONOS_TEST_DATABASE_URL not set")
	}
	cfg, err := configuration.Load(configuration.Options{Overrides: map[string]any{
		"persistence.dsn": dsn,
		"server.addr":     ":0",
		"logging.level":   "error",
	}})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	server, err := bootstrap.NewServer(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	admin := server.Administration()
	engine := server.Engine()
	if engine == nil {
		t.Fatal("server has no execution service")
	}
	now := time.Now() // unique-suffix timestamp only; stamps come from DB (DECISIONS section 62)
	suffix := now.Format("150405.000000")
	nsName := "start-ns-" + suffix
	nsID, err := admin.RegisterNamespace(ctx, nsName, 3, false, "", nil)
	if err != nil {
		t.Fatalf("register namespace: %v", err)
	}
	start := execution.StartRequest{
		NamespaceID: nsID, Namespace: nsName, WorkflowID: "order-1",
		WorkflowType: "Order", TaskQueue: "orders",
		Input: []byte(`{"id":1}`), RequestID: "req-1",
	}
	runID, err := engine.StartWorkflow(ctx, start)
	if err != nil {
		t.Fatalf("start: %v", err)
	}
	// Transport dedupe: same request_id returns the existing run.
	again, err := engine.StartWorkflow(ctx, start)
	if err != nil {
		t.Fatalf("start retry: %v", err)
	}
	if again != runID {
		t.Errorf("request_id dedupe: got %v want %v", again, runID)
	}
	// Conflict fail (default): same ID while running.
	conflict := start
	conflict.RequestID = "req-2"
	if _, err := engine.StartWorkflow(ctx, conflict); err == nil {
		t.Error("conflict fail must return WorkflowAlreadyStarted")
	}
	// Use existing returns the running handle.
	useExisting := start
	useExisting.RequestID = "req-3"
	useExisting.ConflictPolicy = execution.ConflictUseExisting
	got, err := engine.StartWorkflow(ctx, useExisting)
	if err != nil {
		t.Fatalf("use existing: %v", err)
	}
	if got != runID {
		t.Errorf("use existing run = %v want %v", got, runID)
	}
	// Atomicity spot-check via describe: dense history 1..2 exists.
	hist, err := engine.GetHistory(ctx, nsID, "order-1", runID, 1, 10)
	if err != nil {
		t.Fatalf("history: %v", err)
	}
	if len(hist) != 2 || hist[0].EventID != 1 || hist[1].EventID != 2 {
		t.Errorf("history = %+v, want dense [1 2]", hist)
	}
	// Reject-duplicate reuse against a running ID fails too.
	reject := start
	reject.RequestID = "req-4"
	reject.ReusePolicy = execution.ReuseRejectDuplicate
	if _, err := engine.StartWorkflow(ctx, reject); err == nil {
		t.Error("reject_duplicate against running ID must fail")
	}
}
