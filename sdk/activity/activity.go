// Package activity is the activity-function authoring surface
// (section 9.3): info about the running attempt and the
// async-completion sentinel. Heartbeat accessors land with
// M3.4 (A03); pause/reset causes land with A08/A09 (M13a).
package activity

import (
	"context"
	"errors"
)

// ErrCompletionPending is returned by an activity to signal the
// worker must not complete/fail the attempt now: an external
// process finishes it later by task token (section 7.4, A04).
var ErrCompletionPending = errors.New("activity: completion pending")

// AttemptInfo describes the running activity attempt. It is
// named differently from the Info accessor function in this
// package (section 9.2).
type AttemptInfo struct {
	// ActivityID is the workflow-scoped activity ID.
	ActivityID string
	// ActivityType is the registered activity name.
	ActivityType string
	// Attempt is the 1-based attempt number.
	Attempt int32
	// WorkflowID is the owning workflow.
	WorkflowID string
	// RunID is the owning run.
	RunID string
	// ScheduledEventID is the activity's scheduled event.
	ScheduledEventID int64
	// StartedEventID is the dispatch's started event (0 while
	// a retry policy defers ActivityStarted to the terminal).
	StartedEventID int64
}

// InfoContextKey is the context key for the running attempt
// info (exported empty-struct key per section 18.2 precedent).
type InfoContextKey struct{}

// WithInfo binds attempt info to ctx (worker-runtime wiring;
// activity code reads it through Info).
func WithInfo(ctx context.Context, info AttemptInfo) context.Context {
	return context.WithValue(ctx, InfoContextKey{}, info)
}

// Info returns the current activity info, or the zero value
// outside an activity context.
func Info(ctx context.Context) AttemptInfo {
	if ctx == nil {
		return AttemptInfo{}
	}
	info, ok := ctx.Value(InfoContextKey{}).(AttemptInfo)
	if !ok {
		return AttemptInfo{}
	}
	return info
}
