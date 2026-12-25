//go:build integration

package conformance_test

import (
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"net"
	"strconv"
	"sync/atomic"
	"testing"
	"time"

	sdkclient "github.com/hambosto/chronos/sdk/client"
	"github.com/hambosto/chronos/sdk/converter"
	"github.com/hambosto/chronos/sdk/worker"
	"github.com/hambosto/chronos/sdk/workflow"
)

// errManualFailure is the manual-completion failure payload source.
var errManualFailure = errors.New("manual failure")

// TestConformance_M31_activity proves the M3.1 activity core:
// ScheduleActivity from workflow code, activity poll/complete
// through a real worker, dense history with one
// ActivityScheduled, manual poll + complete by token with
// zombie rejection, duplicate-ID rejection with no
// workflow-task reschedule on schedule, crash redelivery after
// the start-to-close lease, and replay feeding (recorded
// activity results replay without rerunning; changed activity
// type is non-determinism).
func TestConformance_M31_activity(t *testing.T) {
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
		Identity:  "activity-test",
	})
	if err != nil {
		t.Fatalf("client New: %v", err)
	}
	defer func() { _ = cl.Close() }()

	w, err := worker.New(cl, "activity-queue", worker.Options{Identity: "activity-worker"})
	if err != nil {
		t.Fatalf("worker New: %v", err)
	}
	if err := w.RegisterWorkflow("OrderCharge", func(wctx workflow.Context, input any) (any, error) {
		ctx2 := workflow.WithActivityOptions(wctx, &workflow.ActivityOptions{
			StartToCloseTimeout: 30 * time.Second,
		})
		result, err := workflow.ExecuteActivity(ctx2, "ChargeCard", input).Get(wctx)
		if err != nil {
			return nil, err
		}
		return fmt.Sprintf("charged:%v", result), nil
	}); err != nil {
		t.Fatalf("register workflow: %v", err)
	}
	if err := w.RegisterActivity("ChargeCard", func(_ context.Context, input any) (any, error) {
		return fmt.Sprintf("ok-%v", input), nil
	}); err != nil {
		t.Fatalf("register activity: %v", err)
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
		ID:           "charge-1",
		TaskQueue:    "activity-queue",
		WorkflowType: "OrderCharge",
		Args:         []any{"42"},
		RequestID:    "charge-req-1",
	})
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	var result string
	getCtx, getCancel := context.WithTimeout(ctx, 30*time.Second)
	defer getCancel()
	if err := handle.Get(getCtx, &result); err != nil {
		t.Fatalf("get: %v", err)
	}
	if result != "charged:ok-42" {
		t.Errorf("result = %q, want %q", result, "charged:ok-42")
	}
	history, err := cl.GetHistory(ctx, "charge-1")
	if err != nil {
		t.Fatalf("history: %v", err)
	}
	var scheduled, started, completed int
	lastID := int64(0)
	for _, event := range history {
		if event.EventID != lastID+1 {
			t.Errorf("history not dense at %d after %d", event.EventID, lastID)
		}
		lastID = event.EventID
		switch event.Type {
		case "ActivityScheduled":
			scheduled++
		case "ActivityStarted":
			started++
			if scheduled == 0 {
				t.Error("ActivityStarted before ActivityScheduled")
			}
		case "ActivityCompleted":
			completed++
		}
	}
	if scheduled != 1 || started != 1 || completed != 1 {
		t.Errorf("activity events scheduled=%d started=%d completed=%d, want 1/1/1", scheduled, started, completed)
	}

	// Replay: recorded history replays clean; changed type fails.
	document := map[string]any{
		"workflow_type": "OrderCharge",
		"workflow_id":   "charge-1",
	}
	replayEvents := make([]map[string]any, 0, len(history))
	for _, event := range history {
		data := event.Data.Data
		if len(data) == 0 {
			data = []byte("{}")
		}
		nanos, _ := strconv.ParseInt(event.Data.Metadata["event_time_ns"], 10, 64)
		replayEvents = append(replayEvents, map[string]any{
			"event_id":   event.EventID,
			"type":       event.Type,
			"data":       jsontext.Value(data),
			"event_time": time.Unix(0, nanos).UTC().Format(time.RFC3339Nano),
		})
	}
	document["events"] = replayEvents
	documentJSON, err := json.Marshal(document, json.Deterministic(true))
	if err != nil {
		t.Fatalf("marshal replay doc: %v", err)
	}
	replayer := worker.NewWorkflowReplayer()
	if err := replayer.RegisterWorkflow("OrderCharge", func(wctx workflow.Context, input any) (any, error) {
		ctx2 := workflow.WithActivityOptions(wctx, &workflow.ActivityOptions{
			StartToCloseTimeout: 30 * time.Second,
		})
		result, err := workflow.ExecuteActivity(ctx2, "ChargeCard", input).Get(wctx)
		if err != nil {
			return nil, err
		}
		return fmt.Sprintf("charged:%v", result), nil
	}); err != nil {
		t.Fatalf("register replay workflow: %v", err)
	}
	if err := replayer.ReplayWorkflowHistory(ctx, documentJSON); err != nil {
		t.Errorf("replay recorded history: %v", err)
	}
	changed := worker.NewWorkflowReplayer()
	if err := changed.RegisterWorkflow("OrderCharge", func(wctx workflow.Context, input any) (any, error) {
		ctx2 := workflow.WithActivityOptions(wctx, &workflow.ActivityOptions{
			StartToCloseTimeout: 30 * time.Second,
		})
		_, err := workflow.ExecuteActivity(ctx2, "WrongType", input).Get(wctx)
		return nil, err
	}); err != nil {
		t.Fatalf("register changed workflow: %v", err)
	}
	if err := changed.ReplayWorkflowHistory(ctx, documentJSON); !errors.Is(err, worker.ErrNonDeterminism) {
		t.Errorf("replay changed type err = %v, want ErrNonDeterminism", err)
	}

	// Manual poll/complete + zombie rejection on an isolated
	// queue whose worker registers the workflow only (the
	// activity loop starts only with registered activities).
	mw, err := worker.New(cl, "manual-queue", worker.Options{Identity: "manual-worker"})
	if err != nil {
		t.Fatalf("manual worker New: %v", err)
	}
	if err := mw.RegisterWorkflow("ManualCharge", func(wctx workflow.Context, input any) (any, error) {
		ctx2 := workflow.WithActivityOptions(wctx, &workflow.ActivityOptions{
			StartToCloseTimeout: 30 * time.Second,
		})
		result, err := workflow.ExecuteActivity(ctx2, "ManualAct", input).Get(wctx)
		if err != nil {
			return nil, err
		}
		return fmt.Sprintf("manual:%v", result), nil
	}); err != nil {
		t.Fatalf("register manual workflow: %v", err)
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
		ID:           "manual-1",
		TaskQueue:    "manual-queue",
		WorkflowType: "ManualCharge",
		Args:         []any{"x"},
		RequestID:    "manual-req-1",
	})
	if err != nil {
		t.Fatalf("execute manual: %v", err)
	}
	pollCtx, pollCancel := context.WithTimeout(ctx, 30*time.Second)
	defer pollCancel()
	task, err := cl.PollActivityTask(pollCtx, "manual-queue", "manual-poller", 30*time.Second)
	if err != nil {
		t.Fatalf("poll activity: %v", err)
	}
	if len(task.Token) == 0 || task.ActivityType != "ManualAct" || task.Attempt != 1 {
		t.Fatalf("manual task = %+v", task)
	}
	donePayload, err := converter.NewJSONConverter().ToPayload("done")
	if err != nil {
		t.Fatal(err)
	}
	if err := cl.CompleteActivity(ctx, task.Token, donePayload); err != nil {
		t.Fatalf("manual complete: %v", err)
	}
	if err := cl.CompleteActivity(ctx, task.Token, donePayload); err == nil {
		t.Error("zombie second complete accepted, want rejection")
	}
	failPayload, err := converter.NewJSONConverter().ToFailure(errManualFailure)
	if err != nil {
		t.Fatal(err)
	}
	if err := cl.FailActivity(ctx, task.Token, failPayload); err == nil {
		t.Error("late fail after complete accepted, want rejection")
	}
	if err := cl.CompleteActivity(ctx, []byte(`{}`), donePayload); err == nil {
		t.Error("complete with forged token accepted, want rejection")
	}
	var manualResult string
	manualCtx, manualCancel := context.WithTimeout(ctx, 30*time.Second)
	defer manualCancel()
	if err := manualHandle.Get(manualCtx, &manualResult); err != nil {
		t.Fatalf("manual get: %v", err)
	}
	if manualResult != "manual:done" {
		t.Errorf("manual result = %q, want %q", manualResult, "manual:done")
	}

	// Duplicate activity ID rejected; scheduling does not
	// reschedule a workflow task (the activity completion
	// drives the next task).
	if _, err := cl.ExecuteWorkflow(ctx, &sdkclient.WorkflowOptions{
		ID:           "dup-1",
		TaskQueue:    "dup-queue",
		WorkflowType: "OrderCharge",
		Args:         []any{"y"},
		RequestID:    "dup-req-1",
	}); err != nil {
		t.Fatalf("execute dup: %v", err)
	}
	wtCtx, wtCancel := context.WithTimeout(ctx, 30*time.Second)
	defer wtCancel()
	wt, err := cl.PollWorkflowTask(wtCtx, "dup-queue", "dup-poller", 30*time.Second)
	if err != nil || len(wt.Token) == 0 {
		t.Fatalf("poll workflow task: %v token=%d", err, len(wt.Token))
	}
	scheduleAttrs := []byte(`{"activity_id":"a1","activity_type":"ChargeCard","task_queue":"dup-queue","input":"y","start_to_close_timeout_ns":30000000000,"schedule_to_close_timeout_ns":0,"schedule_to_start_timeout_ns":0,"heartbeat_timeout_ns":0,"retry_policy":null,"priority":3}`)
	dupCmd := sdkclient.Command{
		Kind: "ScheduleActivity",
		Result: converter.Payload{
			Metadata: map[string]string{"encoding": "json"},
			Data:     scheduleAttrs,
		},
	}
	if err := cl.CompleteWorkflowTask(ctx, wt.Token, []sdkclient.Command{
		dupCmd,
		dupCmd,
	}); err == nil {
		t.Error("duplicate activity ID in one batch accepted, want rejection")
	}
	if err := cl.CompleteWorkflowTask(ctx, wt.Token, []sdkclient.Command{dupCmd}); err != nil {
		t.Fatalf("single schedule completion: %v", err)
	}
	emptyWt, err := cl.PollWorkflowTask(ctx, "dup-queue", "dup-poller", 2*time.Second)
	if err != nil {
		t.Fatalf("poll after schedule: %v", err)
	}
	if len(emptyWt.Token) != 0 {
		t.Error("workflow task rescheduled immediately after ScheduleActivity, want none")
	}

	// Crash redelivery: first worker claims then dies
	// mid-activity (handler blocked past stop); a fresh worker
	// reclaims after the start-to-close lease and completes.
	release := make(chan struct{})
	var crashCalls atomic.Int32
	startedCrash := make(chan struct{}, 1)
	cw1, err := worker.New(cl, "crash-queue", worker.Options{Identity: "crash-worker-1"})
	if err != nil {
		t.Fatalf("crash worker1 New: %v", err)
	}
	if err := cw1.RegisterWorkflow("CrashCharge", func(wctx workflow.Context, input any) (any, error) {
		ctx2 := workflow.WithActivityOptions(wctx, &workflow.ActivityOptions{
			StartToCloseTimeout: time.Second,
			RetryPolicy: &workflow.RetryPolicy{
				InitialInterval: 100 * time.Millisecond,
				MaximumAttempts: 5,
			},
		})
		result, err := workflow.ExecuteActivity(ctx2, "CrashAct", input).Get(wctx)
		if err != nil {
			return nil, err
		}
		return fmt.Sprintf("crash:%v", result), nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := cw1.RegisterActivity("CrashAct", func(_ context.Context, _ any) (any, error) {
		if crashCalls.Add(1) == 1 {
			startedCrash <- struct{}{}
			<-release
			return "late", nil
		}
		return "recovered", nil
	}); err != nil {
		t.Fatal(err)
	}
	cw1Done := make(chan error, 1)
	go func() { cw1Done <- cw1.Run(ctx) }()
	crashHandle, err := cl.ExecuteWorkflow(ctx, &sdkclient.WorkflowOptions{
		ID:           "crash-1",
		TaskQueue:    "crash-queue",
		WorkflowType: "CrashCharge",
		Args:         []any{"z"},
		RequestID:    "crash-req-1",
	})
	if err != nil {
		t.Fatalf("execute crash: %v", err)
	}
	select {
	case <-startedCrash:
	case <-time.After(30 * time.Second):
		t.Fatal("crash activity never started")
	}
	cw1.Stop()
	cw2, err := worker.New(cl, "crash-queue", worker.Options{Identity: "crash-worker-2"})
	if err != nil {
		t.Fatalf("crash worker2 New: %v", err)
	}
	if err := cw2.RegisterWorkflow("CrashCharge", func(wctx workflow.Context, input any) (any, error) {
		ctx2 := workflow.WithActivityOptions(wctx, &workflow.ActivityOptions{
			StartToCloseTimeout: time.Second,
			RetryPolicy: &workflow.RetryPolicy{
				InitialInterval: 100 * time.Millisecond,
				MaximumAttempts: 5,
			},
		})
		result, err := workflow.ExecuteActivity(ctx2, "CrashAct", input).Get(wctx)
		if err != nil {
			return nil, err
		}
		return fmt.Sprintf("crash:%v", result), nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := cw2.RegisterActivity("CrashAct", func(_ context.Context, _ any) (any, error) {
		if crashCalls.Add(1) == 1 {
			startedCrash <- struct{}{}
			<-release
			return "late", nil
		}
		return "recovered", nil
	}); err != nil {
		t.Fatal(err)
	}
	cw2Done := make(chan error, 1)
	go func() { cw2Done <- cw2.Run(ctx) }()
	t.Cleanup(func() {
		cw2.Stop()
		select {
		case <-cw2Done:
		case <-time.After(10 * time.Second):
			t.Error("crash worker2 did not stop")
		}
	})
	var crashResult string
	crashCtx, crashCancel := context.WithTimeout(ctx, 60*time.Second)
	defer crashCancel()
	if err := crashHandle.Get(crashCtx, &crashResult); err != nil {
		t.Fatalf("crash get: %v", err)
	}
	if crashResult != "crash:recovered" {
		t.Errorf("crash result = %q, want %q", crashResult, "crash:recovered")
	}
	if calls := crashCalls.Load(); calls < 2 {
		t.Errorf("crash handler calls = %d, want >= 2 (redelivery)", calls)
	}
	close(release)
	select {
	case <-cw1Done:
	case <-time.After(10 * time.Second):
		t.Error("crash worker1 did not stop")
	}
}
