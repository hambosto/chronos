package activity

import (
	"context"

	"go.uber.org/zap"
)

// AttemptInfo describes the running activity attempt. It is named
// differently from the Info accessor function in this package.
type AttemptInfo struct {
	ActivityID   string
	ActivityType string
	Attempt      int
}

// Info returns the current activity info.
func Info(ctx context.Context) AttemptInfo { return AttemptInfo{} }

// ShutdownChannel is closed when the worker is shutting down.
func ShutdownChannel(ctx context.Context) <-chan struct{} { return nil }

// Logger returns the activity logger.
func Logger(ctx context.Context) *zap.Logger { return zap.NewNop() }
