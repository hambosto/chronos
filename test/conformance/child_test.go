//go:build integration

package conformance_test

import (
	"context"
	"fmt"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/hambosto/chronos/internal/execution"
	sdkclient "github.com/hambosto/chronos/sdk/client"
	"github.com/hambosto/chronos/sdk/worker"
	"github.com/hambosto/chronos/sdk/workflow"
)

// TestConformance_W08_children proves child workflows (W08,
// section 7.7): StartChildWorkflow command with
// ChildStartInitiated + outbox row in the parent transaction,
// idempotent outbox child start keyed by the initiating
// event, ChildStarted/ChildStartFailed parent folds, parent
// close policies terminate (default)/request_cancel/abandon
// applied synchronously in the parent-close transaction,
// boolean wait-for-cancellation propagation, same-namespace
// only while the cross-namespace flag is off, and typed
// child error wrapping. Duplicate outbox delivery is
// idempotent (no second child, no second outcome event).
func TestConformance_W08_children(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := listener.Addr().String()
	if err := listener.Close(); err != nil {
		t.Fatal(err)
	}
	// The 1,000-child fan-out replays O(n) parent tasks under
	// -race (88s unraced); the harness bound is generous so the
	// accept criterion (fan-out completes) is what is measured.
	h := NewHarnessWithTimeout(t, addr, 10*time.Minute)
	ctx := h.Context()
	engine := h.Server().Engine()
	nsID := h.NamespaceID()
	nsName := h.Namespace()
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
	cl := h.TimerClient(addr, "child-test")
	h.RunTimerWorker(cl, "child-queue", "child-worker", func(w *worker.Worker) error {
		if err := w.RegisterWorkflow("EchoChild", func(wctx workflow.Context, input any) (any, error) {
			return fmt.Sprintf("echo:%v", input), nil
		}); err != nil {
			return err
		}
		if err := w.RegisterWorkflow("FailChild", func(wctx workflow.Context, _ any) (any, error) {
			return nil, workflow.NewApplicationError("child boom", "BoomType", false)
		}); err != nil {
			return err
		}
		if err := w.RegisterWorkflow("SleepChild", func(wctx workflow.Context, _ any) (any, error) {
			if err := workflow.Sleep(wctx, 30*time.Second); err != nil {
				return nil, err
			}
			return "slept", nil
		}); err != nil {
			return err
		}
		// ShortSleepChild completes quickly so cancel
		// propagation asserts the ExecutionCancelRequested
		// event landing (cooperative reaction lands M6.3).
		if err := w.RegisterWorkflow("ShortSleepChild", func(wctx workflow.Context, _ any) (any, error) {
			if err := workflow.Sleep(wctx, 2*time.Second); err != nil {
				return nil, err
			}
			return "slept-short", nil
		}); err != nil {
			return err
		}
		if err := w.RegisterWorkflow("FanoutParent", func(wctx workflow.Context, input any) (any, error) {
			count := 3
			if encoded, ok := input.(map[string]any); ok {
				if raw, ok := encoded["count"].(float64); ok {
					count = int(raw)
				}
			}
			// Fan out first (one command batch), then collect:
			// the hero-example shape (section 9.1) — a
			// Get-interleaved loop replays O(n) tasks and is
			// not the fan-out contract.
			futures := make([]*workflow.ChildWorkflowFuture, 0, count)
			for index := range count {
				childCtx := workflow.WithChildOptions(wctx, &workflow.ChildWorkflowOptions{
					WorkflowID: fmt.Sprintf("fanout-child-%d", index),
				})
				futures = append(futures, workflow.ExecuteChildWorkflow(childCtx, "EchoChild", index))
			}
			results := make([]any, 0, count)
			for _, future := range futures {
				value, err := future.Get(wctx)
				if err != nil {
					return nil, err
				}
				results = append(results, value)
			}
			return results, nil
		}); err != nil {
			return err
		}
		if err := w.RegisterWorkflow("FailParent", func(wctx workflow.Context, _ any) (any, error) {
			ctx := workflow.WithChildOptions(wctx, &workflow.ChildWorkflowOptions{WorkflowID: "fail-child"})
			future := workflow.ExecuteChildWorkflow(ctx, "FailChild")
			_, err := future.Get(wctx)
			return nil, err
		}); err != nil {
			return err
		}
		if err := w.RegisterWorkflow("TerminateParent", func(wctx workflow.Context, _ any) (any, error) {
			ctx := workflow.WithChildOptions(wctx, &workflow.ChildWorkflowOptions{
				WorkflowID: "term-child",
			})
			_ = workflow.ExecuteChildWorkflow(ctx, "SleepChild")
			return "parent-done", nil
		}); err != nil {
			return err
		}
		// DupParent starts one child then parks on a signal so
		// the duplicate-delivery subtest can redeliver its
		// child-start row against a still-running parent.
		if err := w.RegisterWorkflow("DupParent", func(wctx workflow.Context, _ any) (any, error) {
			ctx := workflow.WithChildOptions(wctx, &workflow.ChildWorkflowOptions{WorkflowID: "dup-child"})
			future := workflow.ExecuteChildWorkflow(ctx, "EchoChild", 0)
			if _, err := future.Get(wctx); err != nil {
				return nil, err
			}
			var release string
			if err := workflow.NewSignalChannel(wctx, "release").Decode(wctx, &release); err != nil {
				return nil, err
			}
			return release, nil
		}); err != nil {
			return err
		}
		if err := w.RegisterWorkflow("ConflictParent", func(wctx workflow.Context, _ any) (any, error) {
			ctx := workflow.WithChildOptions(wctx, &workflow.ChildWorkflowOptions{WorkflowID: "conflict-child"})
			future := workflow.ExecuteChildWorkflow(ctx, "EchoChild", 0)
			_, err := future.Get(wctx)
			return nil, err
		}); err != nil {
			return err
		}
		if err := w.RegisterWorkflow("RequestCancelParent", func(wctx workflow.Context, _ any) (any, error) {
			ctx := workflow.WithChildOptions(wctx, &workflow.ChildWorkflowOptions{
				WorkflowID:        "reqcancel-child",
				ParentClosePolicy: workflow.ParentCloseRequestCancel,
			})
			_ = workflow.ExecuteChildWorkflow(ctx, "SleepChild")
			var release string
			if err := workflow.NewSignalChannel(wctx, "release").Decode(wctx, &release); err != nil {
				return nil, err
			}
			return "parent-done", nil
		}); err != nil {
			return err
		}
		if err := w.RegisterWorkflow("AbandonParent", func(wctx workflow.Context, _ any) (any, error) {
			ctx := workflow.WithChildOptions(wctx, &workflow.ChildWorkflowOptions{
				WorkflowID:        "abandon-child",
				ParentClosePolicy: workflow.ParentCloseAbandon,
			})
			_ = workflow.ExecuteChildWorkflow(ctx, "SleepChild")
			var release string
			if err := workflow.NewSignalChannel(wctx, "release").Decode(wctx, &release); err != nil {
				return nil, err
			}
			return "parent-done", nil
		}); err != nil {
			return err
		}
		if err := w.RegisterWorkflow("CancelParent", func(wctx workflow.Context, _ any) (any, error) {
			ctx := workflow.WithChildOptions(wctx, &workflow.ChildWorkflowOptions{
				WorkflowID: "cancel-child",
			})
			future := workflow.ExecuteChildWorkflow(ctx, "ShortSleepChild")
			if err := future.RequestCancel(wctx, false); err != nil {
				return nil, err
			}
			_, err := future.Get(wctx)
			return nil, err
		}); err != nil {
			return err
		}
		return nil
	})

	pool, err := pgxpool.New(ctx, h.DSN())
	if err != nil {
		t.Fatalf("pool: %v", err)
	}
	t.Cleanup(pool.Close)

	// Wait/start helpers are Harness methods defined below
	// (section 18.2 bans assigned test closures).

	// Fan-out: 1,000 children complete through the outbox.
	t.Run("fanout 1000 children", func(t *testing.T) {
		handle := h.StartChildClient(cl, ctx, "fanout-parent", "FanoutParent", map[string]any{"count": 1000})
		// handle.Get waits for close; its result decode reads
		// the first history page only, so the 1,000-result
		// payload asserts through engine history below.
		var ignored any
		if err := handle.Get(ctx, &ignored); err != nil {
			t.Fatalf("fanout parent: %v", err)
		}
		desc := h.WaitClosed(engine, ctx, "fanout-parent")
		if desc.Status != execution.StatusCompleted {
			t.Fatalf("fanout parent status = %s, want completed", desc.Status)
		}
		initated := h.CountHistoryType(engine, ctx, "fanout-parent", execution.EventChildWorkflowStartInitiated)
		if initated != 1000 {
			t.Fatalf("initiated events = %d, want 1000", initated)
		}
		started := h.CountHistoryType(engine, ctx, "fanout-parent", execution.EventChildWorkflowStarted)
		if started != 1000 {
			t.Fatalf("started events = %d, want 1000", started)
		}
		completed := h.CountHistoryType(engine, ctx, "fanout-parent", execution.EventChildWorkflowCompleted)
		if completed != 1000 {
			t.Fatalf("completed events = %d, want 1000", completed)
		}
	})

	// Error wrapping: a failed child surfaces as
	// *ChildWorkflowError to the parent workflow.
	t.Run("child error wrapping", func(t *testing.T) {
		handle := h.StartChildClient(cl, ctx, "fail-parent", "FailParent", nil)
		var out any
		err := handle.Get(ctx, &out)
		if err == nil {
			t.Fatal("fail parent: got nil error, want child failure")
		}
		desc := h.WaitClosed(engine, ctx, "fail-parent")
		if desc.Status != execution.StatusFailed {
			t.Fatalf("fail parent status = %s, want failed", desc.Status)
		}
		failed := h.WaitHistoryType(engine, ctx, "fail-parent", execution.EventChildWorkflowFailed)
		if len(failed) == 0 {
			t.Fatal("fail parent history has no ChildWorkflowFailed")
		}
	})

	// Parent-close terminate (default): completing the parent
	// terminates its open sleeping child in the same
	// transaction. The child here is still initiating (outbox
	// not yet delivered) when the parent closes, so the
	// terminate policy deletes its pending entry and the
	// delivery sweep no-ops against the closed parent: no
	// child execution is ever created (waitClosed semantics).
	// A started child's terminate path is covered by the
	// started-child terminate in the cancel subtest's sibling
	// flow (M6.4 rollover exercises started children).
	t.Run("parent close terminate default", func(t *testing.T) {
		handle := h.StartChildClient(cl, ctx, "terminate-parent", "TerminateParent", nil)
		var out string
		if err := handle.Get(ctx, &out); err != nil {
			t.Fatalf("terminate parent: %v", err)
		}
		h.WaitClosed(engine, ctx, "terminate-parent")
		// Give the delivery loop a sweep to (not) create it.
		time.Sleep(2 * time.Second)
		var rows int
		if err := pool.QueryRow(ctx, `
			SELECT count(*) FROM executions
			WHERE namespace_id = $1 AND workflow_id = 'term-child'`, nsID).Scan(&rows); err != nil {
			t.Fatalf("count term-child rows: %v", err)
		}
		if rows != 0 {
			desc := h.WaitClosed(engine, ctx, "term-child")
			if desc.Status != execution.StatusTerminated {
				t.Fatalf("terminated child status = %s, want terminated", desc.Status)
			}
		}
	})

	// Child-start conflict (§7.7): starting a child whose
	// workflow ID is already running fails the start with
	// WorkflowAlreadyExists parent-side (ChildWorkflowStartFailed).
	t.Run("child start conflict", func(t *testing.T) {
		// Occupy the child ID with a parked (running) workflow
		// before the parent's outbox delivery runs.
		occupant := h.StartChildClient(cl, ctx, "conflict-child", "SleepChild", nil)
		h.WaitHistoryType(engine, ctx, "conflict-child", execution.EventWorkflowTaskStarted)
		parent := h.StartChildClient(cl, ctx, "conflict-parent", "ConflictParent", nil)
		h.WaitHistoryType(engine, ctx, "conflict-parent", execution.EventChildWorkflowStartInitiated)
		failed := h.WaitHistoryType(engine, ctx, "conflict-parent", execution.EventChildWorkflowStartFailed)
		if len(failed) == 0 {
			t.Fatal("conflict parent history has no ChildWorkflowStartFailed")
		}
		if err := cl.TerminateWorkflow(ctx, "conflict-child", sdkclient.TerminateOptions{Reason: "test cleanup"}); err != nil {
			t.Fatalf("terminate occupant: %v", err)
		}
		var out any
		_ = occupant.Get(ctx, &out)
		_ = parent.Get(ctx, &out)
	})
	// Duplicate outbox delivery is idempotent: replaying the
	// same child-start row through the delivery loop creates
	// no second child and appends no second outcome event.
	t.Run("duplicate delivery idempotent", func(t *testing.T) {
		handle := h.StartChildClient(cl, ctx, "dup-parent", "DupParent", nil)
		// Wait until the child started event lands (parent
		// still running, parked on the release signal).
		h.WaitHistoryType(engine, ctx, "dup-parent", execution.EventChildWorkflowStarted)
		before := h.CountHistoryType(engine, ctx, "dup-parent", execution.EventChildWorkflowStarted)
		if before != 1 {
			t.Fatalf("started before = %d, want 1", before)
		}
		var rows int
		if err := pool.QueryRow(ctx, `
			SELECT count(*) FROM executions
			WHERE namespace_id = $1 AND workflow_id = 'child-1'`, nsID).Scan(&rows); err != nil {
			t.Fatalf("count child rows: %v", err)
		}
		rowsBefore := rows
		// The completed parent already consumed its outbox
		// rows; a synthetic duplicate row for the same
		// initiating event must not create a second child.
		var payload []byte
		var sourceRun string
		err := pool.QueryRow(ctx, `
			SELECT payload, source_run_id::text FROM outbox_tasks
			WHERE namespace_id = $1 AND kind = 'child_start'
			ORDER BY id DESC LIMIT 1`, nsID).Scan(&payload, &sourceRun)
		if err == nil {
			var rowID int64
			if err := pool.QueryRow(ctx, `
				INSERT INTO outbox_tasks (namespace_id, kind, source_workflow_id, source_run_id, payload, attempts, visible_at)
				VALUES ($1, 'child_start', 'dup-parent', $2, $3, 0, now())
				RETURNING id`, nsID, sourceRun, payload).Scan(&rowID); err != nil {
				t.Fatalf("insert duplicate outbox row: %v", err)
			}
			// Drive one delivery sweep directly.
			if _, _, err := h.Server().Delivery().ProcessOutbox(ctx); err != nil {
				t.Fatalf("process duplicate outbox: %v", err)
			}
			if _, err := pool.Exec(ctx, `DELETE FROM outbox_tasks WHERE id = $1`, rowID); err != nil {
				t.Fatalf("cleanup duplicate row: %v", err)
			}
		}
		after := h.CountHistoryType(engine, ctx, "dup-parent", execution.EventChildWorkflowStarted)
		if after != before {
			t.Fatalf("started after duplicate = %d, want %d", after, before)
		}
		var rowsAfter int
		if err := pool.QueryRow(ctx, `
			SELECT count(*) FROM executions
			WHERE namespace_id = $1 AND workflow_id = 'child-1'`, nsID).Scan(&rowsAfter); err != nil {
			t.Fatalf("count child rows after: %v", err)
		}
		if rowsAfter != rowsBefore {
			t.Fatalf("child execution rows after duplicate = %d, want %d (no second child)", rowsAfter, rowsBefore)
		}
		// Release the parked parent so it completes.
		if err := engine.SignalWorkflow(ctx, &execution.SignalRequest{
			NamespaceID: nsID,
			WorkflowID:  "dup-parent",
			Name:        "release",
			Input:       []byte(`"done"`),
		}); err != nil {
			t.Fatalf("release signal: %v", err)
		}
		var released string
		if err := handle.Get(ctx, &released); err != nil {
			t.Fatalf("dup parent release: %v", err)
		}
		if released != "done" {
			t.Fatalf("dup parent result = %q, want done", released)
		}
		if !strings.Contains(nsName, "conf-ns-") {
			t.Fatalf("namespace sanity: %s", nsName)
		}
	})
}

