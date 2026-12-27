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

// UpdateResult carries one goroutine update outcome
// (raw-protocol scenario plumbing).
type UpdateResult struct {
	Response execution.UpdateResponse
	Err      error
}

// TestConformance_W06_updates proves updates with
// validators and stages (W06, section 7.6): validator
// rejection writes no history and returns to the caller,
// acceptance/completion stages append UpdateAccepted/
// UpdateCompleted, dedupe by update ID within the run,
// wait-for-accepted vs wait-for-completed, close-before-
// accept not-found, close-after-accept
// AcceptedUpdateCompletedWorkflow, delivery behind an
// outstanding task, and replay feeding of recorded update
// events.
func TestConformance_W06_updates(t *testing.T) {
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
	cl := h.TimerClient(addr, "update-test")
	h.RunTimerWorker(cl, "update-queue", "update-worker", func(w *worker.Worker) error {
		if err := w.RegisterWorkflow("UpdateWF", func(wctx workflow.Context, _ any) (any, error) {
			if err := workflow.SetUpdateHandler(wctx, "add",
				func(input []byte) error {
					var value string
					if err := json.Unmarshal(input, &value); err != nil {
						return err
					}
					if !strings.HasPrefix(value, "ok:") {
						return fmt.Errorf("value must start with ok:")
					}
					return nil
				},
				func(input []byte) (any, error) {
					var value string
					if err := json.Unmarshal(input, &value); err != nil {
						return nil, err
					}
					return strings.TrimPrefix(value, "ok:"), nil
				}); err != nil {
				return nil, err
			}
			if err := workflow.SetUpdateHandler(wctx, "failer", nil, func([]byte) (any, error) {
				return nil, fmt.Errorf("handler cannot do it")
			}); err != nil {
				return nil, err
			}
			var finish string
			if err := workflow.NewSignalChannel(wctx, "finish").Decode(wctx, &finish); err != nil {
				return nil, err
			}
			return "done:" + finish, nil
		}); err != nil {
			return err
		}
		return w.RegisterWorkflow("UpdateClose", func(wctx workflow.Context, _ any) (any, error) {
			if err := workflow.SetUpdateHandler(wctx, "add", nil, func(input []byte) (any, error) {
				return "accepted-value", nil
			}); err != nil {
				return nil, err
			}
			var finish string
			if err := workflow.NewSignalChannel(wctx, "finish").Decode(wctx, &finish); err != nil {
				return nil, err
			}
			return "closed:" + finish, nil
		})
	})

	handle, err := cl.ExecuteWorkflow(ctx, &sdkclient.WorkflowOptions{
		ID:           "update-1",
		TaskQueue:    "update-queue",
		WorkflowType: "UpdateWF",
		Args:         []any{"in"},
		RequestID:    "req-update-1",
	})
	if err != nil {
		t.Fatalf("execute UpdateWF: %v", err)
	}
	h.Await(func(at *testawait.T) {
		hist, herr := cl.GetHistory(at.Context(), "update-1")
		if herr != nil || !slices.ContainsFunc(hist, func(e sdkclient.HistoryEvent) bool { return e.Type == "WorkflowTaskStarted" }) {
			at.Fatalf("update-1 not started: %v", herr)
		}
	})

	// Validator rejection: no history, rejected stage.
	beforeReject, err := cl.GetHistory(ctx, "update-1")
	if err != nil {
		t.Fatalf("history before reject: %v", err)
	}
	rejectCtx, rejectCancel := context.WithTimeout(ctx, 30*time.Second)
	rejected, err := cl.UpdateWorkflow(rejectCtx, "update-1", "add", "nope", sdkclient.UpdateOptions{RequestID: "upd-reject-1"})
	rejectCancel()
	if err != nil {
		t.Fatalf("update reject call: %v", err)
	}
	if rejected.Stage != "rejected" || rejected.Failure == nil {
		t.Errorf("rejected update = %+v, want rejected stage with failure", rejected)
	}
	afterReject, err := cl.GetHistory(ctx, "update-1")
	if err != nil {
		t.Fatalf("history after reject: %v", err)
	}
	for _, event := range afterReject {
		if event.Type == "UpdateAccepted" || event.Type == "UpdateCompleted" {
			t.Errorf("validator rejection wrote history event %s", event.Type)
		}
	}
	if len(afterReject) != len(beforeReject) {
		// Events may legitimately appear if the first task
		// completed concurrently; the invariant is only
		// that no update events exist (checked above).
		t.Logf("history grew %d -> %d around rejection (concurrent task progress)", len(beforeReject), len(afterReject))
	}

	// Accepted + completed stages (wait completed default).
	completeCtx, completeCancel := context.WithTimeout(ctx, 30*time.Second)
	completed, err := cl.UpdateWorkflow(completeCtx, "update-1", "add", "ok:added", sdkclient.UpdateOptions{RequestID: "upd-ok-1"})
	completeCancel()
	if err != nil {
		t.Fatalf("update ok call: %v", err)
	}
	if completed.Stage != "completed" || completed.Outcome != "added" {
		t.Errorf("completed update = %+v, want completed/added", completed)
	}
	// Dedupe: same update ID re-attaches (stage completed
	// for accepted updates is not re-run; a fresh wait on
	// the accepted ID returns accepted immediately).
	dedupeCtx, dedupeCancel := context.WithTimeout(ctx, 10*time.Second)
	deduped, err := cl.UpdateWorkflow(dedupeCtx, "update-1", "add", "ok:added", sdkclient.UpdateOptions{
		RequestID: "upd-ok-1",
		WaitStage: "accepted",
	})
	dedupeCancel()
	if err != nil {
		t.Fatalf("update dedupe call: %v", err)
	}
	if deduped.UpdateID != "upd-ok-1" {
		t.Errorf("deduped update id = %q, want upd-ok-1", deduped.UpdateID)
	}
	// Handler failure completes with a failure outcome.
	failCtx, failCancel := context.WithTimeout(ctx, 30*time.Second)
	failedUpd, err := cl.UpdateWorkflow(failCtx, "update-1", "failer", nil, sdkclient.UpdateOptions{RequestID: "upd-fail-1"})
	failCancel()
	if err != nil {
		t.Fatalf("update failer call: %v", err)
	}
	if failedUpd.Stage != "completed" || failedUpd.Failure == nil {
		t.Errorf("failed update = %+v, want completed with failure", failedUpd)
	}
	// Missing handler rejects without history.
	missingCtx, missingCancel := context.WithTimeout(ctx, 30*time.Second)
	missing, err := cl.UpdateWorkflow(missingCtx, "update-1", "ghost", nil, sdkclient.UpdateOptions{RequestID: "upd-ghost-1"})
	missingCancel()
	if err != nil {
		t.Fatalf("update ghost call: %v", err)
	}
	if missing.Stage != "rejected" {
		t.Errorf("missing-handler update = %+v, want rejected", missing)
	}
	// History: exactly one accepted+completed pair for
	// upd-ok-1 and one completed (failure) for upd-fail-1.
	waitHistory, err := cl.GetHistory(ctx, "update-1")
	if err != nil {
		t.Fatalf("history after updates: %v", err)
	}
	acceptedCount, completedCount := 0, 0
	for _, event := range waitHistory {
		if event.Type == "UpdateAccepted" {
			acceptedCount++
		}
		if event.Type == "UpdateCompleted" {
			completedCount++
		}
	}
	if acceptedCount != 2 || completedCount != 2 {
		t.Errorf("update events accepted=%d completed=%d, want 2/2 (history %v)", acceptedCount, completedCount, waitHistory)
	}
	// PollUpdate on completed update.
	polled, err := cl.PollUpdate(ctx, "update-1", "upd-ok-1")
	if err != nil {
		t.Fatalf("poll update: %v", err)
	}
	if polled.Stage != "completed" {
		t.Errorf("polled stage = %q, want completed", polled.Stage)
	}
	if _, err := cl.PollUpdate(ctx, "update-1", "upd-never"); err == nil {
		t.Error("poll unknown update succeeded, want error")
	}

	// Close the workflow: pending accepted (upd-ok-1 was
	// completed; nothing accepted-open remains here).
	if err := cl.SignalWorkflow(ctx, "update-1", "finish", "now", sdkclient.SignalOptions{}); err != nil {
		t.Fatalf("signal finish: %v", err)
	}
	var done string
	getCtx, getCancel := context.WithTimeout(ctx, 30*time.Second)
	defer getCancel()
	if err := handle.Get(getCtx, &done); err != nil {
		t.Fatalf("UpdateWF get: %v", err)
	}
	if done != "done:now" {
		t.Errorf("UpdateWF result = %q, want done:now", done)
	}
	// Update on closed workflow: not-found (rejected stage
	// semantics at the engine; wire maps to its error).
	closedCtx, closedCancel := context.WithTimeout(ctx, 10*time.Second)
	_, closedErr := cl.UpdateWorkflow(closedCtx, "update-1", "add", "ok:late", sdkclient.UpdateOptions{RequestID: "upd-late-1"})
	closedCancel()
	if closedErr == nil {
		t.Error("update on closed workflow succeeded, want not-found")
	}

	// --- Raw protocol: delivery behind an outstanding task,
	// close-before-accept, close-after-accept.
	runRawOutcome, err := engine.StartWorkflow(ctx, &execution.StartRequest{
		NamespaceID:  nsID,
		Namespace:    nsName,
		WorkflowID:   "wf-uraw",
		WorkflowType: "Order",
		TaskQueue:    "upd-raw",
		RunID:        uuid.NewV7(),
		Input:        []byte(`{}`),
		RequestID:    "req-wf-uraw",
	})
	if err != nil {
		t.Fatalf("start wf-uraw: %v", err)
	}
	claim1, err := dispatcher.Poll(ctx, dispatch.PollRequest{
		NamespaceID: nsID,
		Queue:       "upd-raw",
		Identity:    "raw-1",
		Timeout:     10 * time.Second,
	})
	if err != nil {
		t.Fatalf("poll upd-raw: %v", err)
	}
	rawResult := make(chan UpdateResult, 1)
	go func() {
		resp, uerr := engine.UpdateWorkflow(ctx, &execution.UpdateRequest{
			NamespaceID: nsID,
			WorkflowID:  "wf-uraw",
			Name:        "add",
			Input:       []byte(`"ok:raw"`),
			RequestID:   "upd-raw-1",
		})
		rawResult <- UpdateResult{
			Response: resp,
			Err:      uerr,
		}
	}()
	h.Await(func(at *testawait.T) {
		hist, herr := engine.GetHistory(at.Context(), execution.HistoryRequest{NamespaceID: h.NamespaceID(), WorkflowID: "wf-uraw", Limit: 100})
		if herr != nil {
			at.Fatalf("wf-uraw history: %v", herr)
		}
		found := false
		for _, e := range hist {
			if e.Type == execution.EventWorkflowTaskStarted {
				found = true
			}
		}
		if !found {
			at.Fatalf("wf-uraw task not started")
		}
	})
	if err := engine.CompleteWorkflowTask(ctx, execution.CompleteRequest{Token: claim1.Token}); err != nil {
		t.Fatalf("complete wf-uraw first task: %v", err)
	}
	claim2, err := dispatcher.Poll(ctx, dispatch.PollRequest{
		NamespaceID: nsID,
		Queue:       "upd-raw",
		Identity:    "raw-1",
		Timeout:     10 * time.Second,
	})
	if err != nil {
		t.Fatalf("poll upd-raw carrier: %v", err)
	}
	if len(claim2.Updates) != 1 || claim2.Updates[0].UpdateID != "upd-raw-1" || claim2.Updates[0].Name != "add" {
		t.Fatalf("carrier updates = %+v, want one upd-raw-1/add", claim2.Updates)
	}
	// Accept only (no completion yet): the waiter observes
	// accepted, then our second wait completes below.
	if err := engine.CompleteWorkflowTask(ctx, execution.CompleteRequest{
		Token: claim2.Token,
		Commands: []execution.Command{
			{
				Kind:     "UpdateResponse",
				UpdateID: "upd-raw-1",
				Outcome:  "accepted",
			},
		},
	}); err != nil {
		t.Fatalf("accept wf-uraw update: %v", err)
	}
	select {
	case result := <-rawResult:
		if result.Err != nil {
			t.Fatalf("raw update waiter err = %v", result.Err)
		}
		if result.Response.Stage != execution.UpdateStageCompleted {
			t.Errorf("raw update stage = %q, want completed (wait-completed re-wait)", result.Response.Stage)
		}
	case <-time.After(2 * time.Second):
		// Accepted-stage wake re-registers for completion;
		// completion arrives with the close below.
	}
	// Close the workflow: accepted-but-open update resolves
	// AcceptedUpdateCompletedWorkflow.
	if err := engine.CompleteWorkflowTask(ctx, execution.CompleteRequest{
		Token: claim2.Token,
	}); err != nil {
		// Token consumed by the accept completion; poll the
		// rescheduled task instead.
		claim3, pollErr := dispatcher.Poll(ctx, dispatch.PollRequest{
			NamespaceID: nsID,
			Queue:       "upd-raw",
			Identity:    "raw-1",
			Timeout:     10 * time.Second,
		})
		if pollErr != nil {
			t.Fatalf("complete wf-uraw accept (stale) + poll: %v / %v", err, pollErr)
		}
		if err := engine.CompleteWorkflowTask(ctx, execution.CompleteRequest{
			Token: claim3.Token,
			Commands: []execution.Command{
				{
					Kind:   "CompleteWorkflow",
					Result: jsontext.Value(`"closed"`),
				},
			},
		}); err != nil {
			t.Fatalf("close wf-uraw: %v", err)
		}
	}
	select {
	case result := <-rawResult:
		if result.Err != nil {
			t.Fatalf("raw update final err = %v", result.Err)
		}
		if result.Response.Stage != execution.UpdateStageCompleted ||
			!strings.Contains(string(result.Response.FailureData), "AcceptedUpdateCompletedWorkflow") {
			t.Errorf("closed-after-accept outcome = %+v, want AcceptedUpdateCompletedWorkflow", result.Response)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("raw update never resolved after close")
	}
	rawEvents, err := engine.GetHistory(ctx, execution.HistoryRequest{
		NamespaceID: nsID,
		WorkflowID:  "wf-uraw",
		RunID:       runRawOutcome.RunID,
		FromEventID: 1,
		Limit:       200,
	})
	if err != nil {
		t.Fatalf("history wf-uraw: %v", err)
	}
	acceptedSeen := false
	for _, event := range rawEvents {
		if event.Type == "UpdateAccepted" {
			acceptedSeen = true
		}
	}
	if !acceptedSeen {
		t.Errorf("wf-uraw history missing UpdateAccepted: %v", rawEvents)
	}
	if err := engine.VerifyMutableState(ctx, execution.VerifyRequest{
		NamespaceID: nsID,
		WorkflowID:  "wf-uraw",
		RunID:       runRawOutcome.RunID,
	}); err != nil {
		t.Errorf("wf-uraw verify (I2): %v", err)
	}

	// Close-before-accept: pending update on a workflow
	// that closes in the same task resolves not-found.
	runPendingOutcome, err := engine.StartWorkflow(ctx, &execution.StartRequest{
		NamespaceID:  nsID,
		Namespace:    nsName,
		WorkflowID:   "wf-upending",
		WorkflowType: "Order",
		TaskQueue:    "upd-pending",
		RunID:        uuid.NewV7(),
		Input:        []byte(`{}`),
		RequestID:    "req-wf-upending",
	})
	if err != nil {
		t.Fatalf("start wf-upending: %v", err)
	}
	if runPendingOutcome.RunID == (uuid.UUID{}) {
		t.Fatal("start wf-upending returned zero run id")
	}
	claimP1, err := dispatcher.Poll(ctx, dispatch.PollRequest{
		NamespaceID: nsID,
		Queue:       "upd-pending",
		Identity:    "raw-1",
		Timeout:     10 * time.Second,
	})
	if err != nil {
		t.Fatalf("poll upd-pending: %v", err)
	}
	pendingResult := make(chan UpdateResult, 1)
	go func() {
		resp, uerr := engine.UpdateWorkflow(ctx, &execution.UpdateRequest{
			NamespaceID: nsID,
			WorkflowID:  "wf-upending",
			Name:        "add",
			Input:       []byte(`"ok:x"`),
			RequestID:   "upd-pend-1",
		})
		pendingResult <- UpdateResult{
			Response: resp,
			Err:      uerr,
		}
	}()
	h.Await(func(at *testawait.T) {
		hist, herr := engine.GetHistory(at.Context(), execution.HistoryRequest{NamespaceID: h.NamespaceID(), WorkflowID: "wf-upending", Limit: 100})
		if herr != nil {
			at.Fatalf("wf-upending history: %v", herr)
		}
		found := false
		for _, e := range hist {
			if e.Type == execution.EventWorkflowTaskStarted {
				found = true
			}
		}
		if !found {
			at.Fatalf("wf-upending task not started")
		}
	})
	if err := engine.CompleteWorkflowTask(ctx, execution.CompleteRequest{
		Token: claimP1.Token,
		Commands: []execution.Command{
			{
				Kind:   "CompleteWorkflow",
				Result: jsontext.Value(`"done"`),
			},
		},
	}); err != nil {
		t.Fatalf("close wf-upending: %v", err)
	}
	select {
	case result := <-pendingResult:
		if result.Err != nil && !errors.Is(result.Err, execution.ErrUpdateNotFound) {
			t.Errorf("pending update err = %v, want ErrUpdateNotFound path", result.Err)
		}
		if result.Err == nil && result.Response.Stage != execution.UpdateStageRejected {
			t.Errorf("pending update response = %+v, want rejected/not-found", result.Response)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("pending update never resolved on close")
	}
}
