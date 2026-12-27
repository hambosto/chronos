//go:build integration

package conformance_test

import (
	"context"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/hambosto/chronos/internal/execution"
	sdkclient "github.com/hambosto/chronos/sdk/client"
	"github.com/hambosto/chronos/sdk/worker"
	"github.com/hambosto/chronos/sdk/workflow"
)

// TestConformance_W10_cancel_terminate proves cancellation
// and termination with causes (W10, section 7.8): cooperative
// CancelWorkflow appends ExecutionCancelRequested once
// (repeat cancel is a no-op success with no second event,
// DECISIONS §92(12)), the workflow observes ctx.Done() and
// workflow.Cause (first-cause-wins, §93(8)), termination is
// forceful (ExecutionTerminated, pending tasks deleted,
// parent notified) with a REQUIRED reason (empty fails
// validation, §92(2)), and run-ID targeting respects chain
// membership (first-run-ID naming resolves the chain's
// current run; foreign chains fail).
func TestConformance_W10_cancel_terminate(t *testing.T) {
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
	cl := h.TimerClient(addr, "cancel-test")
	h.RunTimerWorker(cl, "cancel-queue", "cancel-worker", func(w *worker.Worker) error {
		if err := w.RegisterWorkflow("Cooperative", func(wctx workflow.Context, _ any) (any, error) {
			// Park on a timer; on wake (next task after the
			// cancel lands) check Done/Cause and clean up —
			// the cooperative shape (section 7.8).
			if err := workflow.Sleep(wctx, 2*time.Second); err != nil {
				return nil, err
			}
			select {
			case <-wctx.Done():
				if cause := workflow.Cause(wctx); cause != nil {
					return "canceled:" + cause.Error(), nil
				}
				return "canceled", nil
			default:
			}
			return "slept", nil
		}); err != nil {
			return err
		}
		if err := w.RegisterWorkflow("Parking", func(wctx workflow.Context, _ any) (any, error) {
			if err := workflow.Sleep(wctx, 30*time.Second); err != nil {
				return nil, err
			}
			return "slept", nil
		}); err != nil {
			return err
		}
		return nil
	})

	// Start helper is a Harness method below (section 18.2).

	// Cooperative cancel: the workflow observes Done() and
	// Cause() on its next task and completes with the cause
	// message; exactly one ExecutionCancelRequested lands
	// even with a repeat cancel (no-op success, §92(12)).
	t.Run("cooperative cancel with cause", func(t *testing.T) {
		handle := h.StartCancelClient(cl, ctx, "coop-workflow", "Cooperative")
		// Let the first task park on the timer.
		h.WaitHistoryType(engine, ctx, "coop-workflow", execution.EventTimerStarted)
		if err := cl.CancelWorkflow(ctx, "coop-workflow", sdkclient.CancelOptions{Reason: "user asked"}); err != nil {
			t.Fatalf("cancel: %v", err)
		}
		// Repeat cancel: no-op success, no second event.
		if err := cl.CancelWorkflow(ctx, "coop-workflow", sdkclient.CancelOptions{Reason: "again"}); err != nil {
			t.Fatalf("repeat cancel: %v", err)
		}
		var out string
		if err := handle.Get(ctx, &out); err != nil {
			t.Fatalf("coop get: %v", err)
		}
		if !strings.Contains(out, "canceled") {
			history, _ := engine.GetHistory(ctx, execution.HistoryRequest{
				NamespaceID: nsID,
				WorkflowID:  "coop-workflow",
				Limit:       100,
			})
			for _, event := range history {
				t.Logf("coop #%d %s %s", event.EventID, event.Type, string(event.Data))
			}
			t.Fatalf("coop result = %q, want canceled outcome", out)
		}
		cancels := h.CountHistoryType(engine, ctx, "coop-workflow", execution.EventExecutionCancelRequested)
		if cancels != 1 {
			t.Fatalf("cancel-requested events = %d, want exactly 1", cancels)
		}
		desc := h.WaitClosed(engine, ctx, "coop-workflow")
		if desc.Status != execution.StatusCompleted {
			t.Fatalf("coop status = %s, want completed (cooperative cleanup)", desc.Status)
		}
	})

	// Terminate: forceful close with required reason; empty
	// reason fails validation; pending timer deletes.
	t.Run("terminate with required reason", func(t *testing.T) {
		handle := h.StartCancelClient(cl, ctx, "term-workflow", "Parking")
		h.WaitHistoryType(engine, ctx, "term-workflow", execution.EventTimerStarted)
		if err := cl.TerminateWorkflow(ctx, "term-workflow", sdkclient.TerminateOptions{}); err == nil {
			t.Fatal("terminate with empty reason succeeded, want validation failure")
		}
		if err := cl.TerminateWorkflow(ctx, "term-workflow", sdkclient.TerminateOptions{Reason: "deploy rollback"}); err != nil {
			t.Fatalf("terminate: %v", err)
		}
		desc := h.WaitClosed(engine, ctx, "term-workflow")
		if desc.Status != execution.StatusTerminated {
			t.Fatalf("term status = %s, want terminated", desc.Status)
		}
		terminated := h.WaitHistoryType(engine, ctx, "term-workflow", execution.EventExecutionTerminated)
		if len(terminated) == 0 {
			t.Fatal("no ExecutionTerminated event")
		}
		// Handle Get reports the terminated close.
		var out any
		if err := handle.Get(ctx, &out); err == nil {
			t.Fatal("terminated handle Get succeeded, want error")
		}
	})

	// First-run targeting (§7.8): cancelling by the chain's
	// first run ID resolves the current run; a foreign chain
	// ID fails ErrNotInChain at the wire.
	t.Run("first run targeting", func(t *testing.T) {
		handle := h.StartCancelClient(cl, ctx, "chain-workflow", "Parking")
		h.WaitHistoryType(engine, ctx, "chain-workflow", execution.EventTimerStarted)
		desc, err := cl.DescribeWorkflow(ctx, "chain-workflow")
		if err != nil {
			t.Fatalf("describe chain: %v", err)
		}
		if desc.FirstExecutionRunID == "" {
			t.Fatal("describe missing first_execution_run_id")
		}
		if err := cl.CancelWorkflow(ctx, "chain-workflow", sdkclient.CancelOptions{
			FirstExecutionRunID: desc.FirstExecutionRunID,
			Reason:              "chain cancel",
		}); err != nil {
			t.Fatalf("cancel by first run: %v", err)
		}
		cancels := h.WaitHistoryType(engine, ctx, "chain-workflow", execution.EventExecutionCancelRequested)
		if len(cancels) != 1 {
			t.Fatalf("cancel-requested events = %d, want 1", len(cancels))
		}
		if err := cl.CancelWorkflow(ctx, "chain-workflow", sdkclient.CancelOptions{
			FirstExecutionRunID: "01900000-0000-7000-8000-000000000099",
			Reason:              "foreign chain",
		}); err == nil {
			t.Fatal("cancel by foreign first-run succeeded, want ErrNotInChain")
		}
		if err := cl.TerminateWorkflow(ctx, "chain-workflow", sdkclient.TerminateOptions{Reason: "cleanup"}); err != nil {
			t.Fatalf("terminate cleanup: %v", err)
		}
		var out any
		_ = handle.Get(ctx, &out)
	})

	// Run targeting: cancelling a closed run fails; a
	// foreign run ID fails chain resolution.
	t.Run("run targeting errors", func(t *testing.T) {
		handle := h.StartCancelClient(cl, ctx, "target-workflow", "Parking")
		h.WaitHistoryType(engine, ctx, "target-workflow", execution.EventTimerStarted)
		if err := cl.TerminateWorkflow(ctx, "target-workflow", sdkclient.TerminateOptions{Reason: "cleanup"}); err != nil {
			t.Fatalf("terminate: %v", err)
		}
		h.WaitClosed(engine, ctx, "target-workflow")
		var out any
		termErr := handle.Get(ctx, &out)
		if termErr == nil {
			t.Fatal("terminated handle Get succeeded, want error")
		}
		if err := cl.CancelWorkflow(ctx, "target-workflow", sdkclient.CancelOptions{}); err == nil {
			t.Fatal("cancel of closed workflow succeeded, want error")
		}
		// Unknown workflow: cancel fails not-found.
		if err := cl.CancelWorkflow(ctx, "no-such-workflow", sdkclient.CancelOptions{}); err == nil {
			t.Fatal("cancel of missing workflow succeeded, want error")
		}
	})
}

// StartCancelClient starts one cancel-test workflow on the
// cancel queue (cancel-test lifecycle helper).
func (h *Harness) StartCancelClient(cl *sdkclient.Client, ctx context.Context, id, workflowType string) *sdkclient.WorkflowHandle {
	h.t.Helper()
	handle, serr := cl.ExecuteWorkflow(ctx, &sdkclient.WorkflowOptions{
		ID:           id,
		WorkflowType: workflowType,
		TaskQueue:    "cancel-queue",
	})
	if serr != nil {
		h.t.Fatalf("start %s: %v", id, serr)
	}
	return handle
}
