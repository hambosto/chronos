package activity_test

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"
	"time"

	"github.com/hambosto/chronos/sdk/activity"
)

// TestRecordHeartbeatThrottle proves the SDK-side 80%
// throttle, cancel-cause delivery, and resume-details
// accessors inside a synctest bubble (fake clock, no sleeps).
func TestRecordHeartbeatThrottle(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		calls := 0
		ctx := activity.NewContext(context.Background(), activity.AttemptInfo{
			ActivityID: "a1", HeartbeatTimeout: time.Second,
			HeartbeatDetails: []byte(`"progress-50"`),
		}, func(details []byte) (bool, bool, error) {
			calls++
			return false, false, nil
		}, nil)
		if !activity.HasHeartbeatDetails(ctx) {
			t.Error("HasHeartbeatDetails = false, want true for resume details")
		}
		if got := activity.GetHeartbeatDetails(ctx); got != "progress-50" {
			t.Errorf("GetHeartbeatDetails = %v, want progress-50", got)
		}
		if err := activity.RecordHeartbeat(ctx, "one"); err != nil {
			t.Fatalf("first heartbeat: %v", err)
		}
		if calls != 1 {
			t.Fatalf("calls after first = %d, want 1", calls)
		}
		// Inside the 80% window (800ms of a 1s timeout): local
		// no-op, no RPC.
		if err := activity.RecordHeartbeat(ctx, "two"); err != nil {
			t.Fatalf("throttled heartbeat: %v", err)
		}
		if calls != 1 {
			t.Fatalf("calls after throttled = %d, want 1", calls)
		}
		time.Sleep(900 * time.Millisecond) //nolint:forbidigo // synctest bubble: advances the fake clock (section 18.6)
		if err := activity.RecordHeartbeat(ctx, "three"); err != nil {
			t.Fatalf("post-window heartbeat: %v", err)
		}
		if calls != 2 {
			t.Fatalf("calls after window = %d, want 2", calls)
		}
	})

	// Cancel flag delivery: context cause is ErrCanceled.
	synctest.Test(t, func(t *testing.T) {
		ctx := activity.NewContext(context.Background(), activity.AttemptInfo{
			ActivityID: "a2",
		}, func(details []byte) (bool, bool, error) {
			return true, false, nil
		}, nil)
		if err := activity.RecordHeartbeat(ctx, "x"); err != nil {
			t.Fatalf("heartbeat: %v", err)
		}
		select {
		case <-ctx.Done():
		default:
			t.Fatal("context not canceled after cancel-requested heartbeat")
		}
		if cause := context.Cause(ctx); !errors.Is(cause, activity.ErrCanceled) {
			t.Errorf("cause = %v, want ErrCanceled", cause)
		}
	})

	// Outside an activity context, accessors degrade safely.
	if err := activity.RecordHeartbeat(context.Background(), "x"); !errors.Is(err, activity.ErrActivityNotRunning) {
		t.Errorf("bare RecordHeartbeat err = %v, want ErrActivityNotRunning", err)
	}
	if activity.HasHeartbeatDetails(context.Background()) {
		t.Error("HasHeartbeatDetails outside activity = true, want false")
	}
}
