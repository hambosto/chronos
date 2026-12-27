//go:build integration

package conformance_test

import (
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"net"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/hambosto/chronos/internal/dispatch"
	"github.com/hambosto/chronos/internal/execution"
	sdkclient "github.com/hambosto/chronos/sdk/client"
	"github.com/hambosto/chronos/sdk/worker"
	"github.com/hambosto/chronos/sdk/workflow"
)

// TestConformance_W04_signals proves signals and
// signal-or-start (W04, section 7.6): buffered delivery in
// arrival order while a task is outstanding, direct append
// plus scheduling when idle, skip_generate_workflow_task,
// transport request-ID dedupe with no application-key
// dedupe, signal-while-closing UnhandledCommand with
// BusyWorkflow during the retry, and SDK delivery through
// workflow signal channels.
// TestConformance_W04_signals_closing covers signal-while-closing
// (UnhandledCommand + BusyWorkflow during the retry).
func TestConformance_W04_signals_closing(t *testing.T) {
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
	dispatcher := h.Server().Dispatcher()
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
	cl := h.TimerClient(addr, "signal-test")
	h.RunTimerWorker(cl, "sig-queue", "signal-worker", func(w *worker.Worker) error {
		if err := w.RegisterWorkflow("WaitSignal", func(wctx workflow.Context, _ any) (any, error) {
			var first string
			if err := workflow.NewSignalChannel(wctx, "go").Decode(wctx, &first); err != nil {
				return nil, err
			}
			var second string
			if err := workflow.NewSignalChannel(wctx, "done").Decode(wctx, &second); err != nil {
				return nil, err
			}
			return first + "+" + second, nil
		}); err != nil {
			return err
		}
		if err := w.RegisterWorkflow("WaitOne", func(wctx workflow.Context, _ any) (any, error) {
			var value string
			if err := workflow.NewSignalChannel(wctx, "go").Decode(wctx, &value); err != nil {
				return nil, err
			}
			return value, nil
		}); err != nil {
			return err
		}
		return w.RegisterWorkflow("WaitCount", func(wctx workflow.Context, _ any) (any, error) {
			ch := workflow.NewSignalChannel(wctx, "go")
			var first, second string
			if err := ch.Decode(wctx, &first); err != nil {
				return nil, err
			}
			if err := ch.Decode(wctx, &second); err != nil {
				return nil, err
			}
			return first + second, nil
		})
	})

	// --- Signal-while-closing via the signal API.
	runCloseOutcome, err := engine.StartWorkflow(ctx, &execution.StartRequest{
		NamespaceID:  nsID,
		Namespace:    nsName,
		WorkflowID:   "wf-close",
		WorkflowType: "Order",
		TaskQueue:    "sig-close",
		RunID:        uuid.NewV7(),
		Input:        []byte(`{}`),
		RequestID:    "req-wf-close",
	})
	if err != nil {
		t.Fatalf("start wf-close: %v", err)
	}
	claimClose1, err := dispatcher.Poll(ctx, dispatch.PollRequest{
		NamespaceID: nsID,
		Queue:       "sig-close",
		Identity:    "raw-1",
		Timeout:     10 * time.Second,
	})
	if err != nil {
		t.Fatalf("poll sig-close: %v", err)
	}
	if err := engine.SignalWorkflow(ctx, &execution.SignalRequest{
		NamespaceID: nsID,
		WorkflowID:  "wf-close",
		Name:        "last",
		Input:       []byte(`{}`),
	}); err != nil {
		t.Fatalf("signal wf-close buffered: %v", err)
	}
	if err := engine.CompleteWorkflowTask(ctx, execution.CompleteRequest{
		Token: claimClose1.Token,
		Commands: []execution.Command{
			{
				Kind:   "CompleteWorkflow",
				Result: jsontext.Value(`"early"`),
			},
		},
	}); err != nil {
		t.Fatalf("complete wf-close closing: %v", err)
	}
	closeEvents, err := engine.GetHistory(ctx, execution.HistoryRequest{
		NamespaceID: nsID,
		WorkflowID:  "wf-close",
		RunID:       runCloseOutcome.RunID,
		FromEventID: 1,
		Limit:       200,
	})
	if err != nil {
		t.Fatalf("history wf-close: %v", err)
	}
	closeTypes := make([]string, 0, len(closeEvents))
	for _, event := range closeEvents {
		closeTypes = append(closeTypes, event.Type)
	}
	wantClose := []string{
		"ExecutionStarted",
		"WorkflowTaskScheduled",
		"WorkflowTaskStarted",
		"WorkflowTaskFailed",
		"ExecutionSignaled",
		"WorkflowTaskScheduled",
	}
	if len(closeTypes) != len(wantClose) {
		t.Fatalf("wf-close history = %v, want %v", closeTypes, wantClose)
	}
	var closeAttrs struct {
		Cause string `json:"cause"`
	}
	if err := json.Unmarshal(closeEvents[3].Data, &closeAttrs); err != nil || closeAttrs.Cause != "UnhandledCommand" {
		t.Errorf("wf-close cause = %q (err %v), want UnhandledCommand", closeAttrs.Cause, err)
	}
	if err := engine.SignalWorkflow(ctx, &execution.SignalRequest{
		NamespaceID: nsID,
		WorkflowID:  "wf-close",
		Name:        "more",
		Input:       []byte(`{}`),
	}); !errors.Is(err, execution.ErrBusyWorkflow) {
		t.Errorf("signal wf-close during retry err = %v, want ErrBusyWorkflow", err)
	}
	claimClose2, err := dispatcher.Poll(ctx, dispatch.PollRequest{
		NamespaceID: nsID,
		Queue:       "sig-close",
		Identity:    "raw-1",
		Timeout:     10 * time.Second,
	})
	if err != nil {
		t.Fatalf("poll sig-close retry: %v", err)
	}
	if err := engine.CompleteWorkflowTask(ctx, execution.CompleteRequest{
		Token: claimClose2.Token,
		Commands: []execution.Command{
			{
				Kind:   "CompleteWorkflow",
				Result: jsontext.Value(`"after"`),
			},
		},
	}); err != nil {
		t.Fatalf("complete wf-close retry: %v", err)
	}
	descClose, err := engine.DescribeWorkflow(ctx, execution.DescribeRequest{
		NamespaceID: nsID,
		WorkflowID:  "wf-close",
		RunID:       runCloseOutcome.RunID,
	})
	if err != nil || descClose.Status != "completed" {
		t.Errorf("wf-close describe = %+v (err %v), want completed", descClose, err)
	}

	// --- Signal validation errors.
	if err := engine.SignalWorkflow(ctx, &execution.SignalRequest{
		NamespaceID: nsID,
		WorkflowID:  "wf-missing",
		Name:        "x",
		Input:       []byte(`{}`),
	}); !errors.Is(err, execution.ErrExecutionNotFound) {
		t.Errorf("signal missing err = %v, want ErrExecutionNotFound", err)
	}
	if err := engine.SignalWorkflow(ctx, &execution.SignalRequest{
		NamespaceID: nsID,
		WorkflowID:  "wf-raw",
		Name:        "",
		Input:       []byte(`{}`),
	}); !errors.Is(err, execution.ErrInvalidSignal) {
		t.Errorf("signal empty name err = %v, want ErrInvalidSignal", err)
	}
	if err := engine.SignalWorkflow(ctx, &execution.SignalRequest{
		NamespaceID: nsID,
		WorkflowID:  strings.Repeat("x", 1001),
		Name:        "x",
		Input:       []byte(`{}`),
	}); !errors.Is(err, execution.ErrLimitExceeded) {
		t.Errorf("signal long id err = %v, want ErrLimitExceeded", err)
	}

	// --- SDK end-to-end delivery.
	handle, err := cl.ExecuteWorkflow(ctx, &sdkclient.WorkflowOptions{
		ID:           "sig-e2e-1",
		TaskQueue:    "sig-queue",
		WorkflowType: "WaitSignal",
		Args:         []any{"in"},
		RequestID:    "req-sig-e2e-1",
	})
	if err != nil {
		t.Fatalf("execute WaitSignal: %v", err)
	}
	if err := cl.SignalWorkflow(ctx, "sig-e2e-1", "go", "hello", sdkclient.SignalOptions{}); err != nil {
		t.Fatalf("sdk signal go: %v", err)
	}
	if err := handle.SignalWorkflow(ctx, "done", "world", sdkclient.SignalOptions{}); err != nil {
		t.Fatalf("handle signal done: %v", err)
	}
	var e2eResult string
	getCtx, getCancel := context.WithTimeout(ctx, 30*time.Second)
	defer getCancel()
	if err := handle.Get(getCtx, &e2eResult); err != nil {
		t.Fatalf("WaitSignal get: %v", err)
	}
	if e2eResult != "hello+world" {
		t.Errorf("WaitSignal result = %q, want hello+world", e2eResult)
	}

	// Signal-or-start creates atomically, then signals existing.
	sosHandle, err := cl.SignalOrStartWorkflow(ctx, &sdkclient.SignalOrStartOptions{
		Workflow: sdkclient.WorkflowOptions{
			ID:           "sig-sos-1",
			TaskQueue:    "sig-queue",
			WorkflowType: "WaitOne",
			Args:         []any{"in"},
			RequestID:    "req-sig-sos-1",
		},
		SignalName:  "go",
		SignalInput: "created",
	})
	if err != nil {
		t.Fatalf("signal-or-start create: %v", err)
	}
	if sosHandle.RunID() == "" {
		t.Fatal("signal-or-start create returned empty run id")
	}
	var sosResult string
	sosCtx, sosCancel := context.WithTimeout(ctx, 30*time.Second)
	defer sosCancel()
	if err := sosHandle.Get(sosCtx, &sosResult); err != nil {
		t.Fatalf("signal-or-start get: %v", err)
	}
	if sosResult != "created" {
		t.Errorf("signal-or-start result = %q, want created", sosResult)
	}

	existingHandle, err := cl.ExecuteWorkflow(ctx, &sdkclient.WorkflowOptions{
		ID:           "sig-sos-2",
		TaskQueue:    "sig-queue",
		WorkflowType: "WaitOne",
		Args:         []any{"in"},
		RequestID:    "req-sig-sos-2",
	})
	if err != nil {
		t.Fatalf("execute sig-sos-2: %v", err)
	}
	againHandle, err := cl.SignalOrStartWorkflow(ctx, &sdkclient.SignalOrStartOptions{
		Workflow: sdkclient.WorkflowOptions{
			ID:           "sig-sos-2",
			TaskQueue:    "sig-queue",
			WorkflowType: "WaitOne",
			RequestID:    "req-sig-sos-2b",
		},
		SignalName:  "go",
		SignalInput: "existing",
	})
	if err != nil {
		t.Fatalf("signal-or-start existing: %v", err)
	}
	if againHandle.RunID() != existingHandle.RunID() {
		t.Errorf("signal-or-start existing run = %q, want %q", againHandle.RunID(), existingHandle.RunID())
	}
	var existingResult string
	existingCtx, existingCancel := context.WithTimeout(ctx, 30*time.Second)
	defer existingCancel()
	if err := existingHandle.Get(existingCtx, &existingResult); err != nil {
		t.Fatalf("sig-sos-2 get: %v", err)
	}
	if existingResult != "existing" {
		t.Errorf("sig-sos-2 result = %q, want existing", existingResult)
	}

	// Transport dedupe at the SDK: same request ID twice
	// delivers once; a different ID with the same name and
	// input shape delivers again (no app-key dedupe).
	countHandle, err := cl.ExecuteWorkflow(ctx, &sdkclient.WorkflowOptions{
		ID:           "sig-count-1",
		TaskQueue:    "sig-queue",
		WorkflowType: "WaitCount",
		Args:         []any{"in"},
		RequestID:    "req-sig-count-1",
	})
	if err != nil {
		t.Fatalf("execute WaitCount: %v", err)
	}
	if err := cl.SignalWorkflow(ctx, "sig-count-1", "go", "a", sdkclient.SignalOptions{RequestID: "count-req-1"}); err != nil {
		t.Fatalf("count signal 1: %v", err)
	}
	if err := cl.SignalWorkflow(ctx, "sig-count-1", "go", "a", sdkclient.SignalOptions{RequestID: "count-req-1"}); err != nil {
		t.Fatalf("count signal dup: %v", err)
	}
	if err := cl.SignalWorkflow(ctx, "sig-count-1", "go", "b", sdkclient.SignalOptions{RequestID: "count-req-2"}); err != nil {
		t.Fatalf("count signal 2: %v", err)
	}
	var countResult string
	countCtx, countCancel := context.WithTimeout(ctx, 30*time.Second)
	defer countCancel()
	if err := countHandle.Get(countCtx, &countResult); err != nil {
		t.Fatalf("WaitCount get: %v", err)
	}
	if countResult != "ab" {
		t.Errorf("WaitCount result = %q, want ab", countResult)
	}
	countHistory, err := cl.GetHistory(ctx, "sig-count-1")
	if err != nil {
		t.Fatalf("history sig-count-1: %v", err)
	}
	signalCount := 0
	for _, event := range countHistory {
		if event.Type == "ExecutionSignaled" {
			signalCount++
		}
	}
	if signalCount != 2 {
		t.Errorf("sig-count-1 Signaled events = %d, want 2", signalCount)
	}
}
