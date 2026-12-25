// Package activity is the activity-function authoring surface
// (section 9.3): info about the running attempt, heartbeats
// with resume, and the async-completion sentinel.
package activity

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"time"

	"go.uber.org/zap"
)

// ErrCompletionPending is returned by an activity to signal the
// worker must not complete/fail the attempt now: an external
// process finishes it later by task token (section 7.4, A04).
var ErrCompletionPending = errors.New("activity: completion pending")

// ErrCanceled is the context cause when the server reports
// cancellation on a heartbeat (section 7.4, A05).
var ErrCanceled = errors.New("activity: canceled")

// ErrPaused is reported via context.Cause after an operator
// pause (section 7.15; producer lands with A08).
var ErrPaused = errors.New("activity: paused")

// ErrActivityNotRunning reports an activity accessor used
// outside a running activity context.
var ErrActivityNotRunning = errors.New("activity: not in an activity context")

// AttemptInfo describes the running activity attempt. It is
// named differently from the Info accessor function in this
// package (section 9.2).
type AttemptInfo struct {
	ActivityID       string
	ActivityType     string
	WorkflowID       string
	RunID            string
	HeartbeatDetails []byte
	ScheduledEventID int64
	StartedEventID   int64
	HeartbeatTimeout time.Duration
	Attempt          int32
}

// HeartbeatFunc is the worker-wired heartbeat transport: it
// sends details by task token and returns the server flags.
type HeartbeatFunc func(details []byte) (cancelRequested, paused bool, err error)

// Context is the running-attempt context handed to activity
// functions (section 9.3): it wraps the execution context
// with attempt info, heartbeat plumbing, and cancellation
// causes. A nil heartbeat func means heartbeats are not
// available (RecordHeartbeat reports ErrActivityNotRunning).
type Context struct {
	lastSent        time.Time
	ctx             context.Context
	heartbeat       HeartbeatFunc
	logger          *zap.Logger
	cancel          context.CancelCauseFunc
	resumeDetails   []byte
	info            AttemptInfo
	mu              sync.Mutex
	cancelRequested atomic.Bool
	paused          atomic.Bool
	sent            bool
}

// NewContext binds attempt info and heartbeat plumbing to ctx
// (worker-runtime wiring). The returned context is canceled
// with ErrCanceled/ErrPaused when a heartbeat reports those
// flags (context.Cause exposes the sentinel, section 9.3).
func NewContext(ctx context.Context, info *AttemptInfo, heartbeat HeartbeatFunc, logger *zap.Logger) *Context {
	if logger == nil {
		logger = zap.NewNop()
	}
	derived, cancel := context.WithCancelCause(ctx)
	return &Context{
		ctx:           derived,
		info:          *info,
		heartbeat:     heartbeat,
		logger:        logger,
		resumeDetails: info.HeartbeatDetails,
		cancel:        cancel,
	}
}

// Deadline delegates to the wrapped context.
func (c *Context) Deadline() (time.Time, bool) { return c.ctx.Deadline() }

// Done delegates to the wrapped context.
func (c *Context) Done() <-chan struct{} { return c.ctx.Done() }

// Err delegates to the wrapped context.
func (c *Context) Err() error { return c.ctx.Err() } //nolint:wrapcheck // context delegation: the wrapped Err() is the contract value callers errors.Is against; wrapping would break identity

// Value delegates to the wrapped context.
func (c *Context) Value(key any) any { return c.ctx.Value(key) }

// Info returns the current activity info, or the zero value
// outside an activity context.
func Info(ctx context.Context) AttemptInfo {
	act, ok := ctx.(*Context)
	if !ok {
		return AttemptInfo{}
	}
	return act.info
}

// Logger returns the activity logger (worker logger outside
// an activity context).
func Logger(ctx context.Context) *zap.Logger {
	act, ok := ctx.(*Context)
	if !ok {
		return zap.NewNop()
	}
	return act.logger
}
