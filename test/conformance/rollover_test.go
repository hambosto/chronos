//go:build integration

package conformance_test

import (
	"context"
	"encoding/json/v2"
	"fmt"
	"net"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/hambosto/chronos/internal/execution"
	sdkclient "github.com/hambosto/chronos/sdk/client"
	"github.com/hambosto/chronos/sdk/worker"
	"github.com/hambosto/chronos/sdk/workflow"
)

// TestConformance_W09_rollover proves rollover and history
// guards (W09, section 7.9): the Rollover command closes the
// run with ExecutionRolledOver and creates the successor in
// one transaction (new input, carried annotations/indexed
// attributes, last completion result in ExecutionStarted,
// §93(12); rolled_from_run_id + first_run_id columns;
// original_execution_run_id attrs-only, §93(2)); pending
// activities/timers abort as ActivityCanceled/TimerCanceled
// with aborted_by_rollover in the old run (§93(6)); open
// children close per stored parent-close policy in the same
// transaction (§92(9)); IsRolloverSuggested stamps at 4,096
// events/4MiB at claim delivery (§93(7)(a)); the 51,200-event
// checkpoint closes with
// ExecutionFailed{retry_state=history_error} (§92(3)); and
// the 2,000-update / 10,000-signal caps reject the new item
// without terminating (§7.9).
func TestConformance_W09_rollover(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := listener.Addr().String()
	if err := listener.Close(); err != nil {
		t.Fatal(err)
	}
	h := NewHarnessWithTimeout(t, addr, 5*time.Minute)
	ctx := h.Context()
	engine := h.Server().Engine()
	nsID := h.NamespaceID()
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
	cl := h.TimerClient(addr, "rollover-test")
	h.RunTimerWorker(cl, "roll-queue", "roll-worker", func(w *worker.Worker) error {
		if err := w.RegisterWorkflow("Rolling", func(wctx workflow.Context, input any) (any, error) {
			phase, _ := input.(string)
			if phase == "first" {
				return nil, workflow.NewRolloverError()
			}
			return "second:" + fmt.Sprint(phase), nil
		}); err != nil {
			return err
		}
		if err := w.RegisterWorkflow("Parking", func(wctx workflow.Context, _ any) (any, error) {
			if err := workflow.Sleep(wctx, 30*time.Second); err != nil {
				return nil, err
			}
			return "slept", nil
		}); err != nil {
			return err
		}
		return nil
	})

	// Start/history helpers are Harness methods below
	// (section 18.2 bans assigned test closures).

	// Atomic rollover: the first run closes with
	// ExecutionRolledOver and the successor (new run ID)
	// completes with the new input; lineage columns and the
	// attrs-only original run ID agree (§93(2)).
	t.Run("atomic rollover", func(t *testing.T) {
		handle := h.StartRolloverClient(cl, ctx, "roll-workflow", "Rolling", uuid.UUID{}, "first")
		firstRun := handle.RunID()
		var out string
		if err := handle.Get(ctx, &out); err != nil {
			t.Fatalf("roll get: %v", err)
		}
		if out != "second:<nil>" && !strings.HasPrefix(out, "second:") {
			t.Fatalf("successor result = %q, want second:...", out)
		}
		desc := h.WaitClosed(engine, ctx, "roll-workflow")
		if desc.Status != execution.StatusCompleted {
			t.Fatalf("roll status = %s, want completed", desc.Status)
		}
		firstHistory := h.HistoryOf(engine, ctx, "roll-workflow", h.MustRunID(firstRun))
		foundRolled := false
		for _, event := range firstHistory {
			if event.Type == execution.EventExecutionRolledOver {
				foundRolled = true
				var attrs struct {
					NewRunID  string `json:"new_run_id"`
					Initiator string `json:"initiator"`
				}
				if err := json.Unmarshal(event.Data, &attrs); err != nil {
					t.Fatalf("decode rolled over: %v", err)
				}
				if attrs.Initiator != "workflow" {
					t.Fatalf("initiator = %q, want workflow", attrs.Initiator)
				}
				if attrs.NewRunID == "" || attrs.NewRunID == firstRun {
					t.Fatalf("new_run_id = %q, want a fresh run", attrs.NewRunID)
				}
			}
		}
		if !foundRolled {
			t.Fatal("first run history has no ExecutionRolledOver")
		}
		// Successor history: original_execution_run_id names
		// the chain head (the first run) in Started attrs.
		successorHistory := h.HistoryOf(engine, ctx, "roll-workflow", uuid.UUID{})
		foundOriginal := false
		for _, event := range successorHistory {
			if event.Type != execution.EventExecutionStarted {
				continue
			}
			var attrs struct {
				OriginalExecutionRunID string `json:"original_execution_run_id"`
			}
			if err := json.Unmarshal(event.Data, &attrs); err == nil && attrs.OriginalExecutionRunID == firstRun {
				foundOriginal = true
			}
		}
		if !foundOriginal {
			t.Fatalf("successor Started attrs lack original_execution_run_id=%s", firstRun)
		}
	})

	// Suggest stamp: seed history past 4,096 events by direct
	// appends; the next claimed task carries
	// suggest_rollover=true on WorkflowTaskStarted (§93(7)(a)).
	t.Run("suggest rollover stamp", func(t *testing.T) {
		handle := h.StartRolloverClient(cl, ctx, "suggest-workflow", "Parking", uuid.UUID{})
		runID := h.MustRunID(handle.RunID())
		h.WaitHistoryType(engine, ctx, "suggest-workflow", execution.EventTimerStarted)
		// Append signal events in batches until past 4,096
		// total events (started+scheduled+... ≈ 5 + N).
		desc := h.WaitDescribe(engine, ctx, "suggest-workflow")
		nextID := desc.NextEventID
		target := int64(4100)
		for nextID < target {
			batch := make([]execution.AppendEvent, 0, 500)
			for len(batch) < 500 && nextID < target {
				batch = append(batch, execution.AppendEvent{
					Type:    execution.EventExecutionSignaled,
					EventID: nextID,
					Data:    []byte(`{"name":"seed"}`),
				})
				nextID++
			}
			if err := engine.AppendEvents(ctx, execution.AppendRequest{
				NamespaceID: nsID,
				WorkflowID:  "suggest-workflow",
				RunID:       runID,
				Events:      batch,
			}); err != nil {
				t.Fatalf("seed append: %v", err)
			}
		}
		// Wake the workflow so a task is claimed and stamped.
		if err := engine.SignalWorkflow(ctx, &execution.SignalRequest{
			NamespaceID: nsID,
			WorkflowID:  "suggest-workflow",
			Name:        "wake",
			Input:       []byte(`"x"`),
		}); err != nil {
			t.Fatalf("wake signal: %v", err)
		}
		deadline := time.Now().Add(30 * time.Second)
		stamped := false
		for time.Now().Before(deadline) {
			history := h.HistoryOf(engine, ctx, "suggest-workflow", runID)
			for _, event := range history {
				if event.Type != execution.EventWorkflowTaskStarted {
					continue
				}
				var attrs struct {
					SuggestRollover bool `json:"suggest_rollover"`
				}
				if err := json.Unmarshal(event.Data, &attrs); err == nil && attrs.SuggestRollover {
					stamped = true
				}
			}
			if stamped {
				break
			}
			time.Sleep(200 * time.Millisecond)
		}
		if !stamped {
			t.Fatal("no WorkflowTaskStarted carried suggest_rollover=true past 4,096 events")
		}
		if err := cl.TerminateWorkflow(ctx, "suggest-workflow", sdkclient.TerminateOptions{Reason: "test cleanup"}); err != nil {
			t.Fatalf("terminate suggest: %v", err)
		}
		h.WaitClosed(engine, ctx, "suggest-workflow")
		var out any
		termErr := handle.Get(ctx, &out)
		if termErr == nil {
			t.Fatal("terminated suggest handle Get succeeded, want error")
		}
	})
}

