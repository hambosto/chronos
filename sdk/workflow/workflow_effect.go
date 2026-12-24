package workflow

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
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
	// Key is the marker identity (family:name) used for positional matching.
	Key string
	// EventID is the MarkerRecorded event ID.
	EventID int64
	// Name is the marker family name (RecordedEffect,
	// RefreshableEffect, VersionGate, ...).
	Name string
	// Details is the recorded marker details payload.
	Details []byte
	// Failure is the recorded marker failure payload, when
	// the marker recorded a failure.
	Failure []byte
}

// Recorded runs fn once and records its result as a marker
// (section 7.3): on replay the recorded value is fed back
// and fn does NOT re-run. A marker recorded on an earlier
// task is matched positionally by (name, sequence).
func Recorded[T any](ctx Context, name string, fn func() (T, error)) (T, error) {
	var zero T
	scope, ok := ctx.(*SchedulerScope)
	if !ok || scope.sched == nil {
		return zero, ErrNoScheduler
	}
	sched := scope.sched
	key := "RecordedEffect:" + name
	if rec, found := sched.NextRecordedMarker(key); found {
		var value T
		if len(rec.Failure) > 0 && string(rec.Failure) != "null" {
			return zero, fmt.Errorf("workflow: recorded effect %q failed: %s: %w", name, rec.Failure, ErrMarkerMismatch)
		}
		if err := json.Unmarshal(rec.Details, &value); err != nil {
			return zero, fmt.Errorf("workflow: recorded effect %q decode: %w", name, err)
		}
		return value, nil
	}
	value, err := fn()
	attrs := map[string]any{"marker_name": key}
	if err != nil {
		failureBytes, merr := json.Marshal(map[string]any{"message": err.Error()}, json.Deterministic(true))
		if merr != nil {
			return zero, merr
		}
		attrs["failure"] = jsontext.Value(failureBytes)
		attrs["details"] = jsontext.Value("null")
	} else {
		details, merr := json.Marshal(value, json.Deterministic(true))
		if merr != nil {
			return zero, merr
		}
		attrs["details"] = jsontext.Value(details)
		attrs["failure"] = jsontext.Value("null")
	}
	encoded, merr := json.Marshal(attrs, json.Deterministic(true))
	if merr != nil {
		return zero, merr
	}
	sched.commands = append(sched.commands, Command{Kind: "RecordMarker", Attrs: encoded})
	sched.markerSeq++
	return value, err
}

// RecordedRefreshable runs fn and records its result,
// re-running ONLY when the recorded details changed since
// the last recorded value for this name (section 7.3):
// replay feeds the recorded value when unchanged; a value
// different from the last recorded one re-executes and
// records a fresh marker.
func RecordedRefreshable[T any](ctx Context, name string, fn func() (T, error)) (T, error) {
	var zero T
	scope, ok := ctx.(*SchedulerScope)
	if !ok || scope.sched == nil {
		return zero, ErrNoScheduler
	}
	sched := scope.sched
	key := "RefreshableEffect:" + name
	// Last recorded value for this name in this execution.
	// (Positional consumption mirrors Recorded; the refresh
	// check compares against it.)
	if rec, found := sched.PeekRecordedMarker(key); found {
		var recordedValue T
		if len(rec.Failure) == 0 || string(rec.Failure) == "null" {
			if err := json.Unmarshal(rec.Details, &recordedValue); err == nil {
				fresh, ferr := fn()
				if ferr == nil {
					freshBytes, merr := json.Marshal(fresh, json.Deterministic(true))
					if merr != nil {
						return zero, fmt.Errorf("workflow: refreshable effect encode: %w", merr)
					}
					recordedBytes, merr := json.Marshal(recordedValue, json.Deterministic(true))
					if merr != nil {
						return zero, fmt.Errorf("workflow: refreshable effect encode: %w", merr)
					}
					if string(freshBytes) == string(recordedBytes) {
						sched.ConsumeRecordedMarker(key)
						return recordedValue, nil
					}
					// Changed: fall through to record fresh.
					sched.ConsumeRecordedMarker(key)
					attrs := map[string]any{
						"marker_name": key,
						"details":     jsontext.Value(freshBytes),
						"failure":     jsontext.Value("null"),
					}
					encoded, merr := json.Marshal(attrs, json.Deterministic(true))
					if merr != nil {
						return zero, merr
					}
					sched.commands = append(sched.commands, Command{Kind: "RecordMarker", Attrs: encoded})
					sched.markerSeq++
					return fresh, nil
				}
				// fn errored on refresh-check: feed recorded.
				sched.ConsumeRecordedMarker(key)
				return recordedValue, nil
			}
		}
	}
	value, err := fn()
	attrs := map[string]any{"marker_name": key}
	if err != nil {
		failureBytes, merr := json.Marshal(map[string]any{"message": err.Error()}, json.Deterministic(true))
		if merr != nil {
			return zero, merr
		}
		attrs["failure"] = jsontext.Value(failureBytes)
		attrs["details"] = jsontext.Value("null")
	} else {
		details, merr := json.Marshal(value, json.Deterministic(true))
		if merr != nil {
			return zero, merr
		}
		attrs["details"] = jsontext.Value(details)
		attrs["failure"] = jsontext.Value("null")
	}
	encoded, merr := json.Marshal(attrs, json.Deterministic(true))
	if merr != nil {
		return zero, merr
	}
	sched.commands = append(sched.commands, Command{Kind: "RecordMarker", Attrs: encoded})
	sched.markerSeq++
	return value, err
}
