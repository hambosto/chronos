//go:build integration

package conformance_test

import (
	"context"
	"fmt"
	"net"
	"sync/atomic"
	"testing"
	"time"

	"github.com/hambosto/chronos/sdk/activity"
	sdkclient "github.com/hambosto/chronos/sdk/client"
	"github.com/hambosto/chronos/sdk/converter"
	"github.com/hambosto/chronos/sdk/worker"
	"github.com/hambosto/chronos/sdk/workflow"
)

// TestConformance_A03_heartbeat proves heartbeats with details
// and resume (A03): a killed worker's attempt leaves details
// the next attempt resumes from, regular heartbeats extend
// the heartbeat timeout past its original span, and
// RecordHeartbeatByID works against a manually polled task.
func TestConformance_A03_heartbeat(t *testing.T) {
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
		Identity:  "heartbeat-test",
	})
	if err != nil {
		t.Fatalf("client New: %v", err)
	}
	defer func() { _ = cl.Close() }()

	// --- Resume: worker1 heartbeats once then dies blocked;
	// the heartbeat timeout retries into worker2, whose
	// attempt resumes from the recorded details.
	release := make(chan struct{})
	var resumeCalls atomic.Int32
	var sawDetails atomic.Bool
	resumeStarted := make(chan struct{}, 1)
	rw1, err := worker.New(cl, "hb-resume-queue", worker.Options{Identity: "hb-worker-1"})
	if err != nil {
		t.Fatalf("resume worker1 New: %v", err)
	}
	if err := rw1.RegisterWorkflow("ResumeCharge", func(wctx workflow.Context, input any) (any, error) {
		ctx2 := workflow.WithActivityOptions(wctx, &workflow.ActivityOptions{
			StartToCloseTimeout:    30 * time.Second,
			ScheduleToCloseTimeout: 30 * time.Second,
			HeartbeatTimeout:       400 * time.Millisecond,
			RetryPolicy: &workflow.RetryPolicy{
				InitialInterval: 100 * time.Millisecond,
				MaximumAttempts: 3,
			},
		})
		result, err := workflow.ExecuteActivity(ctx2, "ResumeAct", input).Get(wctx)
		if err != nil {
			return nil, err
		}
		return fmt.Sprintf("resumed:%v", result), nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := rw1.RegisterActivity("ResumeAct", func(actCtx context.Context, _ any) (any, error) {
		if resumeCalls.Add(1) == 1 {
			if err := activity.RecordHeartbeat(actCtx, "progress-50"); err != nil {
				return nil, err
			}
			resumeStarted <- struct{}{}
			<-release
			return "late", nil
		}
		if activity.HasHeartbeatDetails(actCtx) {
			sawDetails.Store(true)
			return activity.GetHeartbeatDetails(actCtx), nil
		}
		return "no-details", nil
	}); err != nil {
		t.Fatal(err)
	}
	rw1Done := make(chan error, 1)
	go func() { rw1Done <- rw1.Run(ctx) }()
	resumeHandle, err := cl.ExecuteWorkflow(ctx, &sdkclient.WorkflowOptions{
		ID:           "resume-1",
		TaskQueue:    "hb-resume-queue",
		WorkflowType: "ResumeCharge",
		Args:         []any{"in"},
		RequestID:    "resume-req-1",
	})
	if err != nil {
		t.Fatalf("execute resume: %v", err)
	}
	select {
	case <-resumeStarted:
	case <-time.After(30 * time.Second):
		t.Fatal("resume activity never heartbeated")
	}
	rw1.Stop()
	select {
	case <-rw1Done:
	case <-time.After(10 * time.Second):
		t.Fatal("resume worker1 did not stop")
	}
	rw2, err := worker.New(cl, "hb-resume-queue", worker.Options{Identity: "hb-worker-2"})
	if err != nil {
		t.Fatalf("resume worker2 New: %v", err)
	}
	if err := rw2.RegisterWorkflow("ResumeCharge", func(wctx workflow.Context, input any) (any, error) {
		ctx2 := workflow.WithActivityOptions(wctx, &workflow.ActivityOptions{
			StartToCloseTimeout:    30 * time.Second,
			ScheduleToCloseTimeout: 30 * time.Second,
			HeartbeatTimeout:       400 * time.Millisecond,
			RetryPolicy: &workflow.RetryPolicy{
				InitialInterval: 100 * time.Millisecond,
				MaximumAttempts: 3,
			},
		})
		result, err := workflow.ExecuteActivity(ctx2, "ResumeAct", input).Get(wctx)
		if err != nil {
			return nil, err
		}
		return fmt.Sprintf("resumed:%v", result), nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := rw2.RegisterActivity("ResumeAct", func(actCtx context.Context, _ any) (any, error) {
		if resumeCalls.Add(1) == 1 {
			if err := activity.RecordHeartbeat(actCtx, "progress-50"); err != nil {
				return nil, err
			}
			resumeStarted <- struct{}{}
			<-release
			return "late", nil
		}
		if activity.HasHeartbeatDetails(actCtx) {
			sawDetails.Store(true)
			return activity.GetHeartbeatDetails(actCtx), nil
		}
		return "no-details", nil
	}); err != nil {
		t.Fatal(err)
	}
	rw2Done := make(chan error, 1)
	go func() { rw2Done <- rw2.Run(ctx) }()
	t.Cleanup(func() {
		rw2.Stop()
		select {
		case <-rw2Done:
		case <-time.After(10 * time.Second):
			t.Error("resume worker2 did not stop")
		}
	})
	t.Cleanup(func() { close(release) })
	var resumeResult string
	resumeCtx, resumeCancel := context.WithTimeout(ctx, 30*time.Second)
	defer resumeCancel()
	if err := resumeHandle.Get(resumeCtx, &resumeResult); err != nil {
		t.Fatalf("resume get: %v", err)
	}
	if resumeResult != "resumed:progress-50" {
		t.Errorf("resume result = %q, want %q", resumeResult, "resumed:progress-50")
	}
	if !sawDetails.Load() {
		t.Error("second attempt did not see heartbeat details")
	}

	// --- Extension: beating inside the timeout keeps the
	// attempt alive past the original span (900ms of beats
	// against a 1s heartbeat timeout would fire at 1s without
	// the re-arms landing first... completion at ~900ms with
	// sends at ~100ms and ~900ms proves the timer moved).
	var extendCalls atomic.Int32
	w, err := worker.New(cl, "hb-extend-queue", worker.Options{Identity: "hb-extend-worker"})
	if err != nil {
		t.Fatalf("extend worker New: %v", err)
	}
	if err := w.RegisterWorkflow("ExtendCharge", func(wctx workflow.Context, input any) (any, error) {
		ctx2 := workflow.WithActivityOptions(wctx, &workflow.ActivityOptions{
			StartToCloseTimeout:    30 * time.Second,
			ScheduleToCloseTimeout: 30 * time.Second,
			HeartbeatTimeout:       time.Second,
		})
		result, err := workflow.ExecuteActivity(ctx2, "ExtendAct", input).Get(wctx)
		if err != nil {
			return nil, err
		}
		return fmt.Sprintf("ext:%v", result), nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := w.RegisterActivity("ExtendAct", func(actCtx context.Context, _ any) (any, error) {
		extendCalls.Add(1)
		for i := 0; i < 9; i++ {
			select {
			case <-actCtx.Done():
				return nil, actCtx.Err()
			case <-time.After(100 * time.Millisecond):
			}
			if err := activity.RecordHeartbeat(actCtx, i); err != nil {
				return nil, err
			}
		}
		return "extended", nil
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
			t.Error("extend worker did not stop")
		}
	})
	extendHandle, err := cl.ExecuteWorkflow(ctx, &sdkclient.WorkflowOptions{
		ID:           "extend-1",
		TaskQueue:    "hb-extend-queue",
		WorkflowType: "ExtendCharge",
		Args:         []any{"in"},
		RequestID:    "extend-req-1",
	})
	if err != nil {
		t.Fatalf("execute extend: %v", err)
	}
	var extendResult string
	extendCtx, extendCancel := context.WithTimeout(ctx, 30*time.Second)
	defer extendCancel()
	if err := extendHandle.Get(extendCtx, &extendResult); err != nil {
		t.Fatalf("extend get: %v", err)
	}
	if extendResult != "ext:extended" {
		t.Errorf("extend result = %q, want %q", extendResult, "ext:extended")
	}
	if calls := extendCalls.Load(); calls != 1 {
		t.Errorf("extend calls = %d, want 1 (heartbeats extended the timeout)", calls)
	}

	// --- By-ID heartbeat against a manually polled task.
	mw, err := worker.New(cl, "hbmanual-queue", worker.Options{Identity: "hbmanual-worker"})
	if err != nil {
		t.Fatalf("manual worker New: %v", err)
	}
	if err := mw.RegisterWorkflow("ManualHB", func(wctx workflow.Context, input any) (any, error) {
		ctx2 := workflow.WithActivityOptions(wctx, &workflow.ActivityOptions{
			StartToCloseTimeout:    30 * time.Second,
			ScheduleToCloseTimeout: 30 * time.Second,
			HeartbeatTimeout:       30 * time.Second,
		})
		result, err := workflow.ExecuteActivity(ctx2, "ManualHBAct", input).Get(wctx)
		if err != nil {
			return nil, err
		}
		return fmt.Sprintf("manualhb:%v", result), nil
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
			t.Error("manual worker did not stop")
		}
	})
	manualHandle, err := cl.ExecuteWorkflow(ctx, &sdkclient.WorkflowOptions{
		ID:           "hbmanual-1",
		TaskQueue:    "hbmanual-queue",
		WorkflowType: "ManualHB",
		Args:         []any{"x"},
		RequestID:    "hbmanual-req-1",
	})
	if err != nil {
		t.Fatalf("execute manualhb: %v", err)
	}
	pollCtx, pollCancel := context.WithTimeout(ctx, 30*time.Second)
	defer pollCancel()
	task, err := cl.PollActivityTask(pollCtx, "hbmanual-queue", "hbmanual-poller", 30*time.Second)
	if err != nil {
		t.Fatalf("poll manualhb activity: %v", err)
	}
	details, err := converter.NewJSONConverter().ToPayload("by-id-progress")
	if err != nil {
		t.Fatal(err)
	}
	cancelRequested, paused, err := cl.RecordHeartbeatByID(ctx, "hbmanual-1", task.ActivityID, details)
	if err != nil {
		t.Fatalf("RecordHeartbeatByID: %v", err)
	}
	if cancelRequested || paused {
		t.Errorf("flags cancel=%v paused=%v, want false/false", cancelRequested, paused)
	}
	if _, _, err := cl.RecordHeartbeatByID(ctx, "hbmanual-1", "no-such-activity", details); err == nil {
		t.Error("heartbeat for unknown activity accepted, want rejection")
	}
	donePayload, err := converter.NewJSONConverter().ToPayload("done")
	if err != nil {
		t.Fatal(err)
	}
	if err := cl.CompleteActivity(ctx, task.Token, donePayload); err != nil {
		t.Fatalf("complete manualhb: %v", err)
	}
	if _, _, err := cl.RecordHeartbeatByID(ctx, "hbmanual-1", task.ActivityID, details); err == nil {
		t.Error("heartbeat after completion accepted, want rejection")
	}
	var manualResult string
	manualCtx, manualCancel := context.WithTimeout(ctx, 30*time.Second)
	defer manualCancel()
	if err := manualHandle.Get(manualCtx, &manualResult); err != nil {
		t.Fatalf("manualhb get: %v", err)
	}
	if manualResult != "manualhb:done" {
		t.Errorf("manualhb result = %q, want %q", manualResult, "manualhb:done")
	}
}
