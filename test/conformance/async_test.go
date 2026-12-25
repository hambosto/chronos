//go:build integration

package conformance_test

import (
	"context"
	"errors"
	"fmt"
	"net"
	"testing"
	"time"

	"github.com/hambosto/chronos/sdk/activity"
	sdkclient "github.com/hambosto/chronos/sdk/client"
	"github.com/hambosto/chronos/sdk/converter"
	"github.com/hambosto/chronos/sdk/worker"
	"github.com/hambosto/chronos/sdk/workflow"
)

// errAsyncBoom is the async-failure scenario payload source.
var errAsyncBoom = errors.New("async boom")

// TestConformance_A04_async proves async completion by task
// token (A04): a worker returning ErrCompletionPending leaves
// the attempt for an external process to finish by token or
// by ID; double completion is rejected with history
// unchanged, and late completion on a closed workflow is
// rejected safely.
func TestConformance_A04_async(t *testing.T) {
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
		Identity:  "async-test",
	})
	if err != nil {
		t.Fatalf("client New: %v", err)
	}
	defer func() { _ = cl.Close() }()

	// --- Token path: worker returns ErrCompletionPending; the
	// test (external process) polls the token and completes.
	pendingSeen := make(chan struct{}, 1)
	w, err := worker.New(cl, "async-queue", worker.Options{Identity: "async-worker"})
	if err != nil {
		t.Fatalf("worker New: %v", err)
	}
	if err := w.RegisterWorkflow("AsyncCharge", func(wctx workflow.Context, input any) (any, error) {
		ctx2 := workflow.WithActivityOptions(wctx, &workflow.ActivityOptions{
			ActivityID:          "async-act",
			StartToCloseTimeout: 30 * time.Second,
		})
		result, err := workflow.ExecuteActivity(ctx2, "PendingAct", input).Get(wctx)
		if err != nil {
			return nil, err
		}
		return fmt.Sprintf("async:%v", result), nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := w.RegisterActivity("PendingAct", func(_ context.Context, _ any) (any, error) {
		pendingSeen <- struct{}{}
		return nil, activity.ErrCompletionPending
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
	handle, err := cl.ExecuteWorkflow(ctx, &sdkclient.WorkflowOptions{
		ID:           "async-1",
		TaskQueue:    "async-queue",
		WorkflowType: "AsyncCharge",
		Args:         []any{"in"},
		RequestID:    "async-req-1",
	})
	if err != nil {
		t.Fatalf("execute async: %v", err)
	}
	select {
	case <-pendingSeen:
	case <-time.After(30 * time.Second):
		t.Fatal("worker never returned ErrCompletionPending")
	}
	// The attempt is still running: a second poller would get
	// nothing (lease held), so complete with the token the
	// worker poll used — recovered via a manual poll in the
	// by-ID scenarios below; here complete by ID with run ID.
	// First prove by-ID works with the current-run resolution.
	donePayload, err := converter.NewJSONConverter().ToPayload("external-done")
	if err != nil {
		t.Fatal(err)
	}
	if err := cl.CompleteActivityByID(ctx, "async-1", "async-act", "", donePayload); err != nil {
		t.Fatalf("complete by ID: %v", err)
	}
	var result string
	getCtx, getCancel := context.WithTimeout(ctx, 30*time.Second)
	defer getCancel()
	if err := handle.Get(getCtx, &result); err != nil {
		t.Fatalf("async get: %v", err)
	}
	if result != "async:external-done" {
		t.Errorf("async result = %q, want %q", result, "async:external-done")
	}
	// Double completion rejected, history unchanged.
	beforeHistory, err := cl.GetHistory(ctx, "async-1")
	if err != nil {
		t.Fatal(err)
	}
	if err := cl.CompleteActivityByID(ctx, "async-1", "async-act", "", donePayload); err == nil {
		t.Error("second by-ID completion accepted, want rejection")
	}
	failPayload, err := converter.NewJSONConverter().ToFailure(errAsyncBoom)
	if err != nil {
		t.Fatal(err)
	}
	if err := cl.FailActivityByID(ctx, "async-1", "async-act", "", failPayload); err == nil {
		t.Error("late by-ID fail after complete accepted, want rejection")
	}
	afterHistory, err := cl.GetHistory(ctx, "async-1")
	if err != nil {
		t.Fatal(err)
	}
	if len(afterHistory) != len(beforeHistory) {
		t.Errorf("history changed by rejected completions: %d -> %d events",
			len(beforeHistory), len(afterHistory))
	}

	// --- Token path with explicit polling (workflow-only
	// worker on an isolated queue; run ID pinned).
	mw, err := worker.New(cl, "asynctok-queue", worker.Options{Identity: "asynctok-worker"})
	if err != nil {
		t.Fatalf("token worker New: %v", err)
	}
	if err := mw.RegisterWorkflow("AsyncToken", func(wctx workflow.Context, input any) (any, error) {
		ctx2 := workflow.WithActivityOptions(wctx, &workflow.ActivityOptions{
			ActivityID:          "tok-act",
			StartToCloseTimeout: 30 * time.Second,
		})
		result, err := workflow.ExecuteActivity(ctx2, "TokAct", input).Get(wctx)
		if err != nil {
			return nil, err
		}
		return fmt.Sprintf("tok:%v", result), nil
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
			t.Error("token worker did not stop")
		}
	})
	tokenHandle, err := cl.ExecuteWorkflow(ctx, &sdkclient.WorkflowOptions{
		ID:           "asynctok-1",
		TaskQueue:    "asynctok-queue",
		WorkflowType: "AsyncToken",
		Args:         []any{"in"},
		RequestID:    "asynctok-req-1",
	})
	if err != nil {
		t.Fatalf("execute token: %v", err)
	}
	pollCtx, pollCancel := context.WithTimeout(ctx, 30*time.Second)
	defer pollCancel()
	task, err := cl.PollActivityTask(pollCtx, "asynctok-queue", "asynctok-poller", 30*time.Second)
	if err != nil {
		t.Fatalf("poll token activity: %v", err)
	}
	tokenDone, err := converter.NewJSONConverter().ToPayload("by-token")
	if err != nil {
		t.Fatal(err)
	}
	if err := cl.CompleteActivity(ctx, task.Token, tokenDone); err != nil {
		t.Fatalf("complete by token: %v", err)
	}
	if err := cl.CompleteActivityByID(ctx, "asynctok-1", "tok-act", task.RunID, tokenDone); err == nil {
		t.Error("second completion with explicit run ID accepted, want rejection")
	}
	var tokenResult string
	tokenCtx, tokenCancel := context.WithTimeout(ctx, 30*time.Second)
	defer tokenCancel()
	if err := tokenHandle.Get(tokenCtx, &tokenResult); err != nil {
		t.Fatalf("token get: %v", err)
	}
	if tokenResult != "tok:by-token" {
		t.Errorf("token result = %q, want %q", tokenResult, "tok:by-token")
	}
	// Late completion against the closed workflow is rejected
	// safely (no event, no error beyond the precondition).
	if err := cl.CompleteActivity(ctx, task.Token, tokenDone); err == nil {
		t.Error("late token completion on closed workflow accepted, want rejection")
	}

	// --- By-ID failure with run ID: external fail drives the
	// workflow's ActivityError path (isolated queue so the
	// pending-worker above cannot claim the attempt).
	fw, err := worker.New(cl, "asyncfail-queue", worker.Options{Identity: "asyncfail-worker"})
	if err != nil {
		t.Fatalf("asyncfail worker New: %v", err)
	}
	if err := fw.RegisterWorkflow("AsyncCharge", func(wctx workflow.Context, input any) (any, error) {
		ctx2 := workflow.WithActivityOptions(wctx, &workflow.ActivityOptions{
			ActivityID:          "async-act",
			StartToCloseTimeout: 30 * time.Second,
		})
		result, err := workflow.ExecuteActivity(ctx2, "PendingAct", input).Get(wctx)
		if err != nil {
			return nil, err
		}
		return fmt.Sprintf("async:%v", result), nil
	}); err != nil {
		t.Fatal(err)
	}
	fwDone := make(chan error, 1)
	go func() { fwDone <- fw.Run(ctx) }()
	t.Cleanup(func() {
		fw.Stop()
		select {
		case <-fwDone:
		case <-time.After(10 * time.Second):
			t.Error("asyncfail worker did not stop")
		}
	})
	failHandle, err := cl.ExecuteWorkflow(ctx, &sdkclient.WorkflowOptions{
		ID:           "asyncfail-1",
		TaskQueue:    "asyncfail-queue",
		WorkflowType: "AsyncCharge",
		Args:         []any{"in"},
		RequestID:    "asyncfail-req-1",
	})
	if err != nil {
		t.Fatalf("execute asyncfail: %v", err)
	}
	pollCtx2, pollCancel2 := context.WithTimeout(ctx, 30*time.Second)
	defer pollCancel2()
	failTask, err := cl.PollActivityTask(pollCtx2, "asyncfail-queue", "asyncfail-poller", 30*time.Second)
	if err != nil {
		t.Fatalf("poll asyncfail activity: %v", err)
	}
	if err := cl.FailActivity(ctx, failTask.Token, failPayload); err != nil {
		t.Fatalf("fail by token: %v", err)
	}
	var failResult string
	failCtx, failCancel := context.WithTimeout(ctx, 30*time.Second)
	defer failCancel()
	if err := failHandle.Get(failCtx, &failResult); err == nil {
		t.Error("asyncfail workflow Get returned nil error, want activity failure")
	}
	if err := cl.FailActivityByID(ctx, "asyncfail-1", "async-act", failTask.RunID, failPayload); err == nil {
		t.Error("late by-ID fail on closed workflow accepted, want rejection")
	}
}
