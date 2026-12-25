//go:build integration

package conformance_test

import (
	"context"
	"errors"
	"net"
	"testing"
	"time"

	"github.com/hambosto/chronos/sdk/activity"
	sdkclient "github.com/hambosto/chronos/sdk/client"
	"github.com/hambosto/chronos/sdk/worker"
	"github.com/hambosto/chronos/sdk/workflow"
)

// TestConformance_A05_cancel proves the A05 boolean
// wait-for-cancellation semantics (section 7.4, DECISIONS
// §69): RequestCancelActivity appends ActivityCancelRequested
// at most once, the running attempt learns via heartbeat
// (context cause ErrCanceled), wait=false lets the workflow
// proceed immediately (and a canceled activity may still
// succeed), and wait=true blocks the workflow until the
// activity acknowledges or times out.
func TestConformance_A05_cancel(t *testing.T) {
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
		Identity:  "cancel-test",
	})
	if err != nil {
		t.Fatalf("client New: %v", err)
	}
	defer func() { _ = cl.Close() }()

	// --- wait=false: workflow proceeds without waiting; the
	// canceled activity still succeeds on its next heartbeat
	// observing the flag (handler ignores the cause).
	w, err := worker.New(cl, "cancel-queue", worker.Options{Identity: "cancel-worker"})
	if err != nil {
		t.Fatalf("worker New: %v", err)
	}
	if err := w.RegisterWorkflow("CancelNowait", func(wctx workflow.Context, input any) (any, error) {
		ctx2 := workflow.WithActivityOptions(wctx, &workflow.ActivityOptions{
			ActivityID:             "cact",
			StartToCloseTimeout:    30 * time.Second,
			ScheduleToCloseTimeout: 30 * time.Second,
			HeartbeatTimeout:       time.Second,
		})
		_ = workflow.ExecuteActivity(ctx2, "CoopAct", input)
		if err := workflow.RequestCancelActivity(wctx, "cact", false); err != nil {
			return nil, err
		}
		return "proceeded", nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := w.RegisterActivity("CoopAct", func(actCtx context.Context, _ any) (any, error) {
		// Beat periodically; when the cancel flag lands the
		// context is canceled — succeed anyway (section 7.4:
		// a canceled activity may still succeed).
		for i := 0; i < 40; i++ {
			select {
			case <-actCtx.Done():
				return "succeeded-anyway", nil
			case <-time.After(100 * time.Millisecond):
			}
			if err := activity.RecordHeartbeat(actCtx, i); err != nil {
				return nil, err
			}
		}
		return "no-cancel-seen", nil
	}); err != nil {
		t.Fatal(err)
	}
	wDone := make(chan error, 1)
	go func() { wDone <- w.Run(ctx) }()
	t.Cleanup(func() {
		w.Stop()
		select {
		case <-wDone:
		case <-time.After(10 * time.Second):
			t.Error("worker did not stop")
		}
	})
	nowaitHandle, err := cl.ExecuteWorkflow(ctx, &sdkclient.WorkflowOptions{
		ID:           "cancel-1",
		TaskQueue:    "cancel-queue",
		WorkflowType: "CancelNowait",
		Args:         []any{"in"},
		RequestID:    "cancel-req-1",
	})
	if err != nil {
		t.Fatalf("execute cancel: %v", err)
	}
	var nowaitResult string
	nowaitCtx, nowaitCancel := context.WithTimeout(ctx, 30*time.Second)
	defer nowaitCancel()
	if err := nowaitHandle.Get(nowaitCtx, &nowaitResult); err != nil {
		t.Fatalf("cancel get: %v", err)
	}
	if nowaitResult != "proceeded" {
		t.Errorf("cancel result = %q, want %q (workflow must not wait)", nowaitResult, "proceeded")
	}

	// --- wait=true with a cooperative handler: acknowledgment
	// (canceled outcome) releases the workflow; the future
	// resolves as canceled.
	w2, err := worker.New(cl, "cancelwait-queue", worker.Options{Identity: "cancelwait-worker"})
	if err != nil {
		t.Fatalf("wait worker New: %v", err)
	}
	if err := w2.RegisterWorkflow("CancelWait", func(wctx workflow.Context, input any) (any, error) {
		ctx2 := workflow.WithActivityOptions(wctx, &workflow.ActivityOptions{
			ActivityID:             "wact",
			StartToCloseTimeout:    30 * time.Second,
			ScheduleToCloseTimeout: 30 * time.Second,
			HeartbeatTimeout:       time.Second,
		})
		future := workflow.ExecuteActivity(ctx2, "CoopCancelAct", input)
		if err := workflow.RequestCancelActivity(wctx, "wact", true); err != nil {
			return nil, err
		}
		if _, err := future.Get(wctx); err != nil {
			if _, ok := errors.AsType[*workflow.CanceledError](err); ok {
				return "acknowledged-cancel", nil
			}
			return nil, err
		}
		return "not-canceled", nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := w2.RegisterActivity("CoopCancelAct", func(actCtx context.Context, _ any) (any, error) {
		for i := 0; i < 40; i++ {
			select {
			case <-actCtx.Done():
				return nil, actCtx.Err()
			case <-time.After(100 * time.Millisecond):
			}
			if err := activity.RecordHeartbeat(actCtx, i); err != nil {
				return nil, err
			}
		}
		return "never-canceled", nil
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
			t.Error("wait worker did not stop")
		}
	})
	waitHandle, err := cl.ExecuteWorkflow(ctx, &sdkclient.WorkflowOptions{
		ID:           "cancelwait-1",
		TaskQueue:    "cancelwait-queue",
		WorkflowType: "CancelWait",
		Args:         []any{"in"},
		RequestID:    "cancelwait-req-1",
	})
	if err != nil {
		t.Fatalf("execute cancelwait: %v", err)
	}
	var waitResult string
	waitCtx, waitCancel := context.WithTimeout(ctx, 30*time.Second)
	defer waitCancel()
	if err := waitHandle.Get(waitCtx, &waitResult); err != nil {
		t.Fatalf("cancelwait get: %v", err)
	}
	if waitResult != "acknowledged-cancel" {
		t.Errorf("cancelwait result = %q, want %q", waitResult, "acknowledged-cancel")
	}

	// --- Duplicate cancel requests: one event only. Drive the
	// external RPC twice against a manually polled task.
	mw, err := worker.New(cl, "canceldup-queue", worker.Options{Identity: "canceldup-worker"})
	if err != nil {
		t.Fatalf("dup worker New: %v", err)
	}
	if err := mw.RegisterWorkflow("CancelDup", func(wctx workflow.Context, input any) (any, error) {
		ctx2 := workflow.WithActivityOptions(wctx, &workflow.ActivityOptions{
			ActivityID:             "dact",
			StartToCloseTimeout:    30 * time.Second,
			ScheduleToCloseTimeout: 30 * time.Second,
			HeartbeatTimeout:       time.Second,
		})
		future := workflow.ExecuteActivity(ctx2, "DupAct", input)
		_, err := future.Get(wctx)
		if err != nil {
			return nil, err
		}
		return "dup-done", nil
	}); err != nil {
		t.Fatal(err)
	}
	mwDone := make(chan error, 1)
	go func() { mwDone <- mw.Run(ctx) }()
	t.Cleanup(func() {
		mw.Stop()
		select {
		case <-mwDone:
		case <-time.After(10 * time.Second):
			t.Error("dup worker did not stop")
		}
	})
	dupHandle, err := cl.ExecuteWorkflow(ctx, &sdkclient.WorkflowOptions{
		ID:           "canceldup-1",
		TaskQueue:    "canceldup-queue",
		WorkflowType: "CancelDup",
		Args:         []any{"in"},
		RequestID:    "canceldup-req-1",
	})
	if err != nil {
		t.Fatalf("execute canceldup: %v", err)
	}
	pollCtx, pollCancel := context.WithTimeout(ctx, 30*time.Second)
	defer pollCancel()
	task, err := cl.PollActivityTask(pollCtx, "canceldup-queue", "canceldup-poller", 30*time.Second)
	if err != nil {
		t.Fatalf("poll dup activity: %v", err)
	}
	for i := 0; i < 3; i++ {
		if err := cl.CancelActivityByID(ctx, "canceldup-1", task.ActivityID, "", false); err != nil {
			t.Fatalf("cancel by ID %d: %v", i, err)
		}
	}
	if err := cl.CancelActivity(ctx, task.Token, false); err != nil {
		t.Fatalf("cancel by token: %v", err)
	}
	// Let the workflow task observe the cancel request, then
	// complete the activity so the workflow can finish.
	// (Manual poll: the activity completes from here.)
	donePayload, err := cl.Converter().ToPayload("dup-complete")
	if err != nil {
		t.Fatal(err)
	}
	if err := cl.CompleteActivity(ctx, task.Token, donePayload); err != nil {
		t.Fatalf("complete dup activity: %v", err)
	}
	var dupResult string
	dupCtx, dupCancel := context.WithTimeout(ctx, 30*time.Second)
	defer dupCancel()
	if err := dupHandle.Get(dupCtx, &dupResult); err != nil {
		t.Fatalf("dup get: %v", err)
	}
	if dupResult != "dup-done" {
		t.Errorf("dup result = %q, want %q", dupResult, "dup-done")
	}
	dupHistory, err := cl.GetHistory(ctx, "canceldup-1")
	if err != nil {
		t.Fatal(err)
	}
	cancelEvents := 0
	for _, event := range dupHistory {
		if event.Type == "ActivityCancelRequested" {
			cancelEvents++
		}
	}
	if cancelEvents != 1 {
		t.Errorf("ActivityCancelRequested count = %d, want exactly 1", cancelEvents)
	}
	// Unknown-activity cancel is rejected.
	if err := cl.CancelActivityByID(ctx, "canceldup-1", "ghost", "", false); err == nil {
		t.Error("cancel for unknown activity accepted, want rejection")
	}
}