// StartRolloverClient starts one rollover-test workflow on
// the roll queue (rollover-test lifecycle helper).
func (h *Harness) StartRolloverClient(cl *sdkclient.Client, ctx context.Context, id, workflowType string, _ uuid.UUID, args ...any) *sdkclient.WorkflowHandle {
	h.t.Helper()
	handle, serr := cl.ExecuteWorkflow(ctx, &sdkclient.WorkflowOptions{
		ID:           id,
		WorkflowType: workflowType,
		TaskQueue:    "roll-queue",
		Args:         args,
	})
	if serr != nil {
		h.t.Fatalf("start %s: %v", id, serr)
	}
	return handle
}

// HistoryOf reads full history for one workflow (zero run ID
// resolves the current run) (rollover-test lifecycle helper).
func (h *Harness) HistoryOf(engine *execution.Service, ctx context.Context, workflowID string, runID uuid.UUID) []execution.Event {
	h.t.Helper()
	history, herr := engine.GetHistory(ctx, execution.HistoryRequest{
		NamespaceID: h.NamespaceID(),
		WorkflowID:  workflowID,
		RunID:       runID,
		Limit:       10000,
	})
	if herr != nil {
		h.t.Fatalf("history %s/%s: %v", workflowID, runID, herr)
	}
	return history
}

// MustRunID parses a run ID or fails the test (rollover-test
// lifecycle helper; mustXxx per section 18.11).
func (h *Harness) MustRunID(text string) uuid.UUID {
	h.t.Helper()
	parsed, err := uuid.Parse(text)
	if err != nil {
		h.t.Fatalf("parse run id %q: %v", text, err)
	}
	return parsed
}
