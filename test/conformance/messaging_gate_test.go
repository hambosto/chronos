//go:build integration

package conformance_test

import (
	"context"
	"fmt"
	"path/filepath"
	"testing"

	"github.com/hambosto/chronos/sdk/worker"
	"github.com/hambosto/chronos/sdk/workflow"
)

// SignalEffectWF is the M5 corpus workflow for the signal +
// recorded-effect replay (M5.7 gate): the effect feeds
// from its marker and the finish signal decodes.
func SignalEffectWF(wctx workflow.Context, _ any) (any, error) {
	value, err := workflow.Recorded(wctx, "greeting", func() (string, error) {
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
}

// ChangedEffectWF is the changed-code variant: a different
// effect name must fail replay as non-determinism.
func ChangedEffectWF(wctx workflow.Context, _ any) (any, error) {
	value, err := workflow.Recorded(wctx, "other-name", func() (string, error) {
		return "fresh", nil
	})
	if err != nil {
		return nil, err
	}
	var finish string
	if err := workflow.NewSignalChannel(wctx, "finish").Decode(wctx, &finish); err != nil {
		return nil, err
	}
	return value + ":" + finish, nil
}

// GateReplayWF is the version-gate corpus workflow: the
// recorded version feeds back (M5.7 gate).
func GateReplayWF(wctx workflow.Context, _ any) (any, error) {
	version, err := workflow.VersionGate(wctx, "new-checkout", 1, 3)
	if err != nil {
		return nil, err
	}
	var finish string
	if err := workflow.NewSignalChannel(wctx, "finish").Decode(wctx, &finish); err != nil {
		return nil, err
	}
	return fmt.Sprintf("v%d:%s", version, finish), nil
}

// TestConformance_M5_gate replays the M5 corpus additions
// (signal + recorded effect, version gate) through the
// workflow replayer (M5.7 gate, section 7.3): recorded
// markers and signals feed back positionally, and changed
// code (different effect name) is detected.
func TestConformance_M5_gate(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join("testdata", "replay", "signal_effect.json")
	replayer := worker.NewWorkflowReplayer()
	if err := replayer.RegisterWorkflow("SignalEffect", SignalEffectWF); err != nil {
		t.Fatalf("register SignalEffect: %v", err)
	}
	if err := replayer.ReplayWorkflowHistoryFromJSONFile(ctx, path); err != nil {
		t.Fatalf("replay signal_effect corpus: %v", err)
	}
	changedReplayer := worker.NewWorkflowReplayer()
	if err := changedReplayer.RegisterWorkflow("SignalEffect", ChangedEffectWF); err != nil {
		t.Fatalf("register changed SignalEffect: %v", err)
	}
	if err := changedReplayer.ReplayWorkflowHistoryFromJSONFile(ctx, path); err == nil {
		t.Error("replay with changed effect name succeeded, want non-determinism detection")
	}
	gatePath := filepath.Join("testdata", "replay", "version_gate.json")
	gateReplayer := worker.NewWorkflowReplayer()
	if err := gateReplayer.RegisterWorkflow("GateWF", GateReplayWF); err != nil {
		t.Fatalf("register GateWF: %v", err)
	}
	if err := gateReplayer.ReplayWorkflowHistoryFromJSONFile(ctx, gatePath); err != nil {
		t.Fatalf("replay version_gate corpus: %v", err)
	}
}
