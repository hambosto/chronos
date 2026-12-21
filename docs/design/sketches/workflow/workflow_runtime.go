package workflow

import (
	"time"

	"go.uber.org/zap"
)

// Go launches a deterministic coroutine on the workflow scheduler.
func Go(ctx Context, fn func(Context)) {}

// Now returns deterministic workflow time.
func Now(ctx Context) time.Time { return time.Time{} }

// Logger returns the workflow logger.
func Logger(ctx Context) *zap.Logger { return zap.NewNop() }

// ExecutionInfo describes the running workflow execution. It is
// named differently from the Info accessor function in this package.
type ExecutionInfo struct {
	WorkflowID          string
	RunID               string
	IsRolloverSuggested bool
}

// Info returns the current workflow info.
func Info(ctx Context) ExecutionInfo { return ExecutionInfo{} }
