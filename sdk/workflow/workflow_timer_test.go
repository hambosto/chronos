package workflow_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/hambosto/chronos/sdk/workflow"
)

// TestTimerRecordedFeeding pins recorded-timer replay
// (section 7.3): fired resolves, canceled resolves
// ErrCanceled, zero-crossing duration change is
// non-determinism, and a fresh timer emits StartTimer.
func TestTimerRecordedFeeding(t *testing.T) {
	t.Parallel()
	run := func(recorded []workflow.RecordedTimer, d time.Duration) (cmds []workflow.Command, left int, getErr error) {
		sched := workflow.NewScheduler(workflow.ExecutionInfo{WorkflowID: "w"}, time.Unix(0, 0))
		sched.SetRecordedTimers(recorded)
		sched.Spawn(func(ctx workflow.Context) {
			getErr = workflow.NewTimer(ctx, d).Get(ctx)
		})
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := sched.RunToBoundary(ctx); err != nil {
			t.Fatalf("run: %v", err)
		}
		if sched.BoundaryReached() {
			getErr = nil // teardown artifact, not a Get outcome
		}
		return sched.Commands(), sched.UnconsumedTimers(), getErr
	}

	cmds, _, getErr := run(nil, time.Second)
	if len(cmds) != 1 || cmds[0].Kind != "StartTimer" {
		t.Fatalf("fresh timer commands = %+v, want one StartTimer", cmds)
	}
	var attrs map[string]any
	if err := json.Unmarshal(cmds[0].Attrs, &attrs); err != nil || attrs["timer_id"] != "1" {
		t.Fatalf("StartTimer attrs = %v (%v), want timer_id 1", attrs, err)
	}
	if getErr != nil {
		t.Fatalf("fresh timer Get err = %v, want nil (boundary)", getErr)
	}

	var left int
	_, left, getErr = run([]workflow.RecordedTimer{{StartedEventID: 5, TimerID: "1", StartToFireNs: int64(2 * time.Second), Fired: true}}, time.Second)
	if getErr != nil || left != 0 {
		t.Errorf("recorded fired: err=%v left=%d, want nil/0", getErr, left)
	}

	_, _, getErr = run([]workflow.RecordedTimer{{StartedEventID: 5, TimerID: "1", StartToFireNs: int64(time.Second), Canceled: true}}, time.Second)
	if !errors.Is(getErr, workflow.ErrCanceled) {
		t.Errorf("recorded canceled err = %v, want ErrCanceled", getErr)
	}

	_, _, getErr = run([]workflow.RecordedTimer{{StartedEventID: 5, TimerID: "1", StartToFireNs: int64(time.Second), Fired: true}}, 0)
	if !errors.Is(getErr, workflow.ErrNonDeterminism) {
		t.Errorf("zero-crossing err = %v, want ErrNonDeterminism", getErr)
	}
}
