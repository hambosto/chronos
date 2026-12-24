// Package activity is the activity API sketch (section 9.3).
//
// Files (section 18.1): activity.go (sentinels at top, AttemptInfo, Info, heartbeat accessors, ShutdownChannel, Logger) — one topic file.
package activity

import (
	"context"
	"errors"

	"go.uber.org/zap"
)

// ErrCompletionPending is returned to complete an activity asynchronously.
var ErrCompletionPending = errors.New("activity: completion pending")

// ErrPaused is reported via context.Cause after an operator pause.
var ErrPaused = errors.New("activity: paused")

// ErrReset is reported via context.Cause after an operator reset.
var ErrReset = errors.New("activity: reset")

// AttemptInfo describes the running activity attempt. It is named
// differently from the Info accessor function in this package.
type AttemptInfo struct {
	ActivityID       string
	ActivityType     string
	Attempt          int32
	WorkflowID       string
	RunID            string
	ScheduledEventID int64
	StartedEventID   int64
}

// Info returns the current activity info.
func Info(ctx context.Context) AttemptInfo { return AttemptInfo{} }

// ShutdownChannel is closed when the worker is shutting down.
func ShutdownChannel(ctx context.Context) <-chan struct{} { return nil }

// Logger returns the activity logger.
func Logger(ctx context.Context) *zap.Logger { return zap.NewNop() }
