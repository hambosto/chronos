package workflow

import (
	"cmp"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"reflect"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"
)

// ErrNonDeterminism reports replayed code issuing an activity
// that does not match the next recorded ActivityScheduled
// (section 7.3). The worker replayer translates it into its
// own named mismatch at the history boundary.
var ErrNonDeterminism = errors.New("workflow: non-determinism detected")

// ErrActivityTypeRequired reports an activity reference with no
// resolvable type name (empty string or a non-function value).
var ErrActivityTypeRequired = errors.New("workflow: activity type is required")

// RetryPolicy configures activity retries (Appendix B). Zero
// fields take the documented defaults at schedule time;
// MaximumAttempts 0 means unlimited attempts counting the
// first try (DECISIONS §69).
type RetryPolicy struct {
	InitialInterval        time.Duration `json:"initial_interval_ns"`
	BackoffCoefficient     float64       `json:"backoff_coefficient"`
	MaximumInterval        time.Duration `json:"maximum_interval_ns"`
	MaximumAttempts        int32         `json:"maximum_attempts"`
	NonRetryableErrorTypes []string      `json:"non_retryable_error_types,omitempty"`
}

// ActivityOptions carries per-activity execution options
// (section 7.4). Zero timeouts are unlimited except the
// required pair rule: at least one of StartToCloseTimeout and
// ScheduleToCloseTimeout must be set (Appendix B).
type ActivityOptions struct {
	// ActivityID pins the workflow-scoped ID; empty assigns
	// the next deterministic sequence ID ("1", "2", ...).
	ActivityID string
	// TaskQueue overrides the workflow's queue.
	TaskQueue string
	// Headers propagate to the activity (section 7.4).
	Headers                map[string]string
	ScheduleToStartTimeout time.Duration
	StartToCloseTimeout    time.Duration
	ScheduleToCloseTimeout time.Duration
	HeartbeatTimeout       time.Duration
	RetryPolicy            *RetryPolicy
	// WaitForCancellation records the boolean wait option
	// (section 7.4; consumed by cancellation handling, M3.6).
	WaitForCancellation bool
}

// WithActivityOptions returns a context carrying activity
// options for subsequent ExecuteActivity calls on it.
func WithActivityOptions(ctx Context, opts ActivityOptions) Context {
	scope, ok := ctx.(*SchedulerScope)
	if !ok || scope.sched == nil {
		return ctx
	}
	return &SchedulerScope{
		scope: scope.scope, now: scope.now, info: scope.info,
		sched: scope.sched, activityOptions: &opts,
	}
}

// Command is one command emitted by scheduled workflow code
// during a task run (Appendix D.1 wire attrs in JSON bytes,
// translated to the client command by the worker).
type Command struct {
	// Kind is the command kind (ScheduleActivity, ...).
	Kind string
	// Attrs is the command attributes JSON.
	Attrs []byte
}

// RecordedActivity is one ActivityScheduled already present in
// the delivered history (recorded-outcome feeding, section
// 7.3): the worker builds these from history before running
// workflow code; ExecuteActivity consumes them positionally
// and resolves futures from terminal outcomes without
// re-emitting commands.
type RecordedActivity struct {
	// ScheduledEventID is the ActivityScheduled event ID.
	ScheduledEventID int64
	// ActivityID is the workflow-scoped activity ID.
	ActivityID string
	// ActivityType is the recorded type name.
	ActivityType string
	// HasResult reports an ActivityCompleted outcome.
	HasResult bool
	// Result is the recorded result JSON (valid when HasResult).
	Result []byte
	// Failure is the recorded terminal failure JSON.
	Failure []byte
	// FailureType is the recorded failure type name.
	FailureType string
	// RetryState is the recorded terminal retry state.
	RetryState string
	// TimedOut reports an ActivityTimedOut outcome.
	TimedOut bool
	// TimeoutKind is the recorded timeout kind.
	TimeoutKind string
	// Canceled reports an ActivityCanceled outcome.
	Canceled bool
}

// CanceledError is the typed cancellation failure an activity
// future resolves with when the activity was canceled
// (Appendix B; the workflow decides whether to wait, section
// 7.4 — a canceled activity may still succeed instead).
type CanceledError struct {
	// ActivityID is the workflow-scoped activity ID.
	ActivityID string
	// ActivityType is the activity type name.
	ActivityType string
	// ScheduledEventID is the ActivityScheduled event ID.
	ScheduledEventID int64
}