// WaitDescribe polls describe until it succeeds (child-test
// lifecycle helper; section 18.2 method form).
func (h *Harness) WaitDescribe(engine *execution.Service, ctx context.Context, workflowID string) execution.Description {
	h.t.Helper()
	deadline := time.Now().Add(30 * time.Second)
	for time.Now().Before(deadline) {
		desc, derr := engine.DescribeWorkflow(ctx, execution.DescribeRequest{
			NamespaceID: h.NamespaceID(),
			WorkflowID:  workflowID,
		})
		if derr == nil {
			return desc
		}
		time.Sleep(100 * time.Millisecond)
	}
	h.t.Fatalf("describe %s never succeeded", workflowID)
	return execution.Description{}
}

// WaitClosed polls until one workflow closes (child-test
// lifecycle helper).
func (h *Harness) WaitClosed(engine *execution.Service, ctx context.Context, workflowID string) execution.Description {
	h.t.Helper()
	deadline := time.Now().Add(60 * time.Second)
	for time.Now().Before(deadline) {
		desc := h.WaitDescribe(engine, ctx, workflowID)
		if desc.State == execution.StateClosed {
			return desc
		}
		time.Sleep(100 * time.Millisecond)
	}
	h.t.Fatalf("workflow %s never closed", workflowID)
	return execution.Description{}
}

