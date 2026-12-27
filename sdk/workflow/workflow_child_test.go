package workflow_test

import (
	"context"
	"testing"
	"time"

	"github.com/hambosto/chronos/sdk/workflow"
)

// TestChildFutureResolvesFromRecorded pins the replay-feeding
// contract (section 7.3): a recorded completed child resolves
// the future without emitting a command, so Get returns the
// recorded result instead of parking (the M6.1 stall shape).
func TestChildFutureResolvesFromRecorded(t *testing.T) {
	t.Parallel()
	sched := workflow.NewScheduler(workflow.ExecutionInfo{
		WorkflowID:   "parent",
		WorkflowType: "Parent",
		TaskQueue:    "q",
	}, time.Unix(0, 0).UTC())
	sched.SetRecordedChildren([]workflow.RecordedChild{{
		WorkflowID:       "child-1",
		WorkflowType:     "Echo",
		RunID:            "run-1",
		InitiatedEventID: 5,
		StartedEventID:   6,
		Started:          true,
		Completed:        true,
		HasResult:        true,
		Result:           []byte(`"echo-ok"`),
	}})
	var got any
	var gotErr error
	sched.Spawn(func(wctx workflow.Context) {
		future := workflow.ExecuteChildWorkflow(wctx, "Echo")
		got, gotErr = future.Get(wctx)
	})
	if err := sched.RunToBoundary(context.Background()); err != nil {
		t.Fatalf("run: %v", err)
	}
	if gotErr != nil {
		t.Fatalf("child get: %v (commands=%v)", gotErr, sched.Commands())
	}
	if got != "echo-ok" {
		t.Fatalf("child result = %v, want echo-ok (commands=%v)", got, sched.Commands())
	}
	if len(sched.Commands()) != 0 {
		t.Fatalf("recorded child emitted commands: %v", sched.Commands())
	}
	if sched.UnconsumedChildren() != 0 {
		t.Fatalf("unconsumed children = %d, want 0", sched.UnconsumedChildren())
	}
}
