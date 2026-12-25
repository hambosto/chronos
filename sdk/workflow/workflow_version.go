package workflow

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
)

// ErrVersionTooLow reports a VersionGate whose recorded or
// default version is below the caller's minimum supported
// version (section 7.10: the SDK panics on -1 below min; the
// Chronos SDK surfaces it as a workflow error instead of a
// process panic so the failure rides the task).
var ErrVersionTooLow = fmt.Errorf("workflow: version below minimum")

// VersionGate returns the recorded version for changeID
// (section 7.10): the first time the change runs it records
// a VersionGate marker at maxSupported and returns it;
// replay returns the recorded value. When no marker exists
// AND future events remain in this task's history (replay
// of old code missing the change), it returns -1 and records
// nothing later this run. A -1 below minSupported is an
// error (version validation).
func VersionGate(ctx Context, changeID string, minSupported, maxSupported int64) (int64, error) {
	scope, ok := ctx.(*SchedulerScope)
	if !ok || scope.sched == nil {
		return 0, ErrNoScheduler
	}
	sched := scope.sched
	key := "VersionGate:" + changeID
	if sched.suppressedChanges[changeID] {
		if -1 < minSupported {
			return 0, fmt.Errorf("workflow: change %q absent in replay (version -1 below minimum %d): %w",
				changeID, minSupported, ErrVersionTooLow)
		}
		return -1, nil
	}
	if rec, found := sched.PeekRecordedMarker(key); found {
		sched.ConsumeRecordedMarker(key)
		var version int64
		if err := json.Unmarshal(rec.Details, &version); err != nil {
			return 0, fmt.Errorf("workflow: version gate %q decode: %w", changeID, err)
		}
		if version < minSupported {
			return 0, fmt.Errorf("workflow: change %q version %d below minimum %d: %w",
				changeID, version, minSupported, ErrVersionTooLow)
		}
		return version, nil
	}
	// No recorded marker: absent at the live head records
	// maxSupported; absent-with-future-events returns -1.
	if sched.HasFutureEvents() {
		if sched.suppressedChanges == nil {
			sched.suppressedChanges = map[string]bool{}
		}
		sched.suppressedChanges[changeID] = true
		if -1 < minSupported {
			return 0, fmt.Errorf("workflow: change %q absent in replay (version -1 below minimum %d): %w",
				changeID, minSupported, ErrVersionTooLow)
		}
		return -1, nil
	}
	attrs := map[string]any{
		MarkerNameKey:  key,
		DetailsKey:     jsontext.Value(fmt.Sprintf("%d", maxSupported)),
		FailureAttrKey: jsontext.Value(NullJSON),
	}
	encoded, err := json.Marshal(attrs, json.Deterministic(true))
	if err != nil {
		return 0, fmt.Errorf("version gate: %w", err)
	}
	sched.commands = append(sched.commands, Command{
		Kind:  RecordMarkerKind,
		Attrs: encoded,
	})
	sched.markerSeq++
	if maxSupported < minSupported {
		return 0, fmt.Errorf("workflow: change %q version %d below minimum %d: %w",
			changeID, maxSupported, minSupported, ErrVersionTooLow)
	}
	return maxSupported, nil
}

// ChangeGate is the boolean form of VersionGate (section
// 7.10): true iff the change marker is recorded. It uses
// its own marker key so a boolean check never masquerades
// as a version value.
func ChangeGate(ctx Context, changeID string) (bool, error) {
	scope, ok := ctx.(*SchedulerScope)
	if !ok || scope.sched == nil {
		return false, ErrNoScheduler
	}
	sched := scope.sched
	key := "ChangeGate:" + changeID
	if sched.suppressedChanges[key] {
		return false, nil
	}
	if _, found := sched.PeekRecordedMarker(key); found {
		sched.ConsumeRecordedMarker(key)
		return true, nil
	}
	if sched.HasFutureEvents() {
		if sched.suppressedChanges == nil {
			sched.suppressedChanges = map[string]bool{}
		}
		sched.suppressedChanges[key] = true
		return false, nil
	}
	attrs := map[string]any{
		MarkerNameKey:  key,
		DetailsKey:     jsontext.Value("true"),
		FailureAttrKey: jsontext.Value(NullJSON),
	}
	encoded, err := json.Marshal(attrs, json.Deterministic(true))
	if err != nil {
		return false, fmt.Errorf("change gate: %w", err)
	}
	sched.commands = append(sched.commands, Command{
		Kind:  RecordMarkerKind,
		Attrs: encoded,
	})
	sched.markerSeq++
	return true, nil
}

// HasFutureEvents reports whether delivered history holds
// events beyond the current replay position (section 7.10
// absent-in-replay detection): any unconsumed recorded
// activity, timer, signal, marker, or emitted command
// counts as future.
func (s *Scheduler) HasFutureEvents() bool {
	return s.UnconsumedActivities() > 0 || s.UnconsumedTimers() > 0 ||
		s.UnconsumedMarkers() > 0 || len(s.commands) > 0 || len(s.recordedSignals) > 0
}
