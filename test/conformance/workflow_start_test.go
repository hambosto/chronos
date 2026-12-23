//go:build integration

package conformance_test

import (
	"context"
	"errors"
	"os"
	"sync"
	"testing"
	"time"
	"uuid"

	"github.com/hambosto/chronos/internal/administration"
	"github.com/hambosto/chronos/internal/bootstrap"
	"github.com/hambosto/chronos/internal/configuration"
	"github.com/hambosto/chronos/internal/execution"
)

// TestConformance_W01_W02_start proves workflow start + ID policies:
// one-transaction atomicity, transport dedupe, the reuse/conflict
// matrix against running and retained closed executions, concurrent
// same-ID races, and retained-only reuse (M1.6).
func TestConformance_W01_W02_start(t *testing.T) {
	dsn := os.Getenv("CHRONOS_TEST_DATABASE_URL")
	if dsn == "" {
		t.Fatal("CHRONOS_TEST_DATABASE_URL not set (testdb harness bug)")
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
	defer func() {
		if err := server.Close(); err != nil {
			t.Errorf("close server: %v", err)
		}
	}()
	admin := server.Administration()
	engine := server.Engine()
	if engine == nil {
		t.Fatal("server has no execution service")
	}
	now := time.Now() // unique-suffix timestamp only; stamps come from DB (DECISIONS section 62)
	suffix := now.Format("150405.000000")
	nsName := "start-ns-" + suffix
	nsID, err := admin.RegisterNamespace(ctx, administration.RegisterRequest{
		Name: nsName, RetentionSeconds: 259200,
	})
	if err != nil {
		t.Fatalf("register namespace: %v", err)
	}
	base := execution.StartRequest{
		NamespaceID: nsID, Namespace: nsName, WorkflowID: "order-1",
		WorkflowType: "Order", TaskQueue: "orders",
		RunID: uuid.NewV7(), Input: []byte(`{"id":1}`), RequestID: "req-1",
	}
	start := base
	runID, err := engine.StartWorkflow(ctx, start)
	if err != nil {
		t.Fatalf("start: %v", err)
	}
	if runID != start.RunID {
		t.Errorf("run id = %v, want caller-minted %v", runID, start.RunID)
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
	conflict := base
	conflict.RunID = uuid.NewV7()
	conflict.RequestID = "req-2"
	if _, err := engine.StartWorkflow(ctx, conflict); !errors.Is(err, execution.ErrWorkflowAlreadyStarted) {
		t.Errorf("conflict fail err = %v, want ErrWorkflowAlreadyStarted", err)
	}
	// Use existing returns the running handle.
	useExisting := base
	useExisting.RunID = uuid.NewV7()
	useExisting.RequestID = "req-3"
	useExisting.ConflictPolicy = execution.ConflictUseExisting
	got, err := engine.StartWorkflow(ctx, useExisting)
	if err != nil {
		t.Fatalf("use existing: %v", err)
	}
	if got != runID {
		t.Errorf("use existing run = %v want %v", got, runID)
	}
	// Atomicity spot-check: dense history 1..2 and describe agree.
	hist, err := engine.GetHistory(ctx, execution.HistoryRequest{
		NamespaceID: nsID, WorkflowID: "order-1", RunID: runID, FromEventID: 1, Limit: 10,
	})
	if err != nil {
		t.Fatalf("history: %v", err)
	}
	if len(hist) != 2 || hist[0].EventID != 1 || hist[1].EventID != 2 {
		t.Errorf("history = %+v, want dense [1 2]", hist)
	}
	desc, err := engine.DescribeWorkflow(ctx, execution.DescribeRequest{
		NamespaceID: nsID, WorkflowID: "order-1", RunID: runID,
	})
	if err != nil {
		t.Fatalf("describe: %v", err)
	}
	if desc.HistoryLength != 2 || desc.NextEventID != 3 || desc.State != "running" {
		t.Errorf("describe = %+v, want history 2 next 3 running", desc)
	}
	// Concurrent same-ID starts with distinct request_ids: exactly one
	// wins; the rest get WorkflowAlreadyStarted (no double-start race).
	const racers = 8
	var wg sync.WaitGroup
	results := make(chan error, racers)
	for i := range racers {
		req := base
		req.WorkflowID = "race-1"
		req.RunID = uuid.NewV7()
		req.RequestID = "race-req-" + suffix + "-" + string(rune('a'+i))
		wg.Go(func() {
			_, err := engine.StartWorkflow(ctx, req)
			results <- err
		})
	}
	wg.Wait()
	close(results)
	wins, conflicts := 0, 0
	for err := range results {
		switch {
		case err == nil:
			wins++
		case errors.Is(err, execution.ErrWorkflowAlreadyStarted):
			conflicts++
		default:
			t.Errorf("race start err = %v", err)
		}
	}
	if wins != 1 || conflicts != racers-1 {
		t.Errorf("race outcome wins=%d conflicts=%d, want 1/%d", wins, conflicts, racers-1)
	}
	// Concurrent same-request_id retries all return the same run.
	retryRun := uuid.NewV7()
	var retryWG sync.WaitGroup
	retryResults := make(chan uuid.UUID, racers)
	var retryErrs sync.Map
	for range racers {
		req := base
		req.WorkflowID = "race-2"
		req.RequestID = "shared-req-" + suffix
		req.RunID = retryRun
		retryWG.Go(func() {
			id, err := engine.StartWorkflow(ctx, req)
			if err != nil {
				retryErrs.Store(id, err)
				return
			}
			retryResults <- id
		})
	}
	retryWG.Wait()
	close(retryResults)
	for id := range retryResults {
		if id != retryRun {
			t.Errorf("shared request_id retry = %v, want %v", id, retryRun)
		}
	}
	retryErrs.Range(func(k, v any) bool {
		t.Errorf("shared request_id retry err = %v", v)
		return true
	})
	// Terminate-existing: old run closed/terminated, new run running.
	term := base
	term.RunID = uuid.NewV7()
	term.RequestID = "req-term"
	term.ConflictPolicy = execution.ConflictTerminateExisting
	newRun, err := engine.StartWorkflow(ctx, term)
	if err != nil {
		t.Fatalf("terminate existing: %v", err)
	}
	if newRun == runID {
		t.Error("terminate_existing must start a new run")
	}
	oldDesc, err := engine.DescribeWorkflow(ctx, execution.DescribeRequest{
		NamespaceID: nsID, WorkflowID: "order-1", RunID: runID,
	})
	if err != nil {
		t.Fatalf("describe old: %v", err)
	}
	if oldDesc.State != "closed" || oldDesc.Status != "terminated" {
		t.Errorf("old run = %+v, want closed/terminated", oldDesc)
	}
	// Retained-closed reuse policies against the terminated run.
	reject := base
	reject.RunID = uuid.NewV7()
	reject.RequestID = "req-reject"
	reject.ReusePolicy = execution.ReuseRejectDuplicate
	if _, err := engine.StartWorkflow(ctx, reject); !errors.Is(err, execution.ErrWorkflowAlreadyStarted) {
		t.Errorf("reject_duplicate err = %v, want ErrWorkflowAlreadyStarted", err)
	}
	// Close the running replacement as failed: failed-only reuse now
	// allows (latest retained closed failed), reject still refuses.
	if err := engine.CloseExecution(ctx, execution.CloseRequest{
		NamespaceID: nsID, WorkflowID: "order-1", RunID: newRun, Status: "failed",
	}); err != nil {
		t.Fatalf("close failed: %v", err)
	}
	failedOnly := base
	failedOnly.RunID = uuid.NewV7()
	failedOnly.RequestID = "req-failed-only"
	failedOnly.ReusePolicy = execution.ReuseAllowDuplicateFailedOnly
	failedOnlyNew, err := engine.StartWorkflow(ctx, failedOnly)
	if err != nil {
		t.Fatalf("allow_duplicate_failed_only after failed close: %v", err)
	}
	// Close that one as completed; failed-only must now reject (latest
	// retained closed is completed, not failed), allow must pass.
	if err := engine.CloseExecution(ctx, execution.CloseRequest{
		NamespaceID: nsID, WorkflowID: "order-1", RunID: failedOnlyNew, Status: "completed",
	}); err != nil {
		t.Fatalf("close completed: %v", err)
	}
	completedOnly := base
	completedOnly.RunID = uuid.NewV7()
	completedOnly.RequestID = "req-completed-only"
	completedOnly.ReusePolicy = execution.ReuseAllowDuplicateFailedOnly
	if _, err := engine.StartWorkflow(ctx, completedOnly); !errors.Is(err, execution.ErrWorkflowAlreadyStarted) {
		t.Errorf("failed_only after completed err = %v, want ErrWorkflowAlreadyStarted", err)
	}
	allowed := base
	allowed.RunID = uuid.NewV7()
	allowed.RequestID = "req-allow"
	allowed.ReusePolicy = execution.ReuseAllowDuplicate
	if _, err := engine.StartWorkflow(ctx, allowed); err != nil {
		t.Fatalf("allow_duplicate after completed: %v", err)
	}
	// Terminate-if-running reuse policy terminates the running run.
	termReuse := base
	termReuse.RunID = uuid.NewV7()
	termReuse.RequestID = "req-term-reuse"
	termReuse.ReusePolicy = execution.ReuseTerminateIfRunning
	termReuseRun, err := engine.StartWorkflow(ctx, termReuse)
	if err != nil {
		t.Fatalf("terminate_if_running: %v", err)
	}
	prevDesc, err := engine.DescribeWorkflow(ctx, execution.DescribeRequest{
		NamespaceID: nsID, WorkflowID: "order-1", RunID: allowed.RunID,
	})
	if err != nil {
		t.Fatalf("describe replaced: %v", err)
	}
	if prevDesc.State != "closed" || prevDesc.Status != "terminated" {
		t.Errorf("replaced run = %+v, want closed/terminated", prevDesc)
	}
	if termReuseRun == allowed.RunID {
		t.Error("terminate_if_running must start a new run")
	}
}