// Error returns the cancellation message.
func (e *CanceledError) Error() string { return "activity canceled" }

// Is reports this error matches ErrCanceled-shaped identity
// for workflow code branching on cancellation.
func (e *CanceledError) Is(target error) bool {
	return target == ErrCanceled
}

// ActivityError is the typed terminal-activity failure seen by
// workflow code (Appendix B): identity, retry state, and the
// recorded failure as cause.
type ActivityError struct {
	// ActivityID is the workflow-scoped activity ID.
	ActivityID string
	// ActivityType is the activity type name.
	ActivityType string
	// RetryState is the recorded retry state (Appendix B).
	RetryState string
	// ScheduledEventID is the ActivityScheduled event ID.
	ScheduledEventID int64
	// StartedEventID is the final ActivityStarted event ID.
	StartedEventID int64
	cause          error
}

// Error returns the activity failure message.
func (e *ActivityError) Error() string {
	if e.cause != nil {
		return e.cause.Error()
	}
	return "activity failed"
}

// Unwrap returns the recorded failure cause.
func (e *ActivityError) Unwrap() error { return e.cause }

// TimeoutKind names an activity timeout (Appendix B).
type TimeoutKind string

// Activity timeout kinds.
const (
	TimeoutScheduleToStart TimeoutKind = "SCHEDULE_TO_START"
	TimeoutStartToClose    TimeoutKind = "START_TO_CLOSE"
	TimeoutScheduleToClose TimeoutKind = "SCHEDULE_TO_CLOSE"
	TimeoutHeartbeat       TimeoutKind = "HEARTBEAT"
	TimeoutUnspecified     TimeoutKind = "TIMEOUT_UNSPECIFIED"
)

// TimeoutError is the typed activity timeout failure
// (Appendix B): kind plus last heartbeat details when known.
type TimeoutError struct {
	// Kind is the timeout that fired.
	Kind TimeoutKind
	// ActivityID is the workflow-scoped activity ID.
	ActivityID string
	// ActivityType is the activity type name.
	ActivityType string
	// ScheduledEventID is the ActivityScheduled event ID.
	ScheduledEventID int64
	// LastHeartbeatDetails is the last recorded heartbeat
	// payload, when the failure carries it.
	LastHeartbeatDetails []byte
}

// Error returns the timeout message.
func (e *TimeoutError) Error() string {
	return "activity timeout: " + string(e.Kind)
}

// RequestCancelActivity records a cancellation request for
// one open activity (section 7.4): the server appends
// ActivityCancelRequested at most once per activity and the
// running attempt learns on its next heartbeat. wait records
// the boolean wait-for-cancellation option (the workflow
// waits for acknowledgement/timeout before proceeding; with
// wait=false the workflow proceeds immediately and a canceled
// activity may still succeed).
func RequestCancelActivity(ctx Context, activityID string, wait bool) error {
	scope, ok := ctx.(*SchedulerScope)
	if !ok || scope.sched == nil {
		return ErrNoScheduler
	}
	if activityID == "" {
		return ErrActivityTypeRequired
	}
	scope.sched.pendingCancels[activityID] = wait
	// Replay: an already-recorded activity's cancel was
	// recorded when it first ran; re-emitting would duplicate
	// the request (server dedups to one event, but the wire
	// attrs carry no scheduled ID yet). Consume silently.
	if slices.ContainsFunc(scope.sched.recorded, func(r RecordedActivity) bool {
		return r.ActivityID == activityID
	}) {
		return nil
	}
	attrs, err := json.Marshal(map[string]any{
		"scheduled_event_id":    0,
		"activity_id":           activityID,
		"wait_for_cancellation": wait,
	}, json.Deterministic(true))
	if err != nil {
		return fmt.Errorf("workflow: encode cancel attrs: %w", err)
	}
	scope.sched.commands = append(scope.sched.commands, Command{
		Kind: "RequestCancelActivity", Attrs: attrs,
	})
	return nil
}

