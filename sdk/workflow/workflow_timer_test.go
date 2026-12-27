package workflow_test

import (
	"encoding/json/v2"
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
	cmds, _, getErr := RunTimerCase(t, nil, time.Second)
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
	_, left, getErr = RunTimerCase(t, []workflow.RecordedTimer{{
		StartedEventID: 5,
		TimerID:        "1",
		StartToFireNs:  int64(2 * time.Second),
		Fired:          true,
	}}, time.Second)
	if getErr != nil || left != 0 {
		t.Errorf("recorded fired: err=%v left=%d, want nil/0", getErr, left)
	}

	_, _, getErr = RunTimerCase(t, []workflow.RecordedTimer{{
		StartedEventID: 5,
		TimerID:        "1",
		StartToFireNs:  int64(time.Second),
		Canceled:       true,
	}}, time.Second)
	if !errors.Is(getErr, workflow.ErrCanceled) {
		t.Errorf("recorded canceled err = %v, want ErrCanceled", getErr)
	}

	// Zero duration resolves immediately without consuming the
	// recorded start (upstream NewTimer d==0 callback path,
	// internal_event_handlers.go:931-934): no error, no
	// non-determinism — the recorded timer is simply untouched
	// by this call in that task.
	_, _, getErr = RunTimerCase(t, []workflow.RecordedTimer{{
		StartedEventID: 5,
		TimerID:        "1",
		StartToFireNs:  int64(time.Second),
		Fired:          true,
	}}, 0)
	if getErr != nil {
		t.Errorf("zero-duration err = %v, want nil (immediate resolve)", getErr)
	}
}
