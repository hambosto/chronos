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

// TestStartedTimeoutExtension pins the upstream post-attempt-3
// formula (temporal@v1.33.0 service/history/workflow/
// workflow_task_state_machine.go:1467-1491): attempt<=3 returns
// the base; attempt>3 adds ONE exponential term
// 5s*2^(attempt-4) capped at 10m (upstream ComputeNextDelay
// jitters to [80%,100%); Chronos records the exact value, see
// DECISIONS audit entry). Attempt 4=+5s, 5=+10s, 6=+20s.
func TestStartedTimeoutExtension(t *testing.T) {
	t.Parallel()
	cases := []struct {
		attempt  int32
		expected time.Duration
	}{
		{attempt: 1, expected: 10 * time.Second},
		{attempt: 3, expected: 10 * time.Second},
		{attempt: 4, expected: 15 * time.Second},
		{attempt: 5, expected: 20 * time.Second},
		{attempt: 6, expected: 30 * time.Second},
		{attempt: 7, expected: 50 * time.Second},
		{attempt: 12, expected: 10*time.Second + 10*time.Minute},
		{attempt: 100, expected: 10*time.Second + 10*time.Minute},
	}
	for _, tc := range cases {
		claimed := execution.ClaimedTask{Attempt: tc.attempt, TaskTimeoutSeconds: 10}
		if got := execution.StartedTimeout(&claimed); got != tc.expected {
			t.Errorf("attempt %d: StartedTimeout = %v, want %v", tc.attempt, got, tc.expected)
		}
	}
	// Unset base defaults to 10s.
	claimed := execution.ClaimedTask{Attempt: 1}
	if got := execution.StartedTimeout(&claimed); got != 10*time.Second {
		t.Errorf("unset base: StartedTimeout = %v, want 10s", got)
	}
}

// TestValidateRetryPolicyState pins the upstream Validate rules
// (common/retrypolicy/retry_policy.go:103-141): coefficient < 1
// rejected after defaulting, 100-year duration cap, maximum <
// initial rejected only when maximum > 0, TemporalTimeout:
// prefix entries validated.
func TestValidateRetryPolicyState(t *testing.T) {
	t.Parallel()
	if err := execution.ValidateRetryPolicyState(&execution.RetryPolicyState{
		InitialIntervalNs: int64(time.Second), BackoffCoefficient: 0.5,
		MaximumIntervalNs: int64(100 * time.Second),
	}); err == nil {
		t.Error("coefficient 0.5 accepted, want rejection")
	}
	capped := &execution.RetryPolicyState{
		InitialIntervalNs: execution.MaxProtoDurationNs + int64(time.Hour), BackoffCoefficient: 2,
		MaximumIntervalNs: execution.MaxProtoDurationNs + 2*int64(time.Hour),
	}
	if err := execution.ValidateRetryPolicyState(capped); err != nil {
		t.Fatalf("over-cap policy rejected: %v", err)
	}
	if capped.InitialIntervalNs != execution.MaxProtoDurationNs || capped.MaximumIntervalNs != execution.MaxProtoDurationNs {
		t.Errorf("durations not capped: initial=%d max=%d", capped.InitialIntervalNs, capped.MaximumIntervalNs)
	}
	if err := execution.ValidateRetryPolicyState(&execution.RetryPolicyState{
		InitialIntervalNs: int64(time.Second), BackoffCoefficient: 2,
		MaximumIntervalNs: int64(time.Millisecond),
	}); err == nil {
		t.Error("maximum < initial accepted, want rejection")
	}
	if err := execution.ValidateRetryPolicyState(&execution.RetryPolicyState{
		InitialIntervalNs: int64(time.Second), BackoffCoefficient: 2,
		NonRetryableErrorTypes: []string{"TemporalTimeout:BOGUS"},
	}); err == nil {
		t.Error("TemporalTimeout:BOGUS accepted, want rejection")
	}
	if err := execution.ValidateRetryPolicyState(&execution.RetryPolicyState{
		InitialIntervalNs:      int64(time.Second), BackoffCoefficient: 2,
		NonRetryableErrorTypes: []string{"TemporalTimeout:HEARTBEAT"},
	}); err != nil {
		t.Errorf("TemporalTimeout:HEARTBEAT rejected: %v", err)
	}
	// MaximumAttempts==1 short-circuits upstream validation.
	if err := execution.ValidateRetryPolicyState(&execution.RetryPolicyState{
		BackoffCoefficient: 0.5, MaximumAttempts: 1,
	}); err != nil {
		t.Errorf("attempts==1 policy rejected: %v", err)
	}
}

// TestActivityTimeoutFailureHeartbeat pins the heartbeat-details
// carriage in the recorded TimeoutError payload (upstream
// TimeoutFailureInfo.LastHeartbeatDetails).
func TestActivityTimeoutFailureHeartbeat(t *testing.T) {
	t.Parallel()
	got := execution.ActivityTimeoutFailure(execution.TimeoutKindHeartbeat, []byte(`"progress-50"`))
	want := `{"type":"TimeoutError","kind":"HEARTBEAT","message":"heartbeat timeout","heartbeat_details":"progress-50"}`
	if string(got) != want {
		t.Errorf("ActivityTimeoutFailure = %s, want %s", got, want)
	}
	bare := execution.ActivityTimeoutFailure(execution.TimeoutKindStartToClose, nil)
	if string(bare) != `{"type":"TimeoutError","kind":"START_TO_CLOSE","message":"start-to-close timeout"}` {
		t.Errorf("bare ActivityTimeoutFailure = %s", bare)
	}
}
