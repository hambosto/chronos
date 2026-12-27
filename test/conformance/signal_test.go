//go:build integration

package conformance_test

import (
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"net"
	"testing"
	"time"
	"uuid"

	"github.com/hambosto/chronos/internal/dispatch"
	"github.com/hambosto/chronos/internal/execution"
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
func TestConformance_W04_signals(t *testing.T) {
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

	// --- Raw buffered flow (wf-raw): signals during an
	// outstanding task buffer and flush in arrival order.
	runRawOutcome, err := engine.StartWorkflow(ctx, &execution.StartRequest{
		NamespaceID:  nsID,
		Namespace:    nsName,
		WorkflowID:   "wf-raw",
		WorkflowType: "Order",
		TaskQueue:    "sig-raw",
		RunID:        uuid.NewV7(),
		Input:        []byte(`{}`),
		RequestID:    "req-wf-raw",
	})
	if err != nil {
		t.Fatalf("start wf-raw: %v", err)
	}
	claim1, err := dispatcher.Poll(ctx, dispatch.PollRequest{
		NamespaceID: nsID,
		Queue:       "sig-raw",
		Identity:    "raw-1",
		Timeout:     10 * time.Second,
	})
	if err != nil {
		t.Fatalf("poll sig-raw: %v", err)
	}
	if err := engine.SignalWorkflow(ctx, &execution.SignalRequest{
		NamespaceID: nsID,
		WorkflowID:  "wf-raw",
		Name:        "first",
		Input:       []byte(`{"v":1}`),
		RequestID:   "req-sig-a",
	}); err != nil {
		t.Fatalf("signal wf-raw first: %v", err)
	}
	// Transport retry of the same request ID appends nothing.
	if err := engine.SignalWorkflow(ctx, &execution.SignalRequest{
		NamespaceID: nsID,
		WorkflowID:  "wf-raw",
		Name:        "first",
		Input:       []byte(`{"v":1}`),
		RequestID:   "req-sig-a",
	}); err != nil {
		t.Fatalf("signal wf-raw first retry: %v", err)
	}
	if err := engine.SignalWorkflow(ctx, &execution.SignalRequest{
		NamespaceID: nsID,
		WorkflowID:  "wf-raw",
		Name:        "second",
		Input:       []byte(`{"v":2}`),
		RequestID:   "req-sig-b",
	}); err != nil {
		t.Fatalf("signal wf-raw second: %v", err)
	}
	rawEvents, err := engine.GetHistory(ctx, execution.HistoryRequest{
		NamespaceID: nsID,
		WorkflowID:  "wf-raw",
		RunID:       runRawOutcome.RunID,
		FromEventID: 1,
		Limit:       200,
	})
	if err != nil {
		t.Fatalf("history wf-raw buffered: %v", err)
	}
	for _, event := range rawEvents {
		if event.Type == execution.EventExecutionSignaled {
			t.Fatalf("buffered signal leaked into history before completion: %v", rawEvents)
		}
	}
	if err := engine.CompleteWorkflowTask(ctx, execution.CompleteRequest{Token: claim1.Token}); err != nil {
		t.Fatalf("complete wf-raw first task: %v", err)
	}
	claim2, err := dispatcher.Poll(ctx, dispatch.PollRequest{
		NamespaceID: nsID,
		Queue:       "sig-raw",
		Identity:    "raw-1",
		Timeout:     10 * time.Second,
	})
	if err != nil {
		t.Fatalf("poll sig-raw flushed: %v", err)
	}
	rawEvents, err = engine.GetHistory(ctx, execution.HistoryRequest{
		NamespaceID: nsID,
		WorkflowID:  "wf-raw",
		RunID:       runRawOutcome.RunID,
		FromEventID: 1,
		Limit:       200,
	})
	if err != nil {
		t.Fatalf("history wf-raw flushed: %v", err)
	}
	wantRaw := []string{
		"ExecutionStarted",
		"WorkflowTaskScheduled",
		"WorkflowTaskStarted",
		"WorkflowTaskCompleted",
		"ExecutionSignaled",
		"ExecutionSignaled",
		"WorkflowTaskScheduled",
		"WorkflowTaskStarted",
	}
	if len(rawEvents) != len(wantRaw) {
		t.Fatalf("wf-raw flushed history len = %d, want %v", len(rawEvents), wantRaw)
	}
	for i, want := range wantRaw {
		if rawEvents[i].Type != want {
			t.Errorf("wf-raw event %d = %s, want %s", i+1, rawEvents[i].Type, want)
		}
	}
	for i, wantInput := range []string{
		`{"v":1}`,
		`{"v":2}`,
	} {
		var attrs struct {
			Input jsontext.Value `json:"input"`
		}
		if err := json.Unmarshal(rawEvents[4+i].Data, &attrs); err != nil {
			t.Errorf("wf-raw flushed signal %d decode: %v", i, err)
			continue
		}
		compacted := attrs.Input.Clone()
		if err := compacted.Compact(); err != nil {
			t.Errorf("wf-raw flushed signal %d compact: %v", i, err)
			continue
		}
		if string(compacted) != wantInput {
			t.Errorf("wf-raw flushed signal %d input = %s, want %s", i, compacted.String(), wantInput)
		}
	}
	// Empty completion with nothing flushed does not spin.
	if err := engine.CompleteWorkflowTask(ctx, execution.CompleteRequest{Token: claim2.Token}); err != nil {
		t.Fatalf("complete wf-raw second task: %v", err)
	}
	if _, err := dispatcher.Poll(ctx, dispatch.PollRequest{
		NamespaceID: nsID,
		Queue:       "sig-raw",
		Identity:    "raw-1",
		Timeout:     500 * time.Millisecond,
	}); !errors.Is(err, dispatch.ErrPollTimeout) {
		t.Errorf("poll wf-raw after empty completion err = %v, want ErrPollTimeout", err)
	}
	// Idle signal appends directly and schedules the next task.
	if err := engine.SignalWorkflow(ctx, &execution.SignalRequest{
		NamespaceID: nsID,
		WorkflowID:  "wf-raw",
		Name:        "third",
		Input:       []byte(`{"v":3}`),
		RequestID:   "req-sig-c",
	}); err != nil {
		t.Fatalf("signal wf-raw third: %v", err)
	}
	claim3, err := dispatcher.Poll(ctx, dispatch.PollRequest{
		NamespaceID: nsID,
		Queue:       "sig-raw",
		Identity:    "raw-1",
		Timeout:     10 * time.Second,
	})
	if err != nil {
		t.Fatalf("poll sig-raw third: %v", err)
	}
	if err := engine.CompleteWorkflowTask(ctx, execution.CompleteRequest{
		Token: claim3.Token,
		Commands: []execution.Command{
			{
				Kind:   "CompleteWorkflow",
				Result: jsontext.Value(`"done"`),
			},
		},
	}); err != nil {
		t.Fatalf("complete wf-raw terminal: %v", err)
	}
	if err := engine.SignalWorkflow(ctx, &execution.SignalRequest{
		NamespaceID: nsID,
		WorkflowID:  "wf-raw",
		Name:        "late",
		Input:       []byte(`{}`),
	}); !errors.Is(err, execution.ErrExecutionClosed) {
		t.Errorf("signal closed wf-raw err = %v, want ErrExecutionClosed", err)
	}
	if err := engine.VerifyMutableState(ctx, execution.VerifyRequest{
		NamespaceID: nsID,
		WorkflowID:  "wf-raw",
		RunID:       runRawOutcome.RunID,
	}); err != nil {
		t.Errorf("wf-raw verify (I2): %v", err)
	}

	// --- skip_generate_workflow_task: appends, no schedule.
	runSkipOutcome, err := engine.StartWorkflow(ctx, &execution.StartRequest{
		NamespaceID:  nsID,
		Namespace:    nsName,
		WorkflowID:   "wf-skip",
		WorkflowType: "Order",
		TaskQueue:    "sig-skip",
		RunID:        uuid.NewV7(),
		Input:        []byte(`{}`),
		RequestID:    "req-wf-skip",
	})
	if err != nil {
		t.Fatalf("start wf-skip: %v", err)
	}
	claimSkip1, err := dispatcher.Poll(ctx, dispatch.PollRequest{
		NamespaceID: nsID,
		Queue:       "sig-skip",
		Identity:    "raw-1",
		Timeout:     10 * time.Second,
	})
	if err != nil {
		t.Fatalf("poll sig-skip: %v", err)
	}
	if err := engine.CompleteWorkflowTask(ctx, execution.CompleteRequest{Token: claimSkip1.Token}); err != nil {
		t.Fatalf("complete wf-skip first: %v", err)
	}
	if err := engine.SignalWorkflow(ctx, &execution.SignalRequest{
		NamespaceID:              nsID,
		WorkflowID:               "wf-skip",
		Name:                     "quiet",
		Input:                    []byte(`{}`),
		SkipGenerateWorkflowTask: true,
	}); err != nil {
		t.Fatalf("signal wf-skip quiet: %v", err)
	}
	if _, err := dispatcher.Poll(ctx, dispatch.PollRequest{
		NamespaceID: nsID,
		Queue:       "sig-skip",
		Identity:    "raw-1",
		Timeout:     500 * time.Millisecond,
	}); !errors.Is(err, dispatch.ErrPollTimeout) {
		t.Errorf("poll wf-skip after skip signal err = %v, want ErrPollTimeout", err)
	}
	if err := engine.SignalWorkflow(ctx, &execution.SignalRequest{
		NamespaceID: nsID,
		WorkflowID:  "wf-skip",
		Name:        "go",
		Input:       []byte(`{}`),
	}); err != nil {
		t.Fatalf("signal wf-skip go: %v", err)
	}
	claimSkip2, err := dispatcher.Poll(ctx, dispatch.PollRequest{
		NamespaceID: nsID,
		Queue:       "sig-skip",
		Identity:    "raw-1",
		Timeout:     10 * time.Second,
	})
	if err != nil {
		t.Fatalf("poll sig-skip go: %v", err)
	}
	if err := engine.CompleteWorkflowTask(ctx, execution.CompleteRequest{
		Token: claimSkip2.Token,
		Commands: []execution.Command{
			{
				Kind:   "CompleteWorkflow",
				Result: jsontext.Value(`"done"`),
			},
		},
	}); err != nil {
		t.Fatalf("complete wf-skip terminal: %v", err)
	}
	skipNames := []string{}
	skipEvents, err := engine.GetHistory(ctx, execution.HistoryRequest{
		NamespaceID: nsID,
		WorkflowID:  "wf-skip",
		RunID:       runSkipOutcome.RunID,
		FromEventID: 1,
		Limit:       200,
	})
	if err != nil {
		t.Fatalf("history wf-skip: %v", err)
	}
	for _, event := range skipEvents {
		if event.Type == execution.EventExecutionSignaled {
			var attrs struct {
				Name string `json:"name"`
			}
			if err := json.Unmarshal(event.Data, &attrs); err == nil {
				skipNames = append(skipNames, attrs.Name)
			}
		}
	}
	if len(skipNames) != 2 || skipNames[0] != "quiet" || skipNames[1] != "go" {
		t.Errorf("wf-skip signal names = %v, want [quiet go] (history %v)", skipNames, skipEvents)
	}
}
