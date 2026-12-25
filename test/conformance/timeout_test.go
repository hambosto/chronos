//go:build integration

package conformance_test

import (
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"net"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"github.com/hambosto/chronos/internal/bootstrap"
	"github.com/hambosto/chronos/internal/configuration"
	"github.com/hambosto/chronos/sdk/client"
	sdkclient "github.com/hambosto/chronos/sdk/client"
	"github.com/hambosto/chronos/sdk/converter"
	"github.com/hambosto/chronos/sdk/worker"
	"github.com/hambosto/chronos/sdk/workflow"
)

// TestConformance_A02_timeouts proves the four activity
// timeouts (A02, Appendix B) through the durable timer
// processor: schedule-to-start (non-retryable terminal),
// start-to-close (retryable timeout), schedule-to-close
// (overall terminal), heartbeat (retryable, then terminal on
// exhaustion), plus schedule-time validation and the
// start-to-close default from schedule-to-close.
func TestConformance_A02_timeouts(t *testing.T) {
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
		Identity:  "timeout-test",
	})
	if err != nil {
		t.Fatalf("client New: %v", err)
	}
	defer func() { _ = cl.Close() }()

	// --- Schedule-to-start: queued activity never dispatched
	// (workflow-only worker, no activity loop) times out
	// terminally and non-retryably.
	stsWorker, err := worker.New(cl, "sts-queue", worker.Options{Identity: "sts-worker"})
	if err != nil {
		t.Fatalf("sts worker New: %v", err)
	}
	if err := stsWorker.RegisterWorkflow("STSTimeout", func(wctx workflow.Context, input any) (any, error) {
		ctx2 := workflow.WithActivityOptions(wctx, &workflow.ActivityOptions{
			ScheduleToStartTimeout: 300 * time.Millisecond,
			StartToCloseTimeout:    30 * time.Second,
		})
		_, err := workflow.ExecuteActivity(ctx2, "NeverDispatched", input).Get(wctx)
		return nil, err
	}); err != nil {
		t.Fatal(err)
	}
	stsDone := make(chan error, 1)
	go func() { stsDone <- stsWorker.Run(ctx) }()
	t.Cleanup(func() {
		stsWorker.Stop()
		select {
		case <-stsDone:
		case <-time.After(10 * time.Second):
			t.Error("sts worker did not stop")
		}
	})
	stsHandle, err := cl.ExecuteWorkflow(ctx, &sdkclient.WorkflowOptions{
		ID:           "sts-1",
		TaskQueue:    "sts-queue",
		WorkflowType: "STSTimeout",
		Args:         []any{"in"},
		RequestID:    "sts-req-1",
	})
	if err != nil {
		t.Fatalf("execute sts: %v", err)
	}
	var stsResult string
	stsCtx, stsCancel := context.WithTimeout(ctx, 30*time.Second)
	defer stsCancel()
	if err := stsHandle.Get(stsCtx, &stsResult); err == nil {
		t.Error("sts workflow Get returned nil error, want timeout failure")
	}
	stsHistory, err := cl.GetHistory(ctx, "sts-1")
	if err != nil {
		t.Fatal(err)
	}
	stsTimedOut, stsStarted := 0, 0
	stsKind, stsState := "", ""
	for _, event := range stsHistory {
		switch event.Type {
		case "ActivityStarted":
			stsStarted++
		case "ActivityTimedOut":
			stsTimedOut++
			var attrs struct {
				Failure    jsontext.Value `json:"failure"`
				RetryState string         `json:"retry_state"`
			}
			if err := json.Unmarshal(event.Data.Data, &attrs); err == nil {
				stsState = attrs.RetryState
				var failure struct {
					Kind string `json:"kind"`
				}
				if err := json.Unmarshal(attrs.Failure, &failure); err == nil {
					stsKind = failure.Kind
				}
			}
		}
	}
	if stsTimedOut != 1 || stsKind != "SCHEDULE_TO_START" || stsState != "timeout" || stsStarted != 0 {
		t.Errorf("sts timedOut=%d kind=%q state=%q started=%d, want 1/SCHEDULE_TO_START/timeout/0",
			stsTimedOut, stsKind, stsState, stsStarted)
	}

	// --- Shared worker for dispatch-driven timeouts.
	var stcCalls atomic.Int32
	sctoRelease := make(chan struct{})
	sctoStarted := make(chan struct{}, 1)
	var hbCalls atomic.Int32
	hbRelease := make(chan struct{})
	var hbExhaustCalls atomic.Int32

	w, err := worker.New(cl, "timeout-queue", worker.Options{Identity: "timeout-worker"})
	if err != nil {
		t.Fatalf("worker New: %v", err)
	}
	if err := w.RegisterWorkflow("STCRetry", func(wctx workflow.Context, input any) (any, error) {
		ctx2 := workflow.WithActivityOptions(wctx, &workflow.ActivityOptions{
			StartToCloseTimeout: 500 * time.Millisecond,
			RetryPolicy: &workflow.RetryPolicy{
				InitialInterval: 100 * time.Millisecond,
				MaximumAttempts: 3,
			},
		})
		result, err := workflow.ExecuteActivity(ctx2, "BlockCoop", input).Get(wctx)
		if err != nil {
			return nil, err
		}
		return fmt.Sprintf("stc:%v", result), nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := w.RegisterActivity("BlockCoop", func(actCtx context.Context, _ any) (any, error) {
		if stcCalls.Add(1) == 1 {
			<-actCtx.Done()
			return nil, actCtx.Err()
		}
		return "ok", nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := w.RegisterWorkflow("SCTOTimeout", func(wctx workflow.Context, input any) (any, error) {
		ctx2 := workflow.WithActivityOptions(wctx, &workflow.ActivityOptions{
			StartToCloseTimeout:    30 * time.Second,
			ScheduleToCloseTimeout: 700 * time.Millisecond,
		})
		_, err := workflow.ExecuteActivity(ctx2, "LongBlock", input).Get(wctx)
		return nil, err
	}); err != nil {
		t.Fatal(err)
	}
	if err := w.RegisterActivity("LongBlock", func(_ context.Context, _ any) (any, error) {
		sctoStarted <- struct{}{}
		<-sctoRelease
		return "late", nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := w.RegisterWorkflow("HBRetry", func(wctx workflow.Context, input any) (any, error) {
		ctx2 := workflow.WithActivityOptions(wctx, &workflow.ActivityOptions{
			StartToCloseTimeout:    30 * time.Second,
			ScheduleToCloseTimeout: 30 * time.Second,
			HeartbeatTimeout:       400 * time.Millisecond,
			RetryPolicy: &workflow.RetryPolicy{
				InitialInterval: 100 * time.Millisecond,
				MaximumAttempts: 2,
			},
		})
		result, err := workflow.ExecuteActivity(ctx2, "HBBlock", input).Get(wctx)
		if err != nil {
			return nil, err
		}
		return fmt.Sprintf("hb:%v", result), nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := w.RegisterActivity("HBBlock", func(_ context.Context, _ any) (any, error) {
		if hbCalls.Add(1) == 1 {
			<-hbRelease
			return "late", nil
		}
		return "recovered", nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := w.RegisterWorkflow("HBExhaust", func(wctx workflow.Context, input any) (any, error) {
		ctx2 := workflow.WithActivityOptions(wctx, &workflow.ActivityOptions{
			StartToCloseTimeout:    30 * time.Second,
			ScheduleToCloseTimeout: 30 * time.Second,
			HeartbeatTimeout:       400 * time.Millisecond,
			RetryPolicy: &workflow.RetryPolicy{
				InitialInterval: 100 * time.Millisecond,
				MaximumAttempts: 1,
			},
		})
		_, err := workflow.ExecuteActivity(ctx2, "HBBlock2", input).Get(wctx)
		return nil, err
	}); err != nil {
		t.Fatal(err)
	}
	if err := w.RegisterActivity("HBBlock2", func(_ context.Context, _ any) (any, error) {
		hbExhaustCalls.Add(1)
		<-hbRelease
		return "late", nil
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
	// LIFO: registered after the worker cleanup, so blocked
	// handlers release before the worker stops.
	t.Cleanup(func() {
		close(sctoRelease)
		close(hbRelease)
	})

	// --- Start-to-close timeout retries, then succeeds.
	stcHandle, err := cl.ExecuteWorkflow(ctx, &sdkclient.WorkflowOptions{
		ID:           "stc-1",
		TaskQueue:    "timeout-queue",
		WorkflowType: "STCRetry",
		Args:         []any{"in"},
		RequestID:    "stc-req-1",
	})
	if err != nil {
		t.Fatalf("execute stc: %v", err)
	}
	var stcResult string
	stcCtx, stcCancel := context.WithTimeout(ctx, 30*time.Second)
	defer stcCancel()
	if err := stcHandle.Get(stcCtx, &stcResult); err != nil {
		t.Fatalf("stc get: %v", err)
	}
	if stcResult != "stc:ok" {
		t.Errorf("stc result = %q, want %q", stcResult, "stc:ok")
	}
	if calls := stcCalls.Load(); calls != 2 {
		t.Errorf("stc calls = %d, want 2 (timeout retry)", calls)
	}

	// --- Schedule-to-close expiry is terminal overall.
	sctoHandle, err := cl.ExecuteWorkflow(ctx, &sdkclient.WorkflowOptions{
		ID:           "scto-1",
		TaskQueue:    "timeout-queue",
		WorkflowType: "SCTOTimeout",
		Args:         []any{"in"},
		RequestID:    "scto-req-1",
	})
	if err != nil {
		t.Fatalf("execute scto: %v", err)
	}
	select {
	case <-sctoStarted:
	case <-time.After(30 * time.Second):
		t.Fatal("scto activity never dispatched")
	}
	var sctoResult string
	sctoCtx, sctoCancel := context.WithTimeout(ctx, 30*time.Second)
	defer sctoCancel()
	if err := sctoHandle.Get(sctoCtx, &sctoResult); err == nil {
		t.Error("scto workflow Get returned nil error, want timeout failure")
	}
	sctoHistory, err := cl.GetHistory(ctx, "scto-1")
	if err != nil {
		t.Fatal(err)
	}
	sctoTimedOut, sctoStartedSeen := 0, 0
	sctoKind, sctoState := "", ""
	for _, event := range sctoHistory {
		switch event.Type {
		case "ActivityStarted":
			sctoStartedSeen++
		case "ActivityTimedOut":
			sctoTimedOut++
			var attrs struct {
				Failure    jsontext.Value `json:"failure"`
				RetryState string         `json:"retry_state"`
			}
			if err := json.Unmarshal(event.Data.Data, &attrs); err == nil {
				sctoState = attrs.RetryState
				var failure struct {
					Kind string `json:"kind"`
				}
				if err := json.Unmarshal(attrs.Failure, &failure); err == nil {
					sctoKind = failure.Kind
				}
			}
		}
	}
	if sctoTimedOut != 1 || sctoKind != "SCHEDULE_TO_CLOSE" || sctoState != "timeout" || sctoStartedSeen != 1 {
		t.Errorf("scto timedOut=%d kind=%q state=%q started=%d, want 1/SCHEDULE_TO_CLOSE/timeout/1",
			sctoTimedOut, sctoKind, sctoState, sctoStartedSeen)
	}

	// --- Heartbeat timeout retries without any heartbeat.
	hbHandle, err := cl.ExecuteWorkflow(ctx, &sdkclient.WorkflowOptions{
		ID:           "hb-1",
		TaskQueue:    "timeout-queue",
		WorkflowType: "HBRetry",
		Args:         []any{"in"},
		RequestID:    "hb-req-1",
	})
	if err != nil {
		t.Fatalf("execute hb: %v", err)
	}
	var hbResult string
	hbCtx, hbCancel := context.WithTimeout(ctx, 30*time.Second)
	defer hbCancel()
	if err := hbHandle.Get(hbCtx, &hbResult); err != nil {
		t.Fatalf("hb get: %v", err)
	}
	if hbResult != "hb:recovered" {
		t.Errorf("hb result = %q, want %q", hbResult, "hb:recovered")
	}
	if calls := hbCalls.Load(); calls != 2 {
		t.Errorf("hb calls = %d, want 2 (heartbeat-timeout retry)", calls)
	}

	// --- Heartbeat timeout with one attempt: terminal.
	hbExHandle, err := cl.ExecuteWorkflow(ctx, &sdkclient.WorkflowOptions{
		ID:           "hbex-1",
		TaskQueue:    "timeout-queue",
		WorkflowType: "HBExhaust",
		Args:         []any{"in"},
		RequestID:    "hbex-req-1",
	})
	if err != nil {
		t.Fatalf("execute hbex: %v", err)
	}
	var hbExResult string
	hbExCtx, hbExCancel := context.WithTimeout(ctx, 30*time.Second)
	defer hbExCancel()
	if err := hbExHandle.Get(hbExCtx, &hbExResult); err == nil {
		t.Error("hbex workflow Get returned nil error, want timeout failure")
	}
	if calls := hbExhaustCalls.Load(); calls != 1 {
		t.Errorf("hbex calls = %d, want 1", calls)
	}
	hbExHistory, err := cl.GetHistory(ctx, "hbex-1")
	if err != nil {
		t.Fatal(err)
	}
	hbexTimedOut, hbexStarted := 0, 0
	hbexKind, hbexState := "", ""
	for _, event := range hbExHistory {
		switch event.Type {
		case "ActivityStarted":
			hbexStarted++
		case "ActivityTimedOut":
			hbexTimedOut++
			var attrs struct {
				Failure    jsontext.Value `json:"failure"`
				RetryState string         `json:"retry_state"`
			}
			if err := json.Unmarshal(event.Data.Data, &attrs); err == nil {
				hbexState = attrs.RetryState
				var failure struct {
					Kind string `json:"kind"`
				}
				if err := json.Unmarshal(attrs.Failure, &failure); err == nil {
					hbexKind = failure.Kind
				}
			}
		}
	}
	if hbexTimedOut != 1 || hbexKind != "HEARTBEAT" || hbexState != "timeout" || hbexStarted != 1 {
		t.Errorf("hbex timedOut=%d kind=%q state=%q started=%d, want 1/HEARTBEAT/timeout/1",
			hbexTimedOut, hbexKind, hbexState, hbexStarted)
	}

	// --- Validation and start-to-close defaulting (raw RPC).
	if _, err := cl.ExecuteWorkflow(ctx, &sdkclient.WorkflowOptions{
		ID:           "rawto-1",
		TaskQueue:    "raw-timeout-queue",
		WorkflowType: "STCRetry",
		Args:         []any{"in"},
		RequestID:    "rawto-req-1",
	}); err != nil {
		t.Fatalf("execute rawto: %v", err)
	}
	wtCtx, wtCancel := context.WithTimeout(ctx, 30*time.Second)
	defer wtCancel()
	wt, err := cl.PollWorkflowTask(wtCtx, "raw-timeout-queue", "rawto-poller", 30*time.Second)
	if err != nil || len(wt.Token) == 0 {
		t.Fatalf("poll rawto task: %v token=%d", err, len(wt.Token))
	}
	noTimeout := []byte(`{"activity_id":"t1","activity_type":"BlockCoop","task_queue":"raw-timeout-queue","input":"in","priority":3}`)
	noTimeoutCmd := sdkclient.Command{
		Kind: "ScheduleActivity",
		Result: converter.Payload{
			Metadata: map[string]string{"encoding": "json"},
			Data:     noTimeout,
		},
	}
	if err := cl.CompleteWorkflowTask(ctx, wt.Token, []sdkclient.Command{noTimeoutCmd}); err == nil {
		t.Error("schedule with neither start-to-close nor schedule-to-close accepted, want rejection")
	}
	sctoOnly := []byte(`{"activity_id":"t1","activity_type":"BlockCoop","task_queue":"raw-timeout-queue","input":"in","schedule_to_close_timeout_ns":2000000000,"priority":3}`)
	noTimeoutCmd.Result.Data = sctoOnly
	if err := cl.CompleteWorkflowTask(ctx, wt.Token, []sdkclient.Command{noTimeoutCmd}); err != nil {
		t.Fatalf("schedule-to-close-only completion: %v", err)
	}
	rawHistory, err := cl.GetHistory(ctx, "rawto-1")
	if err != nil {
		t.Fatal(err)
	}
	for _, event := range rawHistory {
		if event.Type != "ActivityScheduled" {
			continue
		}
		var attrs struct {
			StartToCloseNs    int64 `json:"start_to_close_timeout_ns"`
			ScheduleToCloseNs int64 `json:"schedule_to_close_timeout_ns"`
		}
		if err := json.Unmarshal(event.Data.Data, &attrs); err != nil {
			t.Fatal(err)
		}
		if attrs.StartToCloseNs != 2000000000 || attrs.ScheduleToCloseNs != 2000000000 {
			t.Errorf("defaulted timeouts stc=%d scto=%d, want both 2000000000", attrs.StartToCloseNs, attrs.ScheduleToCloseNs)
		}
	}
}

// TestConformance_A02_timer_restart proves due activity timers
// survive a full server restart (section 7.5): a
// schedule-to-start row armed before the stop fires after the
// new server boots on the same database.
func TestConformance_A02_timer_restart(t *testing.T) {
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
	runCtx1, runCancel1 := context.WithCancel(ctx)
	runErr1 := make(chan error, 1)
	go func() { runErr1 <- h.Server().Run(runCtx1) }()
	for i := 0; i < 50; i++ {
		conn, dialErr := net.DialTimeout("tcp", addr, time.Second)
		if dialErr == nil {
			if err := conn.Close(); err != nil {
				t.Errorf("close listener probe: %v", err)
			}
			break
		}
		if i == 49 {
			t.Fatalf("server1 never listened on %s: %v", addr, dialErr)
		}
		time.Sleep(100 * time.Millisecond)
	}
	cl, err := sdkclient.New(&sdkclient.Options{
		Host:      addr,
		Namespace: h.Namespace(),
		APIKey:    h.Plaintext(),
		Identity:  "restart-test",
	})
	if err != nil {
		t.Fatalf("client New: %v", err)
	}
	defer func() { _ = cl.Close() }()
	w1, err := worker.New(cl, "restart-queue", worker.Options{Identity: "restart-worker-1"})
	if err != nil {
		t.Fatalf("worker1 New: %v", err)
	}
	if err := w1.RegisterWorkflow("RestartCharge", func(wctx workflow.Context, input any) (any, error) {
		ctx2 := workflow.WithActivityOptions(wctx, &workflow.ActivityOptions{
			ScheduleToStartTimeout: 600 * time.Millisecond,
			StartToCloseTimeout:    30 * time.Second,
		})
		_, err := workflow.ExecuteActivity(ctx2, "NeverDispatched2", input).Get(wctx)
		return nil, err
	}); err != nil {
		t.Fatal(err)
	}
	w1Done := make(chan error, 1)
	go func() { w1Done <- w1.Run(ctx) }()
	if _, err := cl.ExecuteWorkflow(ctx, &sdkclient.WorkflowOptions{
		ID:           "restart-1",
		TaskQueue:    "restart-queue",
		WorkflowType: "RestartCharge",
		Args:         []any{"in"},
		RequestID:    "restart-req-1",
	}); err != nil {
		t.Fatalf("execute restart: %v", err)
	}
	// Wait until the activity is scheduled (STS row armed).
	scheduledDeadline := time.Now().Add(15 * time.Second)
	for {
		history, herr := cl.GetHistory(ctx, "restart-1")
		found := herr == nil && slices.ContainsFunc(history, func(e client.HistoryEvent) bool {
			return e.Type == "ActivityScheduled"
		})
		if found {
			break
		}
		if time.Now().After(scheduledDeadline) {
			t.Fatal("activity never scheduled before restart")
		}
		time.Sleep(100 * time.Millisecond)
	}
	// Stop the worker first (its long-polls would hold the HTTP
	// shutdown), then the whole server with the STS timer
	// pending; let the fire time pass while down, then boot a
	// fresh server on the same database and address.
	w1.Stop()
	select {
	case <-w1Done:
	case <-time.After(10 * time.Second):
		t.Fatal("worker1 did not stop")
	}
	runCancel1()
	select {
	case <-runErr1:
	case <-time.After(15 * time.Second):
		t.Fatal("server1 did not stop")
	}
	time.Sleep(900 * time.Millisecond)
	cfg, err := configuration.Load(configuration.Options{Overrides: map[string]any{
		"persistence.dsn": h.DSN(),
		"server.addr":     addr,
		"logging.level":   "error",
	}})
	if err != nil {
		t.Fatal(err)
	}
	server2, err := bootstrap.NewServer(ctx, &cfg)
	if err != nil {
		t.Fatalf("server2 New: %v", err)
	}
	runCtx2, runCancel2 := context.WithCancel(ctx)
	runErr2 := make(chan error, 1)
	go func() { runErr2 <- server2.Run(runCtx2) }()
	t.Cleanup(func() {
		runCancel2()
		select {
		case <-runErr2:
		case <-time.After(10 * time.Second):
			t.Error("server2 did not stop")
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
			t.Fatalf("server2 never listened on %s: %v", addr, dialErr)
		}
		time.Sleep(100 * time.Millisecond)
	}
	w2, err := worker.New(cl, "restart-queue", worker.Options{Identity: "restart-worker-2"})
	if err != nil {
		t.Fatalf("worker2 New: %v", err)
	}
	if err := w2.RegisterWorkflow("RestartCharge", func(wctx workflow.Context, input any) (any, error) {
		ctx2 := workflow.WithActivityOptions(wctx, &workflow.ActivityOptions{
			ScheduleToStartTimeout: 600 * time.Millisecond,
			StartToCloseTimeout:    30 * time.Second,
		})
		_, err := workflow.ExecuteActivity(ctx2, "NeverDispatched2", input).Get(wctx)
		return nil, err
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
			t.Error("worker2 did not stop")
		}
	})
	// The overdue STS timer fires under server2: history gains
	// ActivityTimedOut without any dispatch.
	deadline := time.Now().Add(30 * time.Second)
	for {
		history, herr := cl.GetHistory(ctx, "restart-1")
		if herr == nil {
			for _, event := range history {
				if event.Type != "ActivityTimedOut" {
					continue
				}
				var attrs struct {
					Failure jsontext.Value `json:"failure"`
				}
				if err := json.Unmarshal(event.Data.Data, &attrs); err != nil {
					t.Fatal(err)
				}
				var failure struct {
					Kind string `json:"kind"`
				}
				if err := json.Unmarshal(attrs.Failure, &failure); err != nil {
					t.Fatal(err)
				}
				if failure.Kind != "SCHEDULE_TO_START" {
					t.Errorf("restart timeout kind = %q, want SCHEDULE_TO_START", failure.Kind)
				}
				return
			}
		}
		if time.Now().After(deadline) {
			t.Fatal("overdue timer never fired after restart")
		}
		time.Sleep(200 * time.Millisecond)
	}
}
