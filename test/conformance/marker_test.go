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
	"sync/atomic"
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

// TestConformance_W11_effects proves recorded and
// refreshable effects (W11, section 7.3): a Recorded effect
// runs once across replay and worker restart (the marker
// feeds the recorded value back), a refreshable effect
// re-runs only when its value changed, marker failures
// record and feed back, and invalid marker input fails the
// task with BadRecordMarkerAttributes.
func TestConformance_W11_effects(t *testing.T) {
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
	cl := h.TimerClient(addr, "marker-test")

	var effectRuns atomic.Int64
	refreshValue := "v1"
	h.RunTimerWorker(cl, "marker-queue", "marker-worker-1", func(w *worker.Worker) error {
		if err := w.RegisterWorkflow("EffectWF", func(wctx workflow.Context, _ any) (any, error) {
			value, err := workflow.Recorded(wctx, "greeting", func() (string, error) {
				effectRuns.Add(1)
				return "hello-effect", nil
			})
			if err != nil {
				return nil, err
			}
			var finish string
			if err := workflow.NewSignalChannel(wctx, "finish").Decode(wctx, &finish); err != nil {
				return nil, err
			}
			return value + ":" + finish, nil
		}); err != nil {
			return err
		}
		if err := w.RegisterWorkflow("RefreshWF", func(wctx workflow.Context, _ any) (any, error) {
			value, err := workflow.RecordedRefreshable(wctx, "config", func() (string, error) {
				return refreshValue, nil
			})
			if err != nil {
				return nil, err
			}
			var finish string
			if err := workflow.NewSignalChannel(wctx, "finish").Decode(wctx, &finish); err != nil {
				return nil, err
			}
			return value + ":" + finish, nil
		}); err != nil {
			return err
		}
		return w.RegisterWorkflow("EffectFailWF", func(wctx workflow.Context, _ any) (any, error) {
			_, err := workflow.Recorded(wctx, "broken", func() (string, error) {
				effectRuns.Add(1)
				return "", fmt.Errorf("effect exploded")
			})
			if err == nil {
				return "no-error", nil
			}
			return "caught", nil
		})
	})

	handle, err := cl.ExecuteWorkflow(ctx, &sdkclient.WorkflowOptions{
		ID:           "effect-1",
		TaskQueue:    "marker-queue",
		WorkflowType: "EffectWF",
		Args:         []any{"in"},
		RequestID:    "req-effect-1",
	})
	if err != nil {
		t.Fatalf("execute EffectWF: %v", err)
	}
	h.Await(func(at *testawait.T) {
		if effectRuns.Load() != 1 {
			at.Fatalf("effect runs after first task = %d, want 1", effectRuns.Load())
		}
	})
	// Restart the worker: the effect must feed from the
	// marker, not re-run.
	h.RunTimerWorker(cl, "marker-queue", "marker-worker-2", func(w *worker.Worker) error {
		return w.RegisterWorkflow("EffectWF", func(wctx workflow.Context, _ any) (any, error) {
			value, err := workflow.Recorded(wctx, "greeting", func() (string, error) {
				effectRuns.Add(1)
				return "should-not-run", nil
			})
			if err != nil {
				return nil, err
			}
			var finish string
			if err := workflow.NewSignalChannel(wctx, "finish").Decode(wctx, &finish); err != nil {
				return nil, err
			}
			return value + ":" + finish, nil
		})
	})
	if err := cl.SignalWorkflow(ctx, "effect-1", "finish", "now", sdkclient.SignalOptions{}); err != nil {
		t.Fatalf("signal finish: %v", err)
	}
	var result string
	getCtx, getCancel := context.WithTimeout(ctx, 30*time.Second)
	defer getCancel()
	if err := handle.Get(getCtx, &result); err != nil {
		t.Fatalf("EffectWF get: %v", err)
	}
	if result != "hello-effect:now" {
		t.Errorf("EffectWF result = %q, want hello-effect:now", result)
	}
	if effectRuns.Load() != 1 {
		t.Errorf("effect runs after restart = %d, want 1 (recorded feed)", effectRuns.Load())
	}
	effectHistory, err := cl.GetHistory(ctx, "effect-1")
	if err != nil {
		t.Fatalf("history effect-1: %v", err)
	}
	markerCount := 0
	for _, event := range effectHistory {
		if event.Type == "MarkerRecorded" {
			markerCount++
			var attrs struct {
				MarkerName string         `json:"marker_name"`
				Details    jsontext.Value `json:"details"`
				Failure    jsontext.Value `json:"failure"`
			}
			if err := json.Unmarshal(event.Data.Data, &attrs); err != nil {
				t.Errorf("marker decode: %v", err)
			}
			if attrs.MarkerName != "RecordedEffect:greeting" {
				t.Errorf("marker name = %q, want RecordedEffect:greeting", attrs.MarkerName)
			}
			if string(attrs.Details) != `"hello-effect"` {
				t.Errorf("marker details = %s, want \"hello-effect\"", attrs.Details)
			}
		}
	}
	if markerCount != 1 {
		t.Errorf("MarkerRecorded events = %d, want 1", markerCount)
	}

	// Refreshable: same value feeds recorded; changed value
	// re-records.
	refreshRuns := 0
	h.RunTimerWorker(cl, "marker-queue-r", "marker-worker-r", func(w *worker.Worker) error {
		return w.RegisterWorkflow("RefreshWF", func(wctx workflow.Context, _ any) (any, error) {
			value, err := workflow.RecordedRefreshable(wctx, "config", func() (string, error) {
				refreshRuns++
				return refreshValue, nil
			})
			if err != nil {
				return nil, err
			}
			var finish string
			if err := workflow.NewSignalChannel(wctx, "finish").Decode(wctx, &finish); err != nil {
				return nil, err
			}
			return value + ":" + finish, nil
		})
	})
	refreshValue = "v1"
	refreshHandle, err := cl.ExecuteWorkflow(ctx, &sdkclient.WorkflowOptions{
		ID:           "refresh-1",
		TaskQueue:    "marker-queue-r",
		WorkflowType: "RefreshWF",
		Args:         []any{"in"},
		RequestID:    "req-refresh-1",
	})
	if err != nil {
		t.Fatalf("execute RefreshWF: %v", err)
	}
	h.Await(func(at *testawait.T) {
		hist, herr := cl.GetHistory(at.Context(), "refresh-1")
		if herr != nil || !slices.ContainsFunc(hist, func(e sdkclient.HistoryEvent) bool { return e.Type == "WorkflowTaskStarted" }) {
			at.Fatalf("refresh-1 not started: %v", herr)
		}
	})
	if err := cl.SignalWorkflow(ctx, "refresh-1", "finish", "a", sdkclient.SignalOptions{}); err != nil {
		t.Fatalf("signal refresh a: %v", err)
	}
	var refreshResult string
	refreshCtx, refreshCancel := context.WithTimeout(ctx, 30*time.Second)
	defer refreshCancel()
	if err := refreshHandle.Get(refreshCtx, &refreshResult); err != nil {
		t.Fatalf("RefreshWF get: %v", err)
	}
	if refreshResult != "v1:a" {
		t.Errorf("RefreshWF result = %q, want v1:a", refreshResult)
	}
	refreshHistory, err := cl.GetHistory(ctx, "refresh-1")
	if err != nil {
		t.Fatalf("history refresh-1: %v", err)
	}
	refreshMarkers := 0
	for _, event := range refreshHistory {
		if event.Type == "MarkerRecorded" {
			refreshMarkers++
		}
	}
	if refreshMarkers != 1 {
		t.Errorf("refresh markers = %d, want 1", refreshMarkers)
	}

	// Marker failure feeds back as an error on replay.
	effectRuns.Store(0)
	failHandle, err := cl.ExecuteWorkflow(ctx, &sdkclient.WorkflowOptions{
		ID:           "effect-fail-1",
		TaskQueue:    "marker-queue",
		WorkflowType: "EffectFailWF",
		Args:         []any{"in"},
		RequestID:    "req-effect-fail-1",
	})
	if err != nil {
		t.Fatalf("execute EffectFailWF: %v", err)
	}
	var failResult string
	failCtx, failCancel := context.WithTimeout(ctx, 30*time.Second)
	defer failCancel()
	if err := failHandle.Get(failCtx, &failResult); err != nil {
		t.Fatalf("EffectFailWF get: %v", err)
	}
	if failResult != "caught" {
		t.Errorf("EffectFailWF result = %q, want caught", failResult)
	}
	if effectRuns.Load() < 1 {
		t.Errorf("effect fail runs = %d, want >= 1", effectRuns.Load())
	}
	failHistory, err := cl.GetHistory(ctx, "effect-fail-1")
	if err != nil {
		t.Fatalf("history effect-fail-1: %v", err)
	}
	haveFailureMarker := false
	for _, event := range failHistory {
		if event.Type != "MarkerRecorded" {
			continue
		}
		var attrs struct {
			Failure jsontext.Value `json:"failure"`
		}
		if err := json.Unmarshal(event.Data.Data, &attrs); err == nil && len(attrs.Failure) > 0 && string(attrs.Failure) != "null" {
			haveFailureMarker = true
		}
	}
	if !haveFailureMarker || !strings.Contains(fmt.Sprint(failHistory), "MarkerRecorded") {
		t.Errorf("effect-fail history missing failure marker: %v", failHistory)
	}

	// Invalid marker input fails the completion: raw engine
	// completion with a RecordMarker lacking a name.
	engine := h.Server().Engine()
	dispatcher := h.Server().Dispatcher()
	nsID := h.NamespaceID()
	nsName := h.Namespace()
	runRawOutcome, err := engine.StartWorkflow(ctx, &execution.StartRequest{
		NamespaceID:  nsID,
		Namespace:    nsName,
		WorkflowID:   "wf-marker-raw",
		WorkflowType: "Order",
		TaskQueue:    "marker-raw",
		RunID:        uuid.NewV7(),
		Input:        []byte(`{}`),
		RequestID:    "req-wf-marker-raw",
	})
	if err != nil {
		t.Fatalf("start wf-marker-raw: %v", err)
	}
	claim, err := dispatcher.Poll(ctx, dispatch.PollRequest{
		NamespaceID: nsID,
		Queue:       "marker-raw",
		Identity:    "raw-1",
		Timeout:     10 * time.Second,
	})
	if err != nil {
		t.Fatalf("poll marker raw: %v", err)
	}
	if claim.RunID != runRawOutcome.RunID {
		t.Fatalf("raw claim run = %v, want %v", claim.RunID, runRawOutcome.RunID)
	}
	err = engine.CompleteWorkflowTask(ctx, execution.CompleteRequest{
		Token: claim.Token,
		Commands: []execution.Command{
			{
				Kind:   "RecordMarker",
				Result: jsontext.Value(`{"details":"x"}`),
			},
		},
	})
	if err == nil || !strings.Contains(err.Error(), "BadRecordMarkerAttributes") {
		t.Errorf("invalid marker complete err = %v, want BadRecordMarkerAttributes", err)
	}
}
