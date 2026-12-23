package workflow

import (
	"context"
	"errors"
	"time"

	"github.com/hambosto/chronos/sdk/internal/coroutine"
)

// ErrNoScheduler reports a primitive used outside a scheduled
// execution (no dispatcher owns the coroutine).
var ErrNoScheduler = errors.New("workflow: no scheduler")

// schedulerScope adapts a coroutine.Scope to the workflow Context
// surface (section 9.7). Workflow code never sees coroutine types.
type schedulerScope struct {
	scope coroutine.Scope
	now   time.Time
	info  ExecutionInfo
}

// Done returns the teardown channel.
func (s *schedulerScope) Done() <-chan struct{} { return s.scope.Done() }

// Err returns the teardown cause.
func (s *schedulerScope) Err() error { return s.scope.Err() }

// Deadline returns no deadline (timer deadlines are scheduler
// events, M4.1).
func (s *schedulerScope) Deadline() (time.Time, bool) { return time.Time{}, false }

// Value returns nil (scheduler values land with replay, M2.6).
func (s *schedulerScope) Value(key any) any { return nil }

// Now returns the execution's deterministic time.
func (s *schedulerScope) Now() time.Time { return s.now }

// scopeOf extracts the dispatcher scope from a workflow context.
func scopeOf(ctx Context) (*schedulerScope, bool) {
	scope, ok := ctx.(*schedulerScope)
	return scope, ok
}

// Go launches a deterministic coroutine on the workflow scheduler.
func Go(ctx Context, fn func(Context)) {
	scope, ok := scopeOf(ctx)
	if !ok || scope.scope == nil {
		return
	}
	parent := scope
	scope.scope.Spawn(func(inner coroutine.Scope) {
		fn(&schedulerScope{scope: inner, now: parent.now, info: parent.info})
	})
}

// Now returns deterministic workflow time (event timestamps).
func Now(ctx Context) time.Time {
	if scope, ok := scopeOf(ctx); ok {
		return scope.now
	}
	return time.Time{}
}

// GetInfo returns the current workflow info.
func GetInfo(ctx Context) ExecutionInfo {
	if scope, ok := scopeOf(ctx); ok {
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
	if scope, ok := scopeOf(ctx); ok && scope.scope != nil {
		scope.scope.Yield()
	}
}

// Sleep parks the current coroutine until a timer wake (timer
// rows land M4.1; M2.5 proves park mechanics with wakes).
func Sleep(ctx Context, d time.Duration) {
	if scope, ok := scopeOf(ctx); ok && scope.scope != nil {
		if err := scope.scope.Park(); err != nil {
			panic(err)
		}
		_ = d
	}
}

// Scheduler runs one workflow function deterministically over a
// fresh task (M2.5 core; replay feeding lands M2.6).
type Scheduler struct {
	sched *coroutine.Scheduler
	info  ExecutionInfo
	now   time.Time
}

// NewScheduler constructs a scheduler for one task execution.
func NewScheduler(info ExecutionInfo, now time.Time) *Scheduler {
	return &Scheduler{sched: coroutine.New(), info: info, now: now}
}

// CoroutineScheduler returns the underlying dispatcher (wakes for
// futures/channels/timers land here via the runtime, M2.6).
func (s *Scheduler) CoroutineScheduler() *coroutine.Scheduler { return s.sched }

// Spawn registers the workflow function as the root coroutine.
func (s *Scheduler) Spawn(fn func(Context)) {
	info := s.info
	now := s.now
	s.sched.Spawn(func(inner coroutine.Scope) {
		fn(&schedulerScope{scope: inner, now: now, info: info})
	})
}

// Run executes until all coroutines finish or ctx ends. A
// coroutine panic returns as an error (section 7.2.6) and aborts
// the task; it never crashes the worker process.
func (s *Scheduler) Run(ctx context.Context) error {
	if ctx == nil {
		return ErrNoScheduler
	}
	return s.sched.Run(ctx)
}

// Wake resumes a parked coroutine by ID (runtime wakes: future
// resolution, channel delivery, timer fire).
func (s *Scheduler) Wake(id int) { s.sched.Wake(id) }
