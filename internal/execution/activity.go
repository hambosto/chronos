package execution

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"time"
)

// ErrStaleActivityToken reports an activity task token whose
// activity identity or attempt no longer matches the locked
// mutable state: the attempt completed, failed, timed out, or was
// superseded (I6; first terminal outcome wins, section 7.4).
var ErrStaleActivityToken = errors.New("execution: stale activity task token")

// RetryPolicyState is the materialized activity retry policy
// carried in mutable state (Appendix B defaults applied at
// schedule time when a policy is present on the wire).
type RetryPolicyState struct {
	InitialIntervalNs      int64    `json:"initial_interval_ns"`
	BackoffCoefficient     float64  `json:"backoff_coefficient"`
	MaximumIntervalNs      int64    `json:"maximum_interval_ns"`
	MaximumAttempts        int32    `json:"maximum_attempts"`
	NonRetryableErrorTypes []string `json:"non_retryable_error_types,omitempty"`
}

// ActivityState is one open workflow activity in mutable state
// (section 7.4): scheduling attributes, attempt bookkeeping,
// heartbeat/resume state, and cancellation flags. Terminal
// activities leave the map (first-terminal-wins, DECISIONS §69);
// the terminal event is the durable record.
type ActivityState struct {
	ID                      string            `json:"id"`
	Type                    string            `json:"type"`
	TaskQueue               string            `json:"task_queue"`
	Input                   json.RawMessage   `json:"input"`
	Headers                 map[string]string `json:"headers,omitempty"`
	ScheduledEventID        int64             `json:"scheduled_event_id"`
	StartedEventID          int64             `json:"started_event_id,omitempty"`
	WorkflowTaskCompletedID int64             `json:"workflow_task_completed_event_id"`
	Attempt                 int32             `json:"attempt"`
	Status                  string            `json:"status"`
	Identity                string            `json:"identity,omitempty"`
	Priority                int16             `json:"priority"`
	ScheduleToStartNs       int64             `json:"schedule_to_start_ns"`
	StartToCloseNs          int64             `json:"start_to_close_ns"`
	ScheduleToCloseNs       int64             `json:"schedule_to_close_ns"`
	HeartbeatTimeoutNs      int64             `json:"heartbeat_timeout_ns"`
	RetryPolicy             *RetryPolicyState `json:"retry_policy,omitempty"`
	LastFailure             json.RawMessage   `json:"last_failure,omitempty"`
	LastFailureType         string            `json:"last_failure_type,omitempty"`
	LastFailureRetryState   string            `json:"last_failure_retry_state,omitempty"`
	HeartbeatDetails        json.RawMessage   `json:"heartbeat_details,omitempty"`
	LastHeartbeatAtNs       int64             `json:"last_heartbeat_at_ns,omitempty"`
	HeartbeatCount          int64             `json:"heartbeat_count,omitempty"`
	CancelRequested         bool              `json:"cancel_requested,omitempty"`
	LatestCancelRequestedID int64             `json:"latest_cancel_requested_id,omitempty"`
	Paused                  bool              `json:"paused,omitempty"`
}

// HasRetryPolicy reports whether a retry policy was present on
// the wire at schedule time (section 7.4 ActivityStarted
// deferral keys on presence, not on materialized values).
func (a *ActivityState) HasRetryPolicy() bool { return a.RetryPolicy != nil }

// Lease returns the crash-redelivery lease for one dispatch: the
// start-to-close timeout (which defaults from schedule-to-close
// at schedule time, so it is always set on a valid activity).
func (a *ActivityState) Lease() time.Duration {
	ns := a.StartToCloseNs
	if ns <= 0 {
		ns = a.ScheduleToCloseNs
	}
	if ns <= 0 {
		return 10 * time.Second
	}
	return time.Duration(ns)
}

// TimerPayload is the timer_tasks payload linking one timer
// row to its activity (the row columns carry the rest).
func (a *ActivityState) TimerPayload() []byte {
	data, err := json.Marshal(map[string]any{"activity_id": a.ID})
	if err != nil {
		return []byte(`{}`)
	}
	return data
}

// ActivityByScheduled finds the open activity answering one
// scheduled event, returning its map key for fold updates.
func (m *MutableState) ActivityByScheduled(scheduledEventID int64) (*ActivityState, string, bool) {
	for id, act := range m.Activities {
		if act.ScheduledEventID == scheduledEventID {
			return act, id, true
		}
	}
	return nil, "", false
}

// ActivityAttributes is the ScheduleActivity command payload
// (Appendix D.1) in JSON wire form: the completion Result data.
type ActivityAttributes struct {
	ActivityID         string            `json:"activity_id"`
	ActivityType       string            `json:"activity_type"`
	TaskQueue          string            `json:"task_queue"`
	Input              json.RawMessage   `json:"input"`
	Headers            map[string]string `json:"headers,omitempty"`
	ScheduleToStartNs  int64             `json:"schedule_to_start_timeout_ns"`
	StartToCloseNs     int64             `json:"start_to_close_timeout_ns"`
	ScheduleToCloseNs  int64             `json:"schedule_to_close_timeout_ns"`
	HeartbeatTimeoutNs int64             `json:"heartbeat_timeout_ns"`
	RetryPolicy        *RetryPolicyState `json:"retry_policy"`
	Priority           int16             `json:"priority"`
}

