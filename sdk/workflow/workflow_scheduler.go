package workflow

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/hambosto/chronos/sdk/internal/coroutine"
)

// ErrNoScheduler reports a primitive used outside a scheduled
// execution (no dispatcher owns the coroutine).
var ErrNoScheduler = errors.New("workflow: no scheduler")

// SchedulerScope adapts a coroutine.Scope to the workflow Context
// surface (section 9.7). Workflow code never sees coroutine types.
type SchedulerScope struct {
	now             time.Time
	scope           coroutine.Scope
	sched           *Scheduler
	activityOptions *ActivityOptions
	childOptions    *ChildWorkflowOptions
	externalOptions *ExternalOptions
	cancelState     *CancelCauseState
	cancelCause     error
	info            ExecutionInfo
}

// Done returns the cancellation channel when this scope was
// cancelled (seeded from delivered history before the task
// runs, section 7.8), else the teardown channel. The check
// is synchronous: a seeded cancel is visible to workflow
// code on its first select (deterministic scheduler, §18a.5).
func (s *SchedulerScope) Done() <-chan struct{} {
	if s.cancelState != nil {
		select {
		case <-s.cancelState.Done():
			return s.cancelState.Done()
		default:
		}
	}
	return s.scope.Done()
}

// Err returns the teardown cause, or the cancellation cause
// when this scope was cancelled (section 7.8: ctx.Err()
// remains ErrCanceled-shaped while Cause carries the reason).
func (s *SchedulerScope) Err() error {
	if s.cancelState != nil {
		if cause := s.cancelState.Cause(); cause != nil {
			return ErrCanceledSentinel
		}
	}
	if err := s.scope.Err(); err != nil {
		return fmt.Errorf("workflow: scheduler scope err: %w", err)
	}
	return nil
}

// Deadline returns no deadline (timer deadlines are scheduler
// events, M4.1).
func (s *SchedulerScope) Deadline() (time.Time, bool) { return time.Time{}, false }

// Value returns nil (scheduler values land with replay, M2.6).
func (s *SchedulerScope) Value(_ any) any { return nil }

// Now returns the execution's deterministic time.
func (s *SchedulerScope) Now() time.Time { return s.now }

// Go launches a deterministic coroutine on the workflow scheduler.
func Go(ctx Context, task func(Context)) {
	scope, ok := ctx.(*SchedulerScope)
	if !ok || scope.scope == nil {
		return
	}
	parent := scope
	scope.scope.Spawn(func(inner coroutine.Scope) {
		task(&SchedulerScope{
			scope:           inner,
			now:             parent.now,
			info:            parent.info,
			sched:           parent.sched,
			activityOptions: parent.activityOptions,
			childOptions:    parent.childOptions,
			externalOptions: parent.externalOptions,
			cancelState:     parent.cancelState,
			cancelCause:     parent.cancelCause,
		})
	})
}

// Now returns deterministic workflow time (event timestamps).
func Now(ctx Context) time.Time {
	if scope, ok := ctx.(*SchedulerScope); ok {
		return scope.now
	}
	return time.Time{}
}

// GetInfo returns the current workflow info (section 9.2
// accessor name is Info; Info is the execution-info type
// alias in workflow.go, so the accessor keeps GetInfo).
func GetInfo(ctx Context) ExecutionInfo {
	if scope, ok := ctx.(*SchedulerScope); ok {
		return scope.info
	}
	return ExecutionInfo{}
}

// ExecutionInfo describes the running workflow execution.
type ExecutionInfo struct {
	// WorkflowID is the workflow ID.
	WorkflowID string
	// RunID is the run ID.
	RunID string
	// WorkflowType is the registered workflow name.
	WorkflowType string
	// TaskQueue is the queue the task arrived on.
	TaskQueue string
	// IsRolloverSuggested reports history-limit proximity (M6.4).
	IsRolloverSuggested bool
}

