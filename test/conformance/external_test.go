//go:build integration

package conformance_test

import (
	"context"
	"net"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/hambosto/chronos/internal/execution"
	sdkclient "github.com/hambosto/chronos/sdk/client"
	"github.com/hambosto/chronos/sdk/worker"
	"github.com/hambosto/chronos/sdk/workflow"
	"github.com/hambosto/chronos/test/testawait"
)

// TestConformance_W16_external proves external signal and
// cancel (W16, section 7.7): SignalExternal /
// RequestCancelExternal commands append initiated events and
// outbox rows in the sender transaction, delivery folds
// ExternalSignaled/ExternalCancelRequested or
// ExternalSignalFailed/ExternalCancelFailed into the sender,
// control rides verbatim, child_workflow_only restricts
// delivery to children of the sender, cross-namespace
// targets are rejected before any outbox row while the flag
// is off, and duplicate delivery is idempotent on the
// initiating event ID (DECISIONS §92(11)).
func TestConformance_W16_external(t *testing.T) {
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
	nsID := h.NamespaceID()
	nsName := h.Namespace()
	runCtx, runCancel := context.WithCancel(ctx)
	runErr := make(chan error, 1)
	go func() { runErr <- h.Server().Run(runCtx) }()
	t.Cleanup(func() { h.StopTimerServer(runCancel, runErr) })
	h.WaitListening(addr)
	cl := h.TimerClient(addr, "external-test")
	h.RunTimerWorker(cl, "ext-queue", "ext-worker", func(w *worker.Worker) error {
		if err := w.RegisterWorkflow("Receiver", func(wctx workflow.Context, _ any) (any, error) {
			var value string
			if err := workflow.NewSignalChannel(wctx, "ping").Decode(wctx, &value); err != nil {
				return nil, err
			}
			return "got:" + value, nil
		}); err != nil {
			return err
		}
		if err := w.RegisterWorkflow("SignalSender", func(wctx workflow.Context, input any) (any, error) {
			target := "ext-target"
			if text, ok := input.(string); ok && text != "" {
				target = text
			}
			if _, err := workflow.SignalExternalWorkflow(wctx, target, "ping", "hello").Get(wctx); err != nil {
				return nil, err
			}
			// Park on a signal so the outcome folds while the
			// sender is still alive and observable.
			var release string
			if err := workflow.NewSignalChannel(wctx, "release").Decode(wctx, &release); err != nil {
				return nil, err
			}
			return release, nil
		}); err != nil {
			return err
		}
		if err := w.RegisterWorkflow("SignalMissing", func(wctx workflow.Context, _ any) (any, error) {
			// Branch on the outcome future: a missing target
			// resolves ErrUnknownExternalWorkflow. Park on the
			// release channel first so the test observes the
			// folded failure event while the sender is alive,
			// then return the outcome text.
			_, sigErr := workflow.SignalExternalWorkflow(wctx, "no-such-workflow", "ping", "hello").Get(wctx)
			var release string
			if err := workflow.NewSignalChannel(wctx, "release").Decode(wctx, &release); err != nil {
				return nil, err
			}
			if sigErr != nil {
				return sigErr.Error(), nil
			}
			return release, nil
		}); err != nil {
			return err
		}
		if err := w.RegisterWorkflow("CancelSender", func(wctx workflow.Context, _ any) (any, error) {
			if _, err := workflow.RequestCancelExternalWorkflow(wctx, "ext-target", &workflow.ExternalOptions{Reason: "stop please"}).Get(wctx); err != nil {
				return nil, err
			}
			var release string
			if err := workflow.NewSignalChannel(wctx, "release").Decode(wctx, &release); err != nil {
				return nil, err
			}
			return release, nil
		}); err != nil {
			return err
		}
		if err := w.RegisterWorkflow("ChildOnlySender", func(wctx workflow.Context, _ any) (any, error) {
			ctx := workflow.WithExternalSignalOptions(wctx, &workflow.ExternalOptions{ChildWorkflowOnly: true})
			_, sigErr := workflow.SignalExternalWorkflow(ctx, "ext-target", "ping", "hello").Get(wctx)
			var release string
			if err := workflow.NewSignalChannel(wctx, "release").Decode(wctx, &release); err != nil {
				return nil, err
			}
			if sigErr != nil {
				return sigErr.Error(), nil
			}
			return release, nil
		}); err != nil {
			return err
		}
		if err := w.RegisterWorkflow("CrossNamespaceSender", func(wctx workflow.Context, input any) (any, error) {
			otherNS, _ := input.(string)
			ctx := workflow.WithExternalSignalOptions(wctx, &workflow.ExternalOptions{Namespace: otherNS})
			if _, err := workflow.SignalExternalWorkflow(ctx, "ext-target", "ping", "hello").Get(wctx); err != nil {
				return nil, err
			}
			return "sent", nil
		}); err != nil {
			return err
		}
		return nil
	})

	pool, err := pgxpool.New(ctx, h.DSN())
	if err != nil {
		t.Fatalf("pool: %v", err)
	}
	t.Cleanup(pool.Close)

	// Start/release helpers are Harness methods defined below
	// (section 18.2 bans assigned test closures).

	// Signal success: the target receives the signal and the
	// sender folds ExternalSignaled.
	t.Run("signal success", func(t *testing.T) {
		target := h.StartExternalClient(cl, ctx, "ext-target", "Receiver", "")
		sender := h.StartExternalClient(cl, ctx, "signal-sender", "SignalSender", "")
		h.WaitHistoryType(engine, ctx, "signal-sender", execution.EventExternalSignaled)
		initated := h.CountHistoryType(engine, ctx, "signal-sender", execution.EventExternalSignalInitiated)
		if initated != 1 {
			t.Fatalf("initiated = %d, want 1", initated)
		}
		var out string
		if err := target.Get(ctx, &out); err != nil {
			t.Fatalf("target get: %v", err)
		}
		if out != "got:hello" {
			t.Fatalf("target result = %q, want got:hello", out)
		}
		h.ReleaseExternal(engine, ctx, "signal-sender")
		var senderOut string
		if err := sender.Get(ctx, &senderOut); err != nil {
			t.Fatalf("sender get: %v", err)
		}
	})

	// Signal failure: a missing target folds
	// ExternalSignalFailed{ExternalWorkflowExecutionNotFound}.
	t.Run("signal failure missing target", func(t *testing.T) {
		sender := h.StartExternalClient(cl, ctx, "signal-missing", "SignalMissing", "")
		failed := h.WaitHistoryType(engine, ctx, "signal-missing", execution.EventExternalSignalFailed)
		if len(failed) == 0 {
			t.Fatal("no ExternalSignalFailed")
		}
		h.ReleaseExternal(engine, ctx, "signal-missing")
		var out string
		if err := sender.Get(ctx, &out); err != nil {
			t.Fatalf("sender get: %v", err)
		}
		// The workflow branched on the future error.
		if out != workflow.ErrUnknownExternalWorkflow.Error() {
			t.Fatalf("missing-target outcome = %q, want %q", out, workflow.ErrUnknownExternalWorkflow.Error())
		}
	})

	// Cancel success: the target gains
	// ExecutionCancelRequested once; the sender folds
	// ExternalCancelRequested.
	t.Run("cancel success", func(t *testing.T) {
		// Receiver parks on a signal; cancel lands as an
		// event (cooperative reaction is M6.3 scope).
		h.StartExternalClient(cl, ctx, "ext-target", "Receiver", "")
		sender := h.StartExternalClient(cl, ctx, "cancel-sender", "CancelSender", "")
		h.WaitHistoryType(engine, ctx, "cancel-sender", execution.EventExternalCancelRequested)
		h.WaitHistoryType(engine, ctx, "ext-target", execution.EventExecutionCancelRequested)
		h.ReleaseExternal(engine, ctx, "cancel-sender")
		var out string
		if err := sender.Get(ctx, &out); err != nil {
			t.Fatalf("sender get: %v", err)
		}
	})

	// child_workflow_only: a non-child target fails with
	// ExternalWorkflowExecutionNotFound.
	t.Run("child workflow only rejects non-child", func(t *testing.T) {
		sender := h.StartExternalClient(cl, ctx, "childonly-sender", "ChildOnlySender", "")
		failed := h.WaitHistoryType(engine, ctx, "childonly-sender", execution.EventExternalSignalFailed)
		if len(failed) == 0 {
			t.Fatal("no ExternalSignalFailed for non-child target")
		}
		h.ReleaseExternal(engine, ctx, "childonly-sender")
		var out string
		if err := sender.Get(ctx, &out); err != nil {
			t.Fatalf("sender get: %v", err)
		}
		if out != workflow.ErrUnknownExternalWorkflow.Error() {
			t.Fatalf("child-only outcome = %q, want %q", out, workflow.ErrUnknownExternalWorkflow.Error())
		}
	})

	// Cross-namespace rejection: a signal naming another
	// namespace fails validation before any outbox row/event
	// (DECISIONS §92(7)); the workflow task fails with the
	// BadSignalExternalAttributes cause and no
	// ExternalSignalInitiated lands.
	t.Run("cross namespace rejected", func(t *testing.T) {
		_, serr := cl.ExecuteWorkflow(ctx, &sdkclient.WorkflowOptions{
			ID:           "cross-sender",
			WorkflowType: "CrossNamespaceSender",
			TaskQueue:    "ext-queue",
			Args:         []any{nsName + "-other"},
		})
		if serr != nil {
			t.Fatalf("start cross sender: %v", serr)
		}
		// The completion carrying the cross-namespace command
		// is rejected at validation: no initiated event, no
		// outbox row, and the target never receives a signal.
		// (The task itself stays started — timeout-driven
		// reschedule is the M4.2 mechanism, attempt>1 — what
		// §92(7) forbids is the event/outbox write.)
		// Semantic settle: the rejected completion reschedules the task;
		// poll until the sender history shows the failed task instead of sleeping.
		h.Await(func(at *testawait.T) {
			hist, herr := engine.GetHistory(at.Context(), execution.HistoryRequest{NamespaceID: nsID, WorkflowID: "cross-sender", Limit: 100})
			if herr != nil {
				at.Fatalf("cross history: %v", herr)
			}
			found := false
			for _, e := range hist {
				if e.Type == execution.EventWorkflowTaskFailed || e.Type == execution.EventWorkflowTaskTimedOut {
					found = true
				}
			}
			if !found {
				at.Fatalf("cross-sender task not yet failed")
			}
		})
		history, herr := engine.GetHistory(ctx, execution.HistoryRequest{
			NamespaceID: nsID,
			WorkflowID:  "cross-sender",
			Limit:       100,
		})
		if herr != nil {
			t.Fatalf("cross sender history: %v", herr)
		}
		for _, event := range history {
			if event.Type == execution.EventExternalSignalInitiated {
				t.Fatalf("cross-namespace signal initiated an event (must reject first)")
			}
		}
		var rows int
		if err := pool.QueryRow(ctx, `
			SELECT count(*) FROM outbox_tasks
			WHERE namespace_id = $1 AND kind = 'external_signal'
			  AND source_workflow_id = 'cross-sender'`, nsID).Scan(&rows); err != nil {
			t.Fatalf("count cross outbox rows: %v", err)
		}
		if rows != 0 {
			t.Fatalf("cross-namespace outbox rows = %d, want 0 (rejected before outbox)", rows)
		}
	})

	// Duplicate delivery idempotency: a synthetic duplicate
	// outbox row for the same initiating event folds no
	// second outcome and delivers no second signal.
	t.Run("duplicate delivery idempotent", func(t *testing.T) {
		h.StartExternalClient(cl, ctx, "dup-target", "Receiver", "")
		sender := h.StartExternalClient(cl, ctx, "dup-sender", "SignalSender", "dup-target")
		h.WaitHistoryType(engine, ctx, "dup-sender", execution.EventExternalSignaled)
		before := h.CountHistoryType(engine, ctx, "dup-sender", execution.EventExternalSignaled)
		var payload []byte
		var sourceRun string
		err := pool.QueryRow(ctx, `
			SELECT payload, source_run_id::text FROM outbox_tasks
			WHERE namespace_id = $1 AND kind = 'external_signal'
			ORDER BY id DESC LIMIT 1`, nsID).Scan(&payload, &sourceRun)
		if err == nil {
			var rowID int64
			if err := pool.QueryRow(ctx, `
				INSERT INTO outbox_tasks (namespace_id, kind, source_workflow_id, source_run_id, payload, attempts, visible_at)
				VALUES ($1, 'external_signal', 'dup-sender', $2, $3, 0, now())
				RETURNING id`, nsID, sourceRun, payload).Scan(&rowID); err != nil {
				t.Fatalf("insert duplicate row: %v", err)
			}
			if _, _, err := h.Server().Delivery().ProcessOutbox(ctx); err != nil {
				t.Fatalf("process duplicate: %v", err)
			}
			if _, err := pool.Exec(ctx, `DELETE FROM outbox_tasks WHERE id = $1`, rowID); err != nil {
				t.Fatalf("cleanup duplicate row: %v", err)
			}
		}
		after := h.CountHistoryType(engine, ctx, "dup-sender", execution.EventExternalSignaled)
		if after != before {
			t.Fatalf("signaled outcomes after duplicate = %d, want %d", after, before)
		}
		h.ReleaseExternal(engine, ctx, "dup-sender")
		var out string
		if err := sender.Get(ctx, &out); err != nil {
			t.Fatalf("sender get: %v", err)
		}
	})
}

// ReleaseExternal signals one parked external-test sender to
// complete (external-test lifecycle helper).
func (h *Harness) ReleaseExternal(engine *execution.Service, ctx context.Context, id string) {
	h.t.Helper()
	if err := engine.SignalWorkflow(ctx, &execution.SignalRequest{
		NamespaceID: h.NamespaceID(),
		WorkflowID:  id,
		Name:        "release",
		Input:       []byte(`"rel"`),
	}); err != nil {
		h.t.Fatalf("release %s: %v", id, err)
	}
}

// StartExternalClient starts one external-test workflow on
// the ext queue (external-test lifecycle helper).
func (h *Harness) StartExternalClient(cl *sdkclient.Client, ctx context.Context, id, workflowType, input string) *sdkclient.WorkflowHandle {
	h.t.Helper()
	opts := &sdkclient.WorkflowOptions{
		ID:           id,
		WorkflowType: workflowType,
		TaskQueue:    "ext-queue",
	}
	if input != "" {
		opts.Args = []any{input}
	}
	handle, serr := cl.ExecuteWorkflow(ctx, opts)
	if serr != nil {
		h.t.Fatalf("start %s: %v", id, serr)
	}
	return handle
}
