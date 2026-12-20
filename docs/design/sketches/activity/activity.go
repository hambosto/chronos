// Package activity is the activity API sketch (section 9.3).
package activity

import (
	"context"
	"errors"

	"go.uber.org/zap"
)

// ErrCompletionPending is returned to complete an activity asynchronously.
var ErrCompletionPending = errors.New("activity completion pending")

// ErrPaused is reported via context.Cause after an operator pause.
var ErrPaused = errors.New("activity paused")

// ErrReset is reported via context.Cause after an operator reset.
var ErrReset = errors.New("activity reset")

// AttemptInfo describes the running activity attempt. It is named
// differently from the Info accessor function in this package.
type AttemptInfo struct {
	ActivityID   string
	ActivityType string
	Attempt      int
}

// RecordHeartbeat durably records heartbeat details for this attempt.
func RecordHeartbeat(ctx context.Context, details ...any) error { return nil }

// HasHeartbeatDetails reports whether details were recorded.
func HasHeartbeatDetails(ctx context.Context) bool { return false }

// HeartbeatDetails returns the last recorded heartbeat details.
func HeartbeatDetails(ctx context.Context) []any { return nil }

// Info returns the current activity info.
func Info(ctx context.Context) AttemptInfo { return AttemptInfo{} }

// ShutdownChannel is closed when the worker is shutting down.
func ShutdownChannel(ctx context.Context) <-chan struct{} { return nil }

// Logger returns the activity logger.
func Logger(ctx context.Context) *zap.Logger { return zap.NewNop() }