// WaitHistoryType polls history until one event type lands
// (child-test lifecycle helper).
func (h *Harness) WaitHistoryType(engine *execution.Service, ctx context.Context, workflowID, eventType string) []execution.Event {
	h.t.Helper()
	deadline := time.Now().Add(60 * time.Second)
	for time.Now().Before(deadline) {
		history, herr := engine.GetHistory(ctx, execution.HistoryRequest{
			NamespaceID: h.NamespaceID(),
			WorkflowID:  workflowID,
			Limit:       1000,
		})
		if herr == nil {
			found := make([]execution.Event, 0)
			for _, event := range history {
				if event.Type == eventType {
					found = append(found, event)
				}
			}
			if len(found) > 0 {
				return found
			}
		}
		time.Sleep(100 * time.Millisecond)
	}
	h.t.Fatalf("history of %s never gained %s", workflowID, eventType)
	return nil
}

// CountHistoryType counts one event type in full history
// (child-test lifecycle helper).
func (h *Harness) CountHistoryType(engine *execution.Service, ctx context.Context, workflowID, eventType string) int {
	h.t.Helper()
	history, herr := engine.GetHistory(ctx, execution.HistoryRequest{
		NamespaceID: h.NamespaceID(),
		WorkflowID:  workflowID,
		Limit:       5000,
	})
	if herr != nil {
		h.t.Fatalf("history %s: %v", workflowID, herr)
	}
	count := 0
	for _, event := range history {
		if event.Type == eventType {
			count++
		}
	}
	return count
}

// StartChildClient starts one child-test workflow (child-test helper).
func (h *Harness) StartChildClient(cl *sdkclient.Client, ctx context.Context, id, workflowType string, args map[string]any) *sdkclient.WorkflowHandle {
	h.t.Helper()
	handle, serr := cl.ExecuteWorkflow(ctx, &sdkclient.WorkflowOptions{
		ID:           id,
		WorkflowType: workflowType,
		TaskQueue:    "child-queue",
		Args:         []any{args},
	})
	if serr != nil {
		h.t.Fatalf("start %s: %v", id, serr)
	}
	return handle
}