// Yield cooperatively yields to other ready coroutines.
func Yield(ctx Context) {
	if scope, ok := ctx.(*SchedulerScope); ok && scope.scope != nil {
		scope.scope.Yield()
	}
}

// Sleep parks on a durable timer (workflow_timer.go).

// Scheduler runs one workflow function deterministically over a
// fresh task (M2.5 core; replay feeding lands M2.6). It is
// confined to the calling goroutine: Spawn before Run, never
// concurrently, single-use (fresh scheduler per task).
type Scheduler struct {
	now                 time.Time
	changeVersions      map[string]int64
	suppressedChanges   map[string]bool
	queryHandlers       map[string]QueryHandlerFunc
	pendingCancels      map[string]bool
	signalChannels      map[string]*SignalChannel
	updateHandlers      map[string]UpdateHandlerEntry
	sched               *coroutine.Scheduler
	cancelState         *CancelCauseState
	info                ExecutionInfo
	recorded            []RecordedActivity
	recordedTimers      []RecordedTimer
	recordedMarkers     []RecordedMarker
	recordedSignals     []RecordedSignal
	recordedChildren    []RecordedChild
	recordedExternals   []RecordedExternal
	recordedAnnotations []RecordedAnnotation
	recordedIndexed     []RecordedIndexed
	commands            []Command
	timerIndex          int
	markerIndex         int
	markerSeq           int
	activitySeq         int
	childSeq            int
	timerSeq            int
	annotationIndex     int
	indexedIndex        int
	recordedIndex       int
	childIndex          int
	externalIndex       int
}

// RecordedAnnotation is one AnnotationsModified event already
// in delivered history (recorded feeding, section 7.3).
type RecordedAnnotation struct {
	Annotations map[string]string
	EventID     int64
}

// RecordedIndexed is one IndexedAttributesUpserted event
// already in delivered history (recorded feeding, §7.3).
type RecordedIndexed struct {
	Attributes map[string]any
	EventID    int64
}

// NewScheduler constructs a scheduler for one task execution.
func NewScheduler(info ExecutionInfo, now time.Time) *Scheduler {
	return &Scheduler{
		changeVersions:      map[string]int64{},
		cancelState:         NewCancelCauseState(),
		sched:               coroutine.New(),
		info:                info,
		now:                 now,
		recorded:            []RecordedActivity{},
		recordedTimers:      []RecordedTimer{},
		recordedSignals:     []RecordedSignal{},
		recordedChildren:    []RecordedChild{},
		recordedExternals:   []RecordedExternal{},
		signalChannels:      map[string]*SignalChannel{},
		recordedMarkers:     []RecordedMarker{},
		recordedAnnotations: []RecordedAnnotation{},
		recordedIndexed:     []RecordedIndexed{},
		queryHandlers:       map[string]QueryHandlerFunc{},
		updateHandlers:      map[string]UpdateHandlerEntry{},
		commands:            []Command{},
		pendingCancels:      map[string]bool{},
	}
}

// SetRecordedActivities installs the recorded-activity feeding
// list built from delivered history (worker-runtime wiring,
// section 7.3). Defensive copy: later caller mutation cannot
// rewrite the replay record.
func (s *Scheduler) SetRecordedActivities(recorded []RecordedActivity) {
	s.recorded = slices.Clone(recorded)
	if s.recorded == nil {
		s.recorded = []RecordedActivity{}
	}
	s.recordedIndex = 0
}

// Commands returns the commands emitted during the run (fresh
// schedules only; recorded activities emit none).
func (s *Scheduler) Commands() []Command {
	return slices.Clone(s.commands)
}

// UnconsumedActivities reports recorded activities workflow
// code never reached (replay mismatch detection, section 7.3).
func (s *Scheduler) UnconsumedActivities() int {
	return len(s.recorded) - s.recordedIndex
}

