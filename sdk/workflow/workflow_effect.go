package workflow

import (
	"bytes"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
)

// Marker payload keys (section 7.3 RecordMarker attrs).
const (
	MarkerNameKey    = "marker_name"
	DetailsKey       = "details"
	FailureAttrKey   = "failure"
	MessageKey       = "message"
	NullJSON         = "null"
	RecordMarkerKind = "RecordMarker"
)

// ErrMarkerMismatch reports a recorded marker whose details
// do not match the value workflow code produced on replay
// (section 7.3 non-determinism).
var ErrMarkerMismatch = errors.New("workflow: marker mismatch")

// RecordedMarker is one MarkerRecorded event already in
// the delivered history (recorded-outcome feeding, section
// 7.3): the worker builds these from history before running
// workflow code.
type RecordedMarker struct {
	Key     string
	Name    string
	Details []byte
	Failure []byte
	EventID int64
}

// Recorded runs fn once and records its result as a marker
// (section 7.3): on replay the recorded value is fed back
// and fn does NOT re-run. A marker recorded on an earlier
// task is matched positionally by (name, sequence).
func Recorded[T any](ctx Context, name string, produce func() (T, error)) (T, error) {
	var zero T
	scope, ok := ctx.(*SchedulerScope)
	if !ok || scope.sched == nil {
		return zero, ErrNoScheduler
	}
	sched := scope.sched
	key := "RecordedEffect:" + name
	if rec, found := sched.NextRecordedMarker(key); found {
		var value T
		if len(rec.Failure) > 0 && string(rec.Failure) != NullJSON {
			return zero, fmt.Errorf("workflow: recorded effect %q failed: %s: %w", name, rec.Failure, ErrMarkerMismatch)
		}
		if err := json.Unmarshal(rec.Details, &value); err != nil {
			return zero, fmt.Errorf("workflow: recorded effect %q decode: %w", name, err)
		}
		return value, nil
	}
	value, err := produce()
	if merr := sched.RecordProducedMarker(key, value, err, "recorded"); merr != nil {
		return zero, merr
	}
	return value, err
}

// RecordProducedMarker marshals one produced outcome (value or
// failure) into a marker command and appends it to the scheduler
// (section 7.3): the shared record tail of Recorded and
// RecordedRefreshable. Label ("recorded"/"recorded refreshable")
// names the effect in wrapped marshal errors.
func (s *Scheduler) RecordProducedMarker(key string, value any, produceErr error, label string) error {
	attrs := map[string]any{MarkerNameKey: key}
	if produceErr != nil {
		failureBytes, merr := json.Marshal(map[string]any{MessageKey: produceErr.Error()}, json.Deterministic(true))
		if merr != nil {
			return fmt.Errorf("%s: %w", label, merr)
		}
		attrs["failure"] = jsontext.Value(failureBytes)
		attrs["details"] = jsontext.Value(NullJSON)
	} else {
		details, merr := json.Marshal(value, json.Deterministic(true))
		if merr != nil {
			return fmt.Errorf("%s: %w", label, merr)
		}
		attrs["details"] = jsontext.Value(details)
		attrs["failure"] = jsontext.Value(NullJSON)
	}
	encoded, merr := json.Marshal(attrs, json.Deterministic(true))
	if merr != nil {
		return fmt.Errorf("%s: %w", label, merr)
	}
	s.commands = append(s.commands, Command{
		Kind:  RecordMarkerKind,
		Attrs: encoded,
	})
	s.markerSeq++
	return nil
}

// RecordedRefreshable runs fn and records its result,
// re-running ONLY when the recorded details changed since
// the last recorded value for this name (section 7.3):
// replay feeds the recorded value WITHOUT executing fn
// (upstream MutableSideEffect replay,
// internal_event_handlers.go:1180-1188); a value different
// from the last recorded one on the live head re-executes
// and records a fresh marker. A recorded failure feeds back
// as the returned error (never a fresh produce). Absent a
// recorded marker in replay (future events remain) is
// non-determinism (upstream panicIllegalState :1198-1201;
// Chronos surfaces ErrNonDeterminism).
func RecordedRefreshable[T any](ctx Context, name string, produce func() (T, error)) (T, error) {
	var zero T
	scope, ok := ctx.(*SchedulerScope)
	if !ok || scope.sched == nil {
		return zero, ErrNoScheduler
	}
	sched := scope.sched
	key := "RefreshableEffect:" + name
	// Last recorded value for this name in this execution.
	// (Positional consumption mirrors Recorded; the refresh
	// check compares against it on the live head only.)
	if rec, found := sched.PeekRecordedMarker(key); found {
		sched.ConsumeRecordedMarker(key)
		// Recorded failure feeds back (never re-produce).
		if len(rec.Failure) > 0 && string(rec.Failure) != NullJSON {
			return zero, fmt.Errorf("workflow: recorded effect %q failed: %s: %w", name, rec.Failure, ErrMarkerMismatch)
		}
		var recordedValue T
		if err := json.Unmarshal(rec.Details, &recordedValue); err != nil {
			return zero, fmt.Errorf("workflow: refreshable effect %q decode: %w", name, err)
		}
		// Replay feeding: a recorded marker in delivered
		// history means this call is replaying past events —
		// feed it back without executing fn (upstream :1180).
		// The live-head refresh (changed value → re-record)
		// applies only when no future events remain beyond
		// this marker, i.e. the marker is the last recorded
		// event: then compare and possibly re-record.
		if sched.HasFutureEvents() {
			return recordedValue, nil
		}
		fresh, ferr := produce()
		if ferr != nil {
			// fn errored on refresh-check: feed recorded.
			return recordedValue, nil
		}
		freshBytes, merr := json.Marshal(fresh, json.Deterministic(true))
		if merr != nil {
			return zero, fmt.Errorf("workflow: refreshable effect encode: %w", merr)
		}
		recordedBytes, merr := json.Marshal(recordedValue, json.Deterministic(true))
		if merr != nil {
			return zero, fmt.Errorf("workflow: refreshable effect encode: %w", merr)
		}
		if bytes.Equal(freshBytes, recordedBytes) {
			return recordedValue, nil
		}
		// Changed at the live head: record fresh.
		attrs := map[string]any{
			MarkerNameKey:  key,
			DetailsKey:     jsontext.Value(freshBytes),
			FailureAttrKey: jsontext.Value(NullJSON),
		}
		encoded, merr := json.Marshal(attrs, json.Deterministic(true))
		if merr != nil {
			return zero, fmt.Errorf("recorded refreshable: %w", merr)
		}
		sched.commands = append(sched.commands, Command{
			Kind:  RecordMarkerKind,
			Attrs: encoded,
		})
		sched.markerSeq++
		return fresh, nil
	}
	// Absent in replay (future events remain): non-determinism.
	if sched.HasFutureEvents() {
		return zero, fmt.Errorf("workflow: refreshable effect %q absent in replay: %w", name, ErrNonDeterminism)
	}
	value, err := produce()
	if merr := sched.RecordProducedMarker(key, value, err, "recorded refreshable"); merr != nil {
		return zero, merr
	}
	return value, err
}
