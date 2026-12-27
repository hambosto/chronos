package workflow

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"sort"
)

// ErrVersionTooLow reports a VersionGate whose recorded or
// default version is below the caller's minimum supported
// version (section 7.10: the SDK panics on -1 below min; the
// Chronos SDK surfaces it as a workflow error instead of a
// process panic so the failure rides the task).
var ErrVersionTooLow = fmt.Errorf("workflow: version below minimum")

// ErrVersionTooHigh reports a VersionGate whose recorded version
// exceeds the caller's maximum supported version (upstream
// validateVersion second bound,
// internal_event_handlers.go:969-973; the Chronos SDK surfaces
// it as a workflow error like the low bound).
var ErrVersionTooHigh = fmt.Errorf("workflow: version above maximum")

// ChangeVersionsAttrKey is the reserved catalog attribute the
// SDK maintains on first VersionGate record (upstream
// TemporalChangeVersion, internal/workflow.go:2548): a
// KeywordList of "changeID-version" pairs. User upserts of
// this key are rejected by the server as system-owned.
const ChangeVersionsAttrKey = "ChangeVersions"

// ValidateVersionBounds applies the upstream validateVersion
// both-bounds rule (internal_event_handlers.go:963-974) to one
// resolved version: below-min and above-max both error.
func ValidateVersionBounds(changeID string, version, minSupported, maxSupported int64) error {
	if version < minSupported {
		return fmt.Errorf("workflow: change %q version %d below minimum %d: %w",
			changeID, version, minSupported, ErrVersionTooLow)
	}
	if version > maxSupported {
		return fmt.Errorf("workflow: change %q version %d above maximum %d: %w",
			changeID, version, maxSupported, ErrVersionTooHigh)
	}
	return nil
}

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
	// Per-task cache (upstream changeVersions,
	// internal_event_handlers.go:977-980): a repeat call in the
	// same task returns the cached version without consuming or
	// recording another marker.
	if version, ok := sched.changeVersions[changeID]; ok {
		if err := ValidateVersionBounds(changeID, version, minSupported, maxSupported); err != nil {
			return 0, err
		}
		return version, nil
	}
	if sched.suppressedChanges[changeID] {
		if err := ValidateVersionBounds(changeID, -1, minSupported, maxSupported); err != nil {
			return 0, err
		}
		return -1, nil
	}
	if rec, found := sched.PeekRecordedMarker(key); found {
		sched.ConsumeRecordedMarker(key)
		var version int64
		if err := json.Unmarshal(rec.Details, &version); err != nil {
			return 0, fmt.Errorf("workflow: version gate %q decode: %w", changeID, err)
		}
		if err := ValidateVersionBounds(changeID, version, minSupported, maxSupported); err != nil {
			return 0, err
		}
		sched.changeVersions[changeID] = version
		return version, nil
	}
	// No recorded marker: absent at the live head records
	// maxSupported; absent-with-future-events returns -1.
	if sched.HasFutureEvents() {
		if sched.suppressedChanges == nil {
			sched.suppressedChanges = map[string]bool{}
		}
		sched.suppressedChanges[changeID] = true
		sched.changeVersions[changeID] = -1
		if err := ValidateVersionBounds(changeID, -1, minSupported, maxSupported); err != nil {
			return 0, err
		}
		return -1, nil
	}
	if err := ValidateVersionBounds(changeID, maxSupported, minSupported, maxSupported); err != nil {
		return 0, err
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
	sched.changeVersions[changeID] = maxSupported
	// First-record catalog maintenance (upstream
	// createSearchAttributesForChangeVersion +
	// UpsertSearchAttributes, internal_event_handlers.go:
	// 995-1014): upsert ChangeVersions with every recorded
	// change so catalog filters can match. Chronos pins
	// sorted change-ID order for deterministic replay
	// (upstream iterates a map; values are a set).
	keys := make([]string, 0, len(sched.changeVersions))
	for id := range sched.changeVersions {
		keys = append(keys, id)
	}
	sort.Strings(keys)
	changes := make([]string, 0, len(keys))
	for _, id := range keys {
		changes = append(changes, fmt.Sprintf("%s-%d", id, sched.changeVersions[id]))
	}
	if err := sched.EmitAttributeCommand("UpsertIndexedAttributes", map[string]any{
		IndexedAttributesAttrKey: map[string]any{ChangeVersionsAttrKey: changes},
	}); err != nil {
		return 0, err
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
// absent-in-replay detection): any unconsumed recorded feed
// (activity, timer, signal, marker, child, external,
// annotation, indexed) counts as future.
func (s *Scheduler) HasFutureEvents() bool {
	return s.UnconsumedActivities() > 0 || s.UnconsumedTimers() > 0 ||
		s.UnconsumedMarkers() > 0 || s.UnconsumedSignals() > 0 ||
		s.UnconsumedChildren() > 0 || s.UnconsumedExternals() > 0 ||
		len(s.recordedAnnotations)-s.annotationIndex > 0 ||
		len(s.recordedIndexed)-s.indexedIndex > 0
}