// ExecuteActivity schedules an activity by type name (or
// function value, named after the function) and returns its
// future (section 9.2). The single arg is the activity input.
func ExecuteActivity(ctx Context, activity any, args ...any) *Future[any] {
	return ExecuteActivityAs[any](ctx, activity, args...)
}

// ExecuteActivityAs is the typed facade over ExecuteActivity:
// the recorded result decodes into T at resolution time.
func ExecuteActivityAs[T any](ctx Context, activity any, args ...any) *Future[T] {
	future, settable := NewSettableFuture[T]()
	scope, ok := ctx.(*SchedulerScope)
	if !ok || scope.sched == nil {
		settable.ResolveFirst(nil, ErrNoScheduler)
		return future
	}
	sched := scope.sched
	future.SetWake(sched.Wake)
	// Resolve the type name (string literal wins; function
	// values name after the function, section 9.3).
	typeName := ""
	switch value := activity.(type) {
	case string:
		typeName = value
	default:
		fn := reflect.ValueOf(activity)
		if fn.Kind() == reflect.Func && !fn.IsNil() {
			name := runtime.FuncForPC(fn.Pointer()).Name()
			if _, after, found := strings.CutLast(name, "."); found {
				typeName = after
			}
		}
	}
	if typeName == "" {
		settable.ResolveFirst(nil, ErrActivityTypeRequired)
		return future
	}
	opts := ActivityOptions{}
	if scope.activityOptions != nil {
		opts = *scope.activityOptions
	}
	seq := sched.activitySeq
	sched.activitySeq++
	activityID := opts.ActivityID
	if activityID == "" {
		activityID = strconv.Itoa(seq + 1)
	}
	// A pending same-task cancellation request for this
	// activity (from RequestCancelActivity) rides ahead of the
	// schedule in command order.
	if pending, pendingOK := sched.pendingCancels[activityID]; pendingOK {
		delete(sched.pendingCancels, activityID)
		attrs, err := json.Marshal(map[string]any{
			"scheduled_event_id":    0,
			"activity_id":           activityID,
			"wait_for_cancellation": pending,
		}, json.Deterministic(true))
		if err != nil {
			settable.ResolveFirst(nil, NewApplicationError("cancel attrs encode failed", "PayloadsTooLarge", true))
			return future
		}
		sched.commands = append(sched.commands, Command{Kind: "RequestCancelActivity", Attrs: attrs})
	}
	// Recorded-outcome feeding: consume the next recorded
	// schedule positionally (section 7.3).
	if sched.recordedIndex < len(sched.recorded) {
		rec := sched.recorded[sched.recordedIndex]
		if rec.ActivityType != typeName || (opts.ActivityID != "" && rec.ActivityID != opts.ActivityID) {
			settable.ResolveFirst(nil, fmt.Errorf("workflow: event %d (%s): activity mismatch produced %s id %s recorded %s id %s: %w",
				rec.ScheduledEventID, "ActivityScheduled", typeName, activityID, rec.ActivityType, rec.ActivityID, ErrNonDeterminism))
			return future
		}
		sched.recordedIndex++
		switch {
		case !rec.HasResult && !rec.TimedOut && !rec.Canceled && len(rec.Failure) == 0:
			// Recorded but unfinished (still running when
			// this task was claimed): leave the future
			// pending — Get parks to the task boundary.
		case rec.Canceled:
			settable.ResolveFirst(nil, &CanceledError{
				ActivityID:       rec.ActivityID,
				ActivityType:     rec.ActivityType,
				ScheduledEventID: rec.ScheduledEventID,
			})
		case rec.HasResult:
			var zero T
			if err := json.Unmarshal(rec.Result, &zero); err != nil {
				settable.ResolveFirst(nil, NewApplicationError("activity result decode failed", "TypeMismatch", true))
				return future
			}
			settable.ResolveFirst(zero, nil)
		case rec.TimedOut:
			settable.ResolveFirst(nil, &TimeoutError{
				Kind:                 TimeoutKind(rec.TimeoutKind),
				ActivityID:           rec.ActivityID,
				ActivityType:         rec.ActivityType,
				ScheduledEventID:     rec.ScheduledEventID,
				LastHeartbeatDetails: rec.Failure,
			})
		default:
			var attrs struct {
				Message string `json:"message"`
				Type    string `json:"type"`
			}
			if err := json.Unmarshal(rec.Failure, &attrs); err != nil {
				attrs.Message = "activity failed"
			}
			failureType := rec.FailureType
			failureType = cmp.Or(failureType, attrs.Type)
			if failureType == "CanceledError" {
				settable.ResolveFirst(nil, &CanceledError{
					ActivityID:       rec.ActivityID,
					ActivityType:     rec.ActivityType,
					ScheduledEventID: rec.ScheduledEventID,
				})
				return future
			}
			cause := NewApplicationError(attrs.Message, failureType, false)
			settable.ResolveFirst(nil, &ActivityError{
				ActivityID:       rec.ActivityID,
				ActivityType:     rec.ActivityType,
				RetryState:       rec.RetryState,
				ScheduledEventID: rec.ScheduledEventID,
				cause:            cause,
			})
		}
		return future
	}
	// Fresh schedule: emit the command; the future resolves
	// when the terminal event is fed in a later task.
	var input jsontext.Value
	if len(args) > 0 && args[0] != nil {
		raw, err := json.Marshal(args[0], json.Deterministic(true))
		if err != nil {
			settable.ResolveFirst(nil, NewApplicationError("activity input encode failed", "PayloadsTooLarge", true))
			return future
		}
		input = jsontext.Value(raw)
	}
	// json/v2 has no time.Duration representation; carry the
	// retry policy as nanosecond integers (the wire form the
	// server's RetryPolicyState already speaks).
	var retryPolicy any
	if opts.RetryPolicy != nil {
		retryPolicy = struct {
			InitialIntervalNs      int64    `json:"initial_interval_ns"`
			BackoffCoefficient     float64  `json:"backoff_coefficient"`
			MaximumIntervalNs      int64    `json:"maximum_interval_ns"`
			MaximumAttempts        int32    `json:"maximum_attempts"`
			NonRetryableErrorTypes []string `json:"non_retryable_error_types,omitempty"`
		}{
			InitialIntervalNs:      int64(opts.RetryPolicy.InitialInterval),
			BackoffCoefficient:     opts.RetryPolicy.BackoffCoefficient,
			MaximumIntervalNs:      int64(opts.RetryPolicy.MaximumInterval),
			MaximumAttempts:        opts.RetryPolicy.MaximumAttempts,
			NonRetryableErrorTypes: opts.RetryPolicy.NonRetryableErrorTypes,
		}
	}
	queue := opts.TaskQueue
	queue = cmp.Or(queue, scope.info.TaskQueue)
	attrs, err := json.Marshal(struct {
		ActivityID               string            `json:"activity_id"`
		ActivityType             string            `json:"activity_type"`
		TaskQueue                string            `json:"task_queue"`
		Input                    jsontext.Value    `json:"input"`
		Headers                  map[string]string `json:"headers,omitempty"`
		ScheduleToStartTimeoutNs int64             `json:"schedule_to_start_timeout_ns"`
		StartToCloseTimeoutNs    int64             `json:"start_to_close_timeout_ns"`
		ScheduleToCloseTimeoutNs int64             `json:"schedule_to_close_timeout_ns"`
		HeartbeatTimeoutNs       int64             `json:"heartbeat_timeout_ns"`
		RetryPolicy              any               `json:"retry_policy"`
		Priority                 int16             `json:"priority"`
	}{
		ActivityID: activityID, ActivityType: typeName, TaskQueue: queue,
		Input: input, Headers: opts.Headers,
		ScheduleToStartTimeoutNs: int64(opts.ScheduleToStartTimeout),
		StartToCloseTimeoutNs:    int64(opts.StartToCloseTimeout),
		ScheduleToCloseTimeoutNs: int64(opts.ScheduleToCloseTimeout),
		HeartbeatTimeoutNs:       int64(opts.HeartbeatTimeout),
		RetryPolicy:              retryPolicy, Priority: 3,
	}, json.Deterministic(true))
	if err != nil {
		settable.ResolveFirst(nil, NewApplicationError("activity attrs encode failed", "PayloadsTooLarge", true))
		return future
	}
	sched.commands = append(sched.commands, Command{Kind: "ScheduleActivity", Attrs: attrs})
	return future
}
