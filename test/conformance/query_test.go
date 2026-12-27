//go:build integration

package conformance_test

import (
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"net"
	"slices"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/hambosto/chronos/internal/dispatch"
	"github.com/hambosto/chronos/internal/execution"
	sdkclient "github.com/hambosto/chronos/sdk/client"
	"github.com/hambosto/chronos/sdk/worker"
	"github.com/hambosto/chronos/sdk/workflow"
	"github.com/hambosto/chronos/test/testawait"
)

// QueryResult carries one goroutine query outcome
// (overflow scenario plumbing).
type QueryResult struct {
	Outcome execution.QueryOutcome
	Err     error
}

// TestConformance_W05_queries proves queries with
// server-managed buffering (W05, section 7.6): direct
// dispatch after a completed task when idle, buffering
// (max 1) behind an outstanding task with overflow,
// carrier scheduling on completion, attempt->=3 and
// closed-before-first-task rejects, closed-clean queries
// with no history change, not_open / not_completed_cleanly
// reject reasons, built-in __stack_trace and
// __chronos_metadata, handler failures, and that queries
// add no query event.
func TestConformance_W05_queries(t *testing.T) {
	t.Parallel()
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
	h.WaitListening(addr)
	cl := h.TimerClient(addr, "query-test")
	h.RunTimerWorker(cl, "query-queue", "query-worker", func(w *worker.Worker) error {
		return w.RegisterWorkflow("QueryWF", func(wctx workflow.Context, _ any) (any, error) {
			status := "running"
			if err := workflow.SetQueryHandler(wctx, "status", func([]byte) (any, error) {
				return status, nil
			}); err != nil {
				return nil, err
			}
			if err := workflow.SetQueryHandler(wctx, "boom", func([]byte) (any, error) {
				return nil, fmt.Errorf("handler exploded")
			}); err != nil {
				return nil, err
			}
			if err := workflow.SetQueryHandler(wctx, "echo", func(input []byte) (any, error) {
				var value string
				if err := json.Unmarshal(input, &value); err != nil {
					return nil, err
				}
				return value, nil
			}); err != nil {
				return nil, err
			}
			var finish string
			if err := workflow.NewSignalChannel(wctx, "finish").Decode(wctx, &finish); err != nil {
				return nil, err
			}
			return "done:" + finish, nil
		})
	})

	// (query contexts inline below via context.WithTimeout)

	// --- SDK direct dispatch on an idle running workflow.
	handle, err := cl.ExecuteWorkflow(ctx, &sdkclient.WorkflowOptions{
		ID:           "query-1",
		TaskQueue:    "query-queue",
		WorkflowType: "QueryWF",
		Args:         []any{"in"},
		RequestID:    "req-query-1",
	})
	if err != nil {
		t.Fatalf("execute QueryWF: %v", err)
	}
	// Give the first task a chance to claim and park; the
	// query must answer correctly on either timing path
	// (buffered behind the first task or direct after it).
	h.Await(func(at *testawait.T) {
		hist, herr := cl.GetHistory(at.Context(), "query-1")
		if herr != nil || !slices.ContainsFunc(hist, func(e sdkclient.HistoryEvent) bool { return e.Type == "WorkflowTaskStarted" }) {
			at.Fatalf("query-1 not started: %v", herr)
		}
	})
	qCtx, qCancel := context.WithTimeout(ctx, 30*time.Second)
	var status string
	if err := cl.QueryWorkflow(qCtx, "query-1", "status", nil, &status); err != nil {
		t.Fatalf("query status: %v", err)
	}
	qCancel()
	if status != "running" {
		t.Errorf("query status = %q, want running", status)
	}
	qCtx, qCancel = context.WithTimeout(ctx, 30*time.Second)
	var echoed string
	if err := handle.QueryWorkflow(qCtx, "echo", "hello", &echoed); err != nil {
		t.Fatalf("query echo: %v", err)
	}
	qCancel()
	if echoed != "hello" {
		t.Errorf("query echo = %q, want hello", echoed)
	}
	qCtx, qCancel = context.WithTimeout(ctx, 30*time.Second)
	var boom string
	boomErr := cl.QueryWorkflow(qCtx, "query-1", "boom", nil, &boom)
	qCancel()
	if boomErr == nil || !strings.Contains(boomErr.Error(), "handler exploded") {
		t.Errorf("query boom err = %v, want handler exploded", boomErr)
	}
	qCtx, qCancel = context.WithTimeout(ctx, 30*time.Second)
	var missing string
	missingErr := cl.QueryWorkflow(qCtx, "query-1", "missing", nil, &missing)
	qCancel()
	if missingErr == nil || !strings.Contains(missingErr.Error(), "no query handler") {
		t.Errorf("query missing err = %v, want no query handler", missingErr)
	}
	// Built-in stack trace on running work.
	qCtx, qCancel = context.WithTimeout(ctx, 30*time.Second)
	var trace string
	if err := cl.QueryWorkflow(qCtx, "query-1", "__stack_trace", nil, &trace); err != nil {
		t.Fatalf("query __stack_trace: %v", err)
	}
	qCancel()
	if !strings.Contains(trace, "QueryWF") || !strings.Contains(trace, "status") {
		t.Errorf("stack trace = %q, want workflow type and handler names", trace)
	}
	// Built-in metadata query: direct answer, no history change.
	// Settle first: the stack-trace answer returns before the
	// worker commits that task's completion.
	h.Await(func(at *testawait.T) {
		// settle: stack-trace task completion lands
		hist, herr := cl.GetHistory(at.Context(), "query-1")
		if herr != nil || len(hist) < 3 {
			at.Fatalf("query-1 not settled: %v", herr)
		}
	})
	beforeMeta, err := cl.GetHistory(ctx, "query-1")
	if err != nil {
		t.Fatalf("history before metadata query: %v", err)
	}
	qCtx, qCancel = context.WithTimeout(ctx, 30*time.Second)
	var metadata map[string]any
	if err := cl.QueryWorkflow(qCtx, "query-1", "__chronos_metadata", nil, &metadata); err != nil {
		t.Fatalf("query __chronos_metadata: %v", err)
	}
	qCancel()
	if len(metadata) != 0 {
		t.Errorf("metadata query = %v, want empty", metadata)
	}
	afterMeta, err := cl.GetHistory(ctx, "query-1")
	if err != nil {
		t.Fatalf("history after metadata query: %v", err)
	}
	if len(afterMeta) != len(beforeMeta) {
		t.Errorf("metadata query changed history: %d -> %d events", len(beforeMeta), len(afterMeta))
	}
	for _, event := range afterMeta {
		if strings.Contains(event.Type, "Query") {
			t.Errorf("query added a history event of type %s", event.Type)
		}
	}

	// Close the workflow, then query the closed-clean run:
	// speculative delivery adds no events at all.
	if err := cl.SignalWorkflow(ctx, "query-1", "finish", "now", sdkclient.SignalOptions{}); err != nil {
		t.Fatalf("signal finish: %v", err)
	}
	var done string
	getCtx, getCancel := context.WithTimeout(ctx, 30*time.Second)
	defer getCancel()
	if err := handle.Get(getCtx, &done); err != nil {
		t.Fatalf("QueryWF get: %v", err)
	}
	if done != "done:now" {
		t.Errorf("QueryWF result = %q, want done:now", done)
	}
	closedHistory, err := cl.GetHistory(ctx, "query-1")
	if err != nil {
		t.Fatalf("history closed: %v", err)
	}
	qCtx, qCancel = context.WithTimeout(ctx, 30*time.Second)
	var closedStatus string
	if err := cl.QueryWorkflow(qCtx, "query-1", "status", nil, &closedStatus); err != nil {
		t.Fatalf("query closed status: %v", err)
	}
	qCancel()
	if closedStatus != "running" {
		t.Errorf("closed query status = %q, want running", closedStatus)
	}
	closedAfter, err := cl.GetHistory(ctx, "query-1")
	if err != nil {
		t.Fatalf("history closed after query: %v", err)
	}
	if len(closedAfter) != len(closedHistory) {
		t.Errorf("closed query changed history: %d -> %d events", len(closedHistory), len(closedAfter))
	}
	qCtx, qCancel = context.WithTimeout(ctx, 30*time.Second)
	var closedTrace string
	traceErr := cl.QueryWorkflow(qCtx, "query-1", "__stack_trace", nil, &closedTrace)
	qCancel()
	// Upstream: stack trace on a closed workflow is the
	// in-band QueryRejected{status} (queryworkflow/api.go:
	// 112-124), surfaced by the SDK as QueryRejectedError.
	var rejected *sdkclient.QueryRejectedError
	if !errors.As(traceErr, &rejected) {
		t.Errorf("closed stack trace err = %v, want QueryRejectedError", traceErr)
	}

	// --- Raw buffering + overflow behind an outstanding task.
	runRawOutcome, err := engine.StartWorkflow(ctx, &execution.StartRequest{
		NamespaceID:  nsID,
		Namespace:    nsName,
		WorkflowID:   "wf-qraw",
		WorkflowType: "Order",
		TaskQueue:    "q-query",
		RunID:        uuid.NewV7(),
		Input:        []byte(`{}`),
		RequestID:    "req-wf-qraw",
	})
	if err != nil {
		t.Fatalf("start wf-qraw: %v", err)
	}
	claim1, err := dispatcher.Poll(ctx, dispatch.PollRequest{
		NamespaceID: nsID,
		Queue:       "q-query",
		Identity:    "raw-1",
		Timeout:     10 * time.Second,
	})
	if err != nil {
		t.Fatalf("poll q-query: %v", err)
	}
	firstResult := make(chan QueryResult, 1)
	firstQueryID := uuid.NewV7().String()
	go func() {
		outcome, qerr := engine.QueryWorkflow(ctx, &execution.QueryRequest{
			NamespaceID: nsID,
			WorkflowID:  "wf-qraw",
			Type:        "status",
			Input:       []byte(`null`),
			QueryID:     firstQueryID,
		})
		firstResult <- QueryResult{
			Outcome: outcome,
			Err:     qerr,
		}
	}()
	h.Await(func(at *testawait.T) {
		hist, herr := engine.GetHistory(at.Context(), execution.HistoryRequest{NamespaceID: nsID, WorkflowID: "wf-qraw", Limit: 100})
		if herr != nil {
			at.Fatalf("wf-qraw history: %v", herr)
		}
		found := false
		for _, e := range hist {
			if e.Type == execution.EventWorkflowTaskStarted {
				found = true
			}
		}
		if !found {
			at.Fatalf("wf-qraw task not started")
		}
	})
	overflowCtx, overflowCancel := context.WithTimeout(ctx, 10*time.Second)
	_, overflowErr := engine.QueryWorkflow(overflowCtx, &execution.QueryRequest{
		NamespaceID: nsID,
		WorkflowID:  "wf-qraw",
		Type:        "status",
		Input:       []byte(`null`),
		QueryID:     uuid.NewV7().String(),
	})
	overflowCancel()
	if !errors.Is(overflowErr, execution.ErrQueryBufferOverflow) {
		t.Errorf("second buffered query err = %v, want ErrQueryBufferOverflow", overflowErr)
	}
	// Completing the outstanding task schedules the carrier
	// task that delivers the buffered query.
	if err := engine.CompleteWorkflowTask(ctx, execution.CompleteRequest{Token: claim1.Token}); err != nil {
		t.Fatalf("complete wf-qraw first task: %v", err)
	}
	claim2, err := dispatcher.Poll(ctx, dispatch.PollRequest{
		NamespaceID: nsID,
		Queue:       "q-query",
		Identity:    "raw-1",
		Timeout:     10 * time.Second,
	})
	if err != nil {
		t.Fatalf("poll q-query carrier: %v", err)
	}
	if claim2.QueryID != firstQueryID || claim2.QueryType != "status" {
		t.Errorf("carrier query = %q/%q, want %q/status", claim2.QueryID, claim2.QueryType, firstQueryID)
	}
	if err := engine.CompleteQueryTask(ctx, &execution.CompleteQueryRequest{
		Token:          claim2.Token,
		QueryID:        firstQueryID,
		Answer:         []byte(`"answered"`),
		AnswerMetadata: map[string]string{"encoding": "json"},
	}); err != nil {
		t.Fatalf("complete query: %v", err)
	}
	select {
	case result := <-firstResult:
		if result.Err != nil {
			t.Errorf("first query err = %v", result.Err)
		} else if string(result.Outcome.AnswerData) != `"answered"` {
			t.Errorf("first query answer = %s, want \"answered\"", result.Outcome.AnswerData)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("first query never answered")
	}
	// Unknown query completion is rejected.
	if err := engine.CompleteQueryTask(ctx, &execution.CompleteQueryRequest{
		Token:   claim2.Token,
		QueryID: firstQueryID,
		Answer:  []byte(`"again"`),
	}); !errors.Is(err, execution.ErrQueryNotFound) {
		t.Errorf("double complete query err = %v, want ErrQueryNotFound", err)
	}
	if err := engine.CompleteWorkflowTask(ctx, execution.CompleteRequest{
		Token: claim2.Token,
		Commands: []execution.Command{
			{
				Kind:   "CompleteWorkflow",
				Result: jsontext.Value(`"done"`),
			},
		},
	}); err != nil {
		t.Fatalf("complete wf-qraw terminal: %v", err)
	}
	if runRawOutcome.RunID == (uuid.UUID{}) {
		t.Fatal("start wf-qraw returned zero run id")
	}

	// --- Closed before first task completes: reject.
	runClosedOutcome, err := engine.StartWorkflow(ctx, &execution.StartRequest{
		NamespaceID:  nsID,
		Namespace:    nsName,
		WorkflowID:   "wf-qclosed",
		WorkflowType: "Order",
		TaskQueue:    "q-query-closed",
		RunID:        uuid.NewV7(),
		Input:        []byte(`{}`),
		RequestID:    "req-wf-qclosed",
	})
	if err != nil {
		t.Fatalf("start wf-qclosed: %v", err)
	}
	if _, err := dispatcher.Poll(ctx, dispatch.PollRequest{
		NamespaceID: nsID,
		Queue:       "q-query-closed",
		Identity:    "raw-1",
		Timeout:     10 * time.Second,
	}); err != nil {
		t.Fatalf("poll q-query-closed: %v", err)
	}
	if err := engine.CloseExecution(ctx, execution.CloseRequest{
		NamespaceID: nsID,
		WorkflowID:  "wf-qclosed",
		RunID:       runClosedOutcome.RunID,
		Status:      "terminated",
	}); err != nil {
		t.Fatalf("close wf-qclosed: %v", err)
	}
	_, closedErr := engine.QueryWorkflow(ctx, &execution.QueryRequest{
		NamespaceID: nsID,
		WorkflowID:  "wf-qclosed",
		Type:        "status",
		Input:       []byte(`null`),
		QueryID:     uuid.NewV7().String(),
	})
	// Upstream: closed before first workflow task started is
	// WorkflowNotReady (queryworkflow/api.go:137-140), not a
	// reject-condition outcome.
	if !errors.Is(closedErr, execution.ErrWorkflowNotReady) {
		t.Errorf("closed-before-first query err = %v, want ErrWorkflowNotReady", closedErr)
	}

	// --- Failed task attempt >= 3: reject immediately.
	runFailOutcome, err := engine.StartWorkflow(ctx, &execution.StartRequest{
		NamespaceID:  nsID,
		Namespace:    nsName,
		WorkflowID:   "wf-qfail",
		WorkflowType: "Order",
		TaskQueue:    "q-query-fail",
		RunID:        uuid.NewV7(),
		Input:        []byte(`{}`),
		RequestID:    "req-wf-qfail",
	})
	if err != nil {
		t.Fatalf("start wf-qfail: %v", err)
	}
	if runFailOutcome.RunID == (uuid.UUID{}) {
		t.Fatal("start wf-qfail returned zero run id")
	}
	for attempt := int32(1); attempt <= 3; attempt++ {
		claim, err := dispatcher.Poll(ctx, dispatch.PollRequest{
			NamespaceID: nsID,
			Queue:       "q-query-fail",
			Identity:    "raw-1",
			Timeout:     10 * time.Second,
		})
		if err != nil {
			t.Fatalf("poll q-query-fail attempt %d: %v", attempt, err)
		}
		if claim.Attempt != attempt {
			t.Fatalf("wf-qfail claim attempt = %d, want %d", claim.Attempt, attempt)
		}
		if err := engine.TimeoutWorkflowTask(ctx, execution.TimeoutRequest{Token: claim.Token}); err != nil {
			t.Fatalf("timeout wf-qfail attempt %d: %v", attempt, err)
		}
	}
	_, failErr := engine.QueryWorkflow(ctx, &execution.QueryRequest{
		NamespaceID: nsID,
		WorkflowID:  "wf-qfail",
		Type:        "status",
		Input:       []byte(`null`),
		QueryID:     uuid.NewV7().String(),
	})
	// Upstream: attempt >= 3 fails fast with WorkflowNotReady
	// (queryworkflow/api.go:155-163).
	if !errors.Is(failErr, execution.ErrWorkflowNotReady) {
		t.Errorf("query at failed attempt 3 err = %v, want ErrWorkflowNotReady", failErr)
	}

	// --- Validation.
	if _, err := engine.QueryWorkflow(ctx, &execution.QueryRequest{
		NamespaceID: nsID,
		WorkflowID:  "wf-missing",
		Type:        "status",
		QueryID:     uuid.NewV7().String(),
	}); !errors.Is(err, execution.ErrExecutionNotFound) {
		t.Errorf("query missing err = %v, want ErrExecutionNotFound", err)
	}
	if _, err := engine.QueryWorkflow(ctx, &execution.QueryRequest{
		NamespaceID: nsID,
		WorkflowID:  "wf-qraw",
		Type:        "",
		QueryID:     uuid.NewV7().String(),
	}); !errors.Is(err, execution.ErrInvalidQuery) {
		t.Errorf("query empty type err = %v, want ErrInvalidQuery", err)
	}
}