// SetRecordedTimers installs the recorded-timer feeding list
// built from delivered history (section 7.3). Defensive copy.
func (s *Scheduler) SetRecordedTimers(recorded []RecordedTimer) {
	s.recordedTimers = slices.Clone(recorded)
	if s.recordedTimers == nil {
		s.recordedTimers = []RecordedTimer{}
	}
	s.timerIndex = 0
}

// UnconsumedSignals reports recorded signals workflow code
// never received (replay position, section 7.10). Channels
// preload eagerly, so buffered-but-unreceived signals still
// count as future events for absent-in-replay detection.
func (s *Scheduler) UnconsumedSignals() int {
	buffered := 0
	for _, ch := range s.signalChannels {
		ch.channel.mu.Lock()
		buffered += len(ch.channel.buffer) - ch.channel.head
		ch.channel.mu.Unlock()
	}
	channneled := map[int64]bool{}
	for _, ch := range s.signalChannels {
		for _, sig := range s.recordedSignals {
			if sig.Name == ch.name {
				channneled[sig.EventID] = true
			}
		}
	}
	remaining := 0
	for _, sig := range s.recordedSignals {
		if !channneled[sig.EventID] {
			remaining++
		}
	}
	return remaining + buffered
}

// SetRecordedSignals installs the recorded-signal feeding
// list built from delivered history (section 7.6). Defensive
// copy.
func (s *Scheduler) SetRecordedSignals(recorded []RecordedSignal) {
	s.recordedSignals = slices.Clone(recorded)
	if s.recordedSignals == nil {
		s.recordedSignals = []RecordedSignal{}
	}
}

// SetRecordedMarkers installs the recorded-marker feeding
// list built from delivered history (section 7.3). Defensive
// copy.
func (s *Scheduler) SetRecordedMarkers(recorded []RecordedMarker) {
	s.recordedMarkers = slices.Clone(recorded)
	if s.recordedMarkers == nil {
		s.recordedMarkers = []RecordedMarker{}
	}
	s.markerIndex = 0
}

// SetRecordedChildren installs the recorded-child feeding list
// built from delivered history (section 7.3). Defensive copy.
func (s *Scheduler) SetRecordedChildren(recorded []RecordedChild) {
	s.recordedChildren = slices.Clone(recorded)
	if s.recordedChildren == nil {
		s.recordedChildren = []RecordedChild{}
	}
	s.childIndex = 0
}

// UnconsumedChildren reports recorded children workflow code
// never reached (replay mismatch detection, section 7.3).
func (s *Scheduler) UnconsumedChildren() int {
	return len(s.recordedChildren) - s.childIndex
}

// SetRecordedExternals installs the recorded-external feeding
// list built from delivered history (section 7.3). Defensive
// copy.
func (s *Scheduler) SetRecordedExternals(recorded []RecordedExternal) {
	s.recordedExternals = slices.Clone(recorded)
	if s.recordedExternals == nil {
		s.recordedExternals = []RecordedExternal{}
	}
	s.externalIndex = 0
}

// UnconsumedExternals reports recorded externals workflow
// code never reached (replay mismatch detection, section 7.3).
func (s *Scheduler) UnconsumedExternals() int {
	return len(s.recordedExternals) - s.externalIndex
}

// NextRecordedMarker consumes the next recorded marker when
// its key matches (positional feeding, section 7.3).
func (s *Scheduler) NextRecordedMarker(key string) (RecordedMarker, bool) {
	if s.markerIndex >= len(s.recordedMarkers) {
		return RecordedMarker{}, false
	}
	rec := s.recordedMarkers[s.markerIndex]
	if rec.Key != key {
		return RecordedMarker{}, false
	}
	s.markerIndex++
	return rec, true
}

// PeekRecordedMarker returns the next recorded marker for
// key without consuming it when it does not match (absent
// returns false).
func (s *Scheduler) PeekRecordedMarker(key string) (RecordedMarker, bool) {
	if s.markerIndex >= len(s.recordedMarkers) {
		return RecordedMarker{}, false
	}
	rec := s.recordedMarkers[s.markerIndex]
	if rec.Key != key {
		return RecordedMarker{}, false
	}
	return rec, true
}