// ScheduleAttributes decodes one ScheduleActivity command's
// attributes from its Result payload (method on Command so the
// decode rule lives with the command type, section 18.2).
func (c Command) ScheduleAttributes() (ActivityAttributes, error) {
	var attrs ActivityAttributes
	if len(c.Result) == 0 {
		return attrs, fmt.Errorf("execution: %w: empty ScheduleActivity attributes", ErrInvalidCommand)
	}
	if err := json.Unmarshal(c.Result, &attrs); err != nil {
		return attrs, fmt.Errorf("execution: %w: %w", ErrInvalidCommand, err)
	}
	return attrs, nil
}

// CancelAttributes is the RequestCancelActivity command
// payload (Appendix D.1) in JSON wire form.
type CancelAttributes struct {
	ScheduledEventID    int64  `json:"scheduled_event_id"`
	ActivityID          string `json:"activity_id"`
	WaitForCancellation bool   `json:"wait_for_cancellation"`
}

// CancelAttributes decodes one RequestCancelActivity
// command's attributes from its Result payload (method on
// Command so the decode rule lives with the command type).
func (c Command) CancelAttributes() (CancelAttributes, error) {
	var attrs CancelAttributes
	if len(c.Result) == 0 {
		return attrs, fmt.Errorf("execution: %w: empty RequestCancelActivity attributes", ErrInvalidCommand)
	}
	if err := json.Unmarshal(c.Result, &attrs); err != nil {
		return attrs, fmt.Errorf("execution: %w: %w", ErrInvalidCommand, err)
	}
	if attrs.ScheduledEventID <= 0 && attrs.ActivityID == "" {
		return attrs, fmt.Errorf("execution: %w: BadRequestCancelActivityAttributes: scheduled_event_id or activity_id is required", ErrInvalidCommand)
	}
	if attrs.ScheduledEventID < 0 {
		return attrs, fmt.Errorf("execution: %w: BadRequestCancelActivityAttributes: negative scheduled_event_id", ErrInvalidCommand)
	}
	return attrs, nil
}

// Normalize applies the Appendix B timeout defaulting in
// place: start-to-close defaults from schedule-to-close when
// unset. The at-least-one rule is validated by the caller. A
// present retry policy materializes Appendix B defaults (the
// server is the authority; zero wire fields mean unset).
func (a *ActivityAttributes) Normalize() {
	if a.StartToCloseNs == 0 {
		a.StartToCloseNs = a.ScheduleToCloseNs
	}
	if a.Priority == 0 {
		a.Priority = 3
	}
	if a.RetryPolicy != nil {
		policy := a.RetryPolicy
		if policy.InitialIntervalNs == 0 {
			policy.InitialIntervalNs = int64(time.Second)
		}
		if policy.BackoffCoefficient == 0 {
			policy.BackoffCoefficient = 2.0
		}
		if policy.MaximumIntervalNs == 0 {
			policy.MaximumIntervalNs = 100 * policy.InitialIntervalNs
		}
	}
}

// NextInterval computes the exact retry delay after the given
// 1-based attempt failed (section 7.4): min(maximum interval,
// initial · coefficient^(attempt-1)), no server jitter. The
// cap comparison happens in float space so huge attempt counts
// saturate at the maximum instead of overflowing.
func (p *RetryPolicyState) NextInterval(attempt int32) time.Duration {
	interval := float64(p.InitialIntervalNs) * math.Pow(p.BackoffCoefficient, float64(attempt-1))
	if interval >= float64(p.MaximumIntervalNs) {
		return time.Duration(p.MaximumIntervalNs)
	}
	return time.Duration(interval)
}

// TerminalData builds one terminal activity event's attributes
// (Appendix C shapes per terminal kind).
func (a *ActivityState) TerminalData(
	terminalType string,
	payload json.RawMessage,
	failureType string,
	retryState string,
) ([]byte, error) {
	var data []byte
	var err error
	switch terminalType {
	case EventActivityCompleted:
		data, err = json.Marshal(map[string]any{
			"result":             payload,
			"scheduled_event_id": a.ScheduledEventID,
			"started_event_id":   a.StartedEventID,
			"identity":           a.Identity,
		})
	case EventActivityCanceled:
		data, err = json.Marshal(map[string]any{
			"details":                          payload,
			"latest_cancel_requested_event_id": a.LatestCancelRequestedID,
			"scheduled_event_id":               a.ScheduledEventID,
			"started_event_id":                 a.StartedEventID,
			"identity":                         a.Identity,
		})
	default:
		attrs := map[string]any{
			"failure":            payload,
			"scheduled_event_id": a.ScheduledEventID,
			"started_event_id":   a.StartedEventID,
			"retry_state":        retryState,
		}
		if failureType != "" {
			attrs["failure_type"] = failureType
		}
		if terminalType == EventActivityFailed {
			attrs["identity"] = a.Identity
		}
		data, err = json.Marshal(attrs)
	}
	if err != nil {
		return nil, fmt.Errorf("execution: terminal data: %w", err)
	}
	return data, nil
}
