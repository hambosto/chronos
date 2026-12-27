//go:build integration

package conformance_test

import (
	"context"
	"fmt"
	"net"
	"testing"
	"time"

	"github.com/hambosto/chronos/internal/execution"
	sdkclient "github.com/hambosto/chronos/sdk/client"
	"github.com/hambosto/chronos/sdk/worker"
	"github.com/hambosto/chronos/sdk/workflow"
)

// TestConformance_W08_cancel_close proves child cancel propagation and
// parent-close request_cancel/abandon policies (W08, section 7.7).
func TestConformance_W08_cancel_close(t *testing.T) {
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

	// Cancel propagation (boolean wait=false): the parent
	// requests child cancellation without waiting; the child
	// history gains ExecutionCancelRequested (at most once,
	// DECISIONS §92(12)) and the parent observes the child's
	// terminal event. Cooperative reaction to the request
	// (ChildWorkflowCanceled) lands with M6.3; here the short
	// child completes and the parent observes completion.
	t.Run("child cancel propagation", func(t *testing.T) {
		handle := h.StartChildClient(cl, ctx, "cancel-parent", "CancelParent", nil)
		var out any
		if err := handle.Get(ctx, &out); err != nil {
			t.Fatalf("cancel parent: %v", err)
		}
		desc := h.WaitClosed(engine, ctx, "cancel-parent")
		if desc.Status != execution.StatusCompleted {
			t.Fatalf("cancel parent status = %s, want completed", desc.Status)
		}
		cancelReq := h.WaitHistoryType(engine, ctx, "cancel-child", execution.EventExecutionCancelRequested)
		if len(cancelReq) != 1 {
			t.Fatalf("cancel-requested events = %d, want exactly 1", len(cancelReq))
		}
		completed := h.WaitHistoryType(engine, ctx, "cancel-parent", execution.EventChildWorkflowCompleted)
		if len(completed) == 0 {
			t.Fatal("cancel parent history has no ChildWorkflowCompleted")
		}
	})

	// Parent-close request_cancel: completing the parent
	// appends ExecutionCancelRequested to the started child
	// (at most once) instead of terminating it (§7.7).
	t.Run("parent close request_cancel", func(t *testing.T) {
		handle := h.StartChildClient(cl, ctx, "reqcancel-parent", "RequestCancelParent", nil)
		// Child must be started before the parent completes.
		h.WaitHistoryType(engine, ctx, "reqcancel-child", execution.EventWorkflowTaskStarted)
		if err := engine.SignalWorkflow(ctx, &execution.SignalRequest{
			NamespaceID: nsID,
			WorkflowID:  "reqcancel-parent",
			Name:        "release",
			Input:       []byte(`"go"`),
		}); err != nil {
			t.Fatalf("release request_cancel parent: %v", err)
		}
		var out string
		if err := handle.Get(ctx, &out); err != nil {
			t.Fatalf("request_cancel parent: %v", err)
		}
		if out != "parent-done" {
			t.Fatalf("request_cancel parent result = %q, want parent-done", out)
		}
		cancels := h.WaitHistoryType(engine, ctx, "reqcancel-child", execution.EventExecutionCancelRequested)
		if len(cancels) != 1 {
			t.Fatalf("reqcancel-child cancel-requested events = %d, want exactly 1", len(cancels))
		}
		if err := cl.TerminateWorkflow(ctx, "reqcancel-child", sdkclient.TerminateOptions{Reason: "test cleanup"}); err != nil {
			t.Fatalf("terminate reqcancel child: %v", err)
		}
	})

	// Parent-close abandon: completing the parent detaches
	// the child — it keeps running and is not notified (§7.7).
	t.Run("parent close abandon", func(t *testing.T) {
		handle := h.StartChildClient(cl, ctx, "abandon-parent", "AbandonParent", nil)
		h.WaitHistoryType(engine, ctx, "abandon-child", execution.EventWorkflowTaskStarted)
		if err := engine.SignalWorkflow(ctx, &execution.SignalRequest{
			NamespaceID: nsID,
			WorkflowID:  "abandon-parent",
			Name:        "release",
			Input:       []byte(`"go"`),
		}); err != nil {
			t.Fatalf("release abandon parent: %v", err)
		}
		var out string
		if err := handle.Get(ctx, &out); err != nil {
			t.Fatalf("abandon parent: %v", err)
		}
		if out != "parent-done" {
			t.Fatalf("abandon parent result = %q, want parent-done", out)
		}
		desc := h.WaitDescribe(engine, ctx, "abandon-child")
		if desc.State != execution.StateRunning {
			t.Fatalf("abandoned child state = %s, want running (detached)", desc.State)
		}
		if err := cl.TerminateWorkflow(ctx, "abandon-child", sdkclient.TerminateOptions{Reason: "test cleanup"}); err != nil {
			t.Fatalf("terminate abandoned child: %v", err)
		}
	})
}