// ConsumeRecordedMarker advances past the next marker when
// it matches key.
func (s *Scheduler) ConsumeRecordedMarker(key string) {
	if s.markerIndex < len(s.recordedMarkers) && s.recordedMarkers[s.markerIndex].Key == key {
		s.markerIndex++
	}
}

// UnconsumedMarkers reports recorded markers workflow code
// never reached (replay mismatch detection, section 7.3).
func (s *Scheduler) UnconsumedMarkers() int {
	return len(s.recordedMarkers) - s.markerIndex
}

// SetRecordedAnnotations installs the recorded-annotation
// feeding list (section 7.3). Defensive copy.
func (s *Scheduler) SetRecordedAnnotations(recorded []RecordedAnnotation) {
	s.recordedAnnotations = slices.Clone(recorded)
	if s.recordedAnnotations == nil {
		s.recordedAnnotations = []RecordedAnnotation{}
	}
	s.annotationIndex = 0
}

// SetRecordedIndexed installs the recorded-indexed feeding
// list (section 7.3). Defensive copy.
func (s *Scheduler) SetRecordedIndexed(recorded []RecordedIndexed) {
	s.recordedIndexed = slices.Clone(recorded)
	if s.recordedIndexed == nil {
		s.recordedIndexed = []RecordedIndexed{}
	}
	s.indexedIndex = 0
}

// UnconsumedAnnotations reports recorded annotation events
// workflow code never reached (section 7.3).
func (s *Scheduler) UnconsumedAnnotations() int {
	return len(s.recordedAnnotations) - s.annotationIndex
}

// UnconsumedIndexed reports recorded indexed events workflow
// code never reached (section 7.3).
func (s *Scheduler) UnconsumedIndexed() int {
	return len(s.recordedIndexed) - s.indexedIndex
}

// UnconsumedTimers reports recorded timers workflow code
// never reached (replay mismatch detection, section 7.3).
func (s *Scheduler) UnconsumedTimers() int {
	return len(s.recordedTimers) - s.timerIndex
}

// Spawn registers the workflow function as the root coroutine.
func (s *Scheduler) Spawn(fn func(Context)) {
	info := s.info
	now := s.now
	cancelState := s.cancelState
	s.sched.Spawn(func(inner coroutine.Scope) {
		fn(&SchedulerScope{
			scope:       inner,
			now:         now,
			info:        info,
			sched:       s,
			cancelState: cancelState,
		})
	})
}

// Run executes until all coroutines finish or ctx ends. A
// coroutine panic returns as an error (section 7.2.6) and aborts
// the task; it never crashes the worker process.
func (s *Scheduler) Run(ctx context.Context) error {
	if ctx == nil {
		return ErrNoScheduler
	}
	if err := s.sched.Run(ctx); err != nil {
		return fmt.Errorf("workflow: scheduler run: %w", err)
	}
	return nil
}

// RunToBoundary executes until all coroutines finish, ctx ends,
// or every remaining coroutine is parked on a result only a
// later task can deliver (task boundary, section 7.2). The
// worker uses it for live tasks and replay: parked-at-boundary
// workflow code is abandoned mid-flight, never returned.
func (s *Scheduler) RunToBoundary(ctx context.Context) error {
	if ctx == nil {
		return ErrNoScheduler
	}
	if err := s.sched.RunToBoundary(ctx); err != nil {
		return fmt.Errorf("workflow: scheduler run to boundary: %w", err)
	}
	return nil
}

// BoundaryReached reports whether the last run stopped at a
// task boundary (see RunToBoundary).
func (s *Scheduler) BoundaryReached() bool { return s.sched.BoundaryReached() }

// Wake resumes a parked coroutine by ID (runtime wakes: future
// resolution, channel delivery, timer fire).
func (s *Scheduler) Wake(id int) { s.sched.Wake(id) }
