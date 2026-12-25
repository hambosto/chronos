package execution_test

import (
	"testing"
	"time"

	"github.com/hambosto/chronos/internal/execution"
)

// TestRetryPolicyNextInterval pins the exact section 7.4
// backoff: min(maximum, initial · coeff^(attempt-1)), first
// retry after attempt 1 at the initial interval, capped after.
func TestRetryPolicyNextInterval(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name     string
		policy   execution.RetryPolicyState
		attempt  int32
		expected time.Duration
	}{
		{
			name: "first retry at initial interval",
			policy: execution.RetryPolicyState{
				InitialIntervalNs:  int64(time.Second),
				BackoffCoefficient: 2,
				MaximumIntervalNs:  int64(100 * time.Second),
			},
			attempt:  1,
			expected: time.Second,
		},
		{
			name: "second retry doubles",
			policy: execution.RetryPolicyState{
				InitialIntervalNs:  int64(time.Second),
				BackoffCoefficient: 2,
				MaximumIntervalNs:  int64(100 * time.Second),
			},
			attempt:  2,
			expected: 2 * time.Second,
		},
		{
			name: "third retry doubles again",
			policy: execution.RetryPolicyState{
				InitialIntervalNs:  int64(time.Second),
				BackoffCoefficient: 2,
				MaximumIntervalNs:  int64(100 * time.Second),
			},
			attempt:  5,
			expected: 16 * time.Second,
		},
		{
			name: "capped at maximum interval",
			policy: execution.RetryPolicyState{
				InitialIntervalNs:  int64(100 * time.Millisecond),
				BackoffCoefficient: 2,
				MaximumIntervalNs:  int64(250 * time.Millisecond),
			},
			attempt:  3,
			expected: 250 * time.Millisecond,
		},
		{
			name: "fractional coefficient truncates to duration",
			policy: execution.RetryPolicyState{
				InitialIntervalNs:  int64(time.Second),
				BackoffCoefficient: 1.5,
				MaximumIntervalNs:  int64(time.Hour),
			},
			attempt:  3,
			expected: 2250 * time.Millisecond,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := tc.policy.NextInterval(tc.attempt); got != tc.expected {
				t.Errorf("NextInterval(%d) = %v, want %v", tc.attempt, got, tc.expected)
			}
		})
	}
	// Saturation property: huge attempt counts saturate at the
	// maximum (float compare before conversion, no overflow).
	policy := execution.RetryPolicyState{
		InitialIntervalNs:  int64(time.Second),
		BackoffCoefficient: 2,
		MaximumIntervalNs:  int64(100 * time.Second),
	}
	previous := time.Duration(0)
	for attempt := int32(1); attempt <= 1000; attempt++ {
		got := policy.NextInterval(attempt)
		if got < previous {
			t.Fatalf("attempt %d: interval %v decreased from %v", attempt, got, previous)
		}
		if got > 100*time.Second {
			t.Fatalf("attempt %d: interval %v exceeds maximum", attempt, got)
		}
		previous = got
	}
	if previous != 100*time.Second {
		t.Errorf("saturated interval = %v, want 100s maximum", previous)
	}
}

// TestActivityAttributesNormalizeDefaults pins Appendix B
// default materialization for a present-but-zero retry policy.
func TestActivityAttributesNormalizeDefaults(t *testing.T) {
	t.Parallel()
	attrs := execution.ActivityAttributes{
		ActivityID:   "a",
		ActivityType: "T",
		TaskQueue:    "q",
		RetryPolicy:  &execution.RetryPolicyState{},
	}
	attrs.Normalize()
	if attrs.RetryPolicy.InitialIntervalNs != int64(time.Second) {
		t.Errorf("initial = %v, want 1s", attrs.RetryPolicy.InitialIntervalNs)
	}
	if attrs.RetryPolicy.BackoffCoefficient != 2.0 {
		t.Errorf("coefficient = %v, want 2.0", attrs.RetryPolicy.BackoffCoefficient)
	}
	if attrs.RetryPolicy.MaximumIntervalNs != int64(100*time.Second) {
		t.Errorf("maximum = %v, want 100s (100x initial)", attrs.RetryPolicy.MaximumIntervalNs)
	}
	if attrs.StartToCloseNs != 0 {
		t.Errorf("start-to-close = %v, want 0 (no timeouts set)", attrs.StartToCloseNs)
	}
	// schedule-to-close defaults start-to-close from it.
	attrs.ScheduleToCloseNs = int64(5 * time.Second)
	attrs.Normalize()
	if attrs.StartToCloseNs != int64(5*time.Second) {
		t.Errorf("start-to-close = %v, want 5s from schedule-to-close", attrs.StartToCloseNs)
	}
}
