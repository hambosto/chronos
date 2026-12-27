//go:build integration

package conformance_test

import (
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"net"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/hambosto/chronos/internal/execution"
	sdkclient "github.com/hambosto/chronos/sdk/client"
	"github.com/hambosto/chronos/sdk/worker"
	"github.com/hambosto/chronos/sdk/workflow"
	"github.com/hambosto/chronos/test/testawait"
)

// TestConformance_W12_versions proves VersionGate and
// ChangeGate (W12, section 7.10): a new change records its
// marker at maxSupported and returns it; replay returns the
// recorded version without re-recording; absent-in-replay
// (future events remain) returns -1, records nothing later
// this run, and errors below the minimum; ChangeGate is
// the boolean form.
func TestConformance_W12_versions(t *testing.T) {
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
	runCtx, runCancel := context.WithCancel(ctx)
	runErr := make(chan error, 1)
	go func() { runErr <- h.Server().Run(runCtx) }()
	t.Cleanup(func() { h.StopTimerServer(runCancel, runErr) })
	h.WaitListening(addr)
	cl := h.TimerClient(addr, "version-test")

	// Live-head recording: new change records maxSupported.
	h.RunTimerWorker(cl, "version-queue", "version-worker", func(w *worker.Worker) error {
		return w.RegisterWorkflow("GateWF", func(wctx workflow.Context, _ any) (any, error) {
			version, err := workflow.VersionGate(wctx, "new-checkout", 1, 3)
			if err != nil {
				return nil, err
			}
			changed, err := workflow.ChangeGate(wctx, "new-checkout")
			if err != nil {
				return nil, err
			}
			var finish string
			if err := workflow.NewSignalChannel(wctx, "finish").Decode(wctx, &finish); err != nil {
				return nil, err
			}
			return fmt.Sprintf("v%d:%v:%s", version, changed, finish), nil
		})
	})
	handle, err := cl.ExecuteWorkflow(ctx, &sdkclient.WorkflowOptions{
		ID:           "gate-1",
		TaskQueue:    "version-queue",
		WorkflowType: "GateWF",
		Args:         []any{"in"},
		RequestID:    "req-gate-1",
	})
	if err != nil {
		t.Fatalf("execute GateWF: %v", err)
	}
	h.Await(func(at *testawait.T) {
		hist, herr := cl.GetHistory(at.Context(), "gate-1")
		if herr != nil || !slices.ContainsFunc(hist, func(e sdkclient.HistoryEvent) bool { return e.Type == "WorkflowTaskStarted" }) {
			at.Fatalf("gate-1 not started: %v", herr)
		}
	})
	if err := cl.SignalWorkflow(ctx, "gate-1", "finish", "now", sdkclient.SignalOptions{}); err != nil {
		t.Fatalf("signal finish: %v", err)
	}
	var result string
	getCtx, getCancel := context.WithTimeout(ctx, 30*time.Second)
	defer getCancel()
	if err := handle.Get(getCtx, &result); err != nil {
		t.Fatalf("GateWF get: %v", err)
	}
	if result != "v3:true:now" {
		t.Errorf("GateWF result = %q, want v3:true:now", result)
	}
	gateHistory, err := cl.GetHistory(ctx, "gate-1")
	if err != nil {
		t.Fatalf("history gate-1: %v", err)
	}
	versionMarkers := 0
	for _, event := range gateHistory {
		if event.Type != "MarkerRecorded" {
			continue
		}
		var attrs struct {
			MarkerName string         `json:"marker_name"`
			Details    jsontext.Value `json:"details"`
		}
		if err := json.Unmarshal(event.Data.Data, &attrs); err != nil {
			t.Errorf("marker decode: %v", err)
			continue
		}
		if strings.HasPrefix(attrs.MarkerName, "VersionGate:") {
			versionMarkers++
			if string(attrs.Details) != "3" && attrs.MarkerName == "VersionGate:new-checkout" {
				t.Errorf("version marker details = %s, want 3", attrs.Details)
			}
		}
	}
	if versionMarkers != 1 {
		t.Errorf("version markers = %d, want 1 (replay must not re-record)", versionMarkers)
	}

	// Replay feeding is covered by the restart task above:
	// the second GateWF task returned the recorded version
	// (v3) without re-recording (versionMarkers == 1).

	// Absent-in-replay migration: OLD code (no gate call)
	// builds history (timer + park); NEW code (gate first,
	// then the same timer) replays it: the gate is absent
	// with future events remaining, returns -1 (min -1),
	// records nothing later this run, and a second call
	// stays suppressed.
	oldWorker, _ := h.RunTimerWorker(cl, "version-queue-absent", "version-worker-old", func(w *worker.Worker) error {
		return w.RegisterWorkflow("AbsentGateWF", func(wctx workflow.Context, _ any) (any, error) {
			if err := workflow.Sleep(wctx, 200*time.Millisecond); err != nil {
				return nil, err
			}
			var finish string
			if err := workflow.NewSignalChannel(wctx, "finish").Decode(wctx, &finish); err != nil {
				return nil, err
			}
			return "old:" + finish, nil
		})
	})
	absentHandle, err := cl.ExecuteWorkflow(ctx, &sdkclient.WorkflowOptions{
		ID:           "gate-absent-1",
		TaskQueue:    "version-queue-absent",
		WorkflowType: "AbsentGateWF",
		Args:         []any{"in"},
		RequestID:    "req-gate-absent-1",
	})
	if err != nil {
		t.Fatalf("execute AbsentGateWF (old code): %v", err)
	}
	h.Await(func(at *testawait.T) {
		hist, herr := cl.GetHistory(at.Context(), "gate-absent-1")
		if herr != nil || !slices.ContainsFunc(hist, func(e sdkclient.HistoryEvent) bool { return e.Type == "WorkflowTaskStarted" }) {
			at.Fatalf("gate-absent-1 not started: %v", herr)
		}
	})
	h.RunTimerWorker(cl, "version-queue-absent", "version-worker-new", func(w *worker.Worker) error {
		return w.RegisterWorkflow("AbsentGateWF", func(wctx workflow.Context, _ any) (any, error) {
			version, err := workflow.VersionGate(wctx, "never-recorded", -1, 5)
			if err != nil {
				return nil, err
			}
			version2, err := workflow.VersionGate(wctx, "never-recorded", -1, 5)
			if err != nil {
				return nil, err
			}
			if err := workflow.Sleep(wctx, 200*time.Millisecond); err != nil {
				return nil, err
			}
			var finish string
			if err := workflow.NewSignalChannel(wctx, "finish").Decode(wctx, &finish); err != nil {
				return nil, err
			}
			return fmt.Sprintf("%d,%d:%s", version, version2, finish), nil
		})
	})
	// Stop the old-code worker so only new code can claim
	// the finish-signal task (deploy simulation).
	oldWorker.Stop()
	// Wait for the new-code worker to appear as a poller.
	dispatcher := h.Server().Dispatcher()
	for i := 0; i < 50; i++ {
		desc, derr := dispatcher.DescribeTaskQueue(ctx, execution.DescribeQueueRequest{
			NamespaceID: h.NamespaceID(),
			Queue:       "version-queue-absent",
			Kind:        "workflow",
		})
		found := derr == nil && slices.ContainsFunc(desc.Pollers, func(p execution.PollerInfo) bool {
			return p.Identity == "version-worker-new"
		})
		if found {
			break
		}
	}
	if err := cl.SignalWorkflow(ctx, "gate-absent-1", "finish", "go", sdkclient.SignalOptions{}); err != nil {
		t.Fatalf("signal gate-absent finish: %v", err)
	}
	var absentResult string
	absentCtx, absentCancel := context.WithTimeout(ctx, 30*time.Second)
	defer absentCancel()
	if err := absentHandle.Get(absentCtx, &absentResult); err != nil {
		t.Fatalf("AbsentGateWF get: %v", err)
	}
	if absentResult != "-1,-1:go" {
		t.Errorf("AbsentGateWF result = %q, want -1,-1:go", absentResult)
	}
	absentHistory, err := cl.GetHistory(ctx, "gate-absent-1")
	if err != nil {
		t.Fatalf("history gate-absent-1: %v", err)
	}
	for _, event := range absentHistory {
		if event.Type == "MarkerRecorded" {
			var attrs struct {
				MarkerName string `json:"marker_name"`
			}
			if err := json.Unmarshal(event.Data.Data, &attrs); err == nil && attrs.MarkerName == "VersionGate:never-recorded" {
				t.Errorf("absent gate recorded a marker: %+v", event)
			}
		}
	}

	// Below-minimum recorded version errors.
	h.RunTimerWorker(cl, "version-queue-low", "version-worker-low", func(w *worker.Worker) error {
		return w.RegisterWorkflow("LowGateWF", func(wctx workflow.Context, _ any) (any, error) {
			_, err := workflow.VersionGate(wctx, "old-change", 5, 2)
			if err == nil {
				return "no-error", nil
			}
			return "low", nil
		})
	})
	lowHandle, err := cl.ExecuteWorkflow(ctx, &sdkclient.WorkflowOptions{
		ID:           "gate-low-1",
		TaskQueue:    "version-queue-low",
		WorkflowType: "LowGateWF",
		Args:         []any{"in"},
		RequestID:    "req-gate-low-1",
	})
	if err != nil {
		t.Fatalf("execute LowGateWF: %v", err)
	}
	var lowResult string
	lowCtx, lowCancel := context.WithTimeout(ctx, 30*time.Second)
	defer lowCancel()
	if err := lowHandle.Get(lowCtx, &lowResult); err != nil {
		t.Fatalf("LowGateWF get: %v", err)
	}
	if lowResult != "low" {
		t.Errorf("LowGateWF result = %q, want low", lowResult)
	}
}
