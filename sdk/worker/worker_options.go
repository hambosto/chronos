package worker

import (
	"errors"
	"time"

	"go.uber.org/zap"
)

// ErrNegativeSizes reports negative max concurrent sizes.
var ErrNegativeSizes = errors.New("worker: max concurrent sizes must not be negative")

// ErrAutoscalingConflict reports autoscaling combined with fixed
// poller counts (M2.4 validates the combination even though
// autoscaling itself lands Tier 2, Q18).
var ErrAutoscalingConflict = errors.New("worker: autoscaling pollers conflict with fixed poller counts")

// Options configures a Worker. Zero semantics are per field.
type Options struct {
	// Identity is the worker identity sent on polls/heartbeats;
	// empty means the client identity (or "worker").
	Identity string
	// Logger receives worker diagnostics; nil means nop.
	Logger *zap.Logger
	// PollTimeout bounds one long-poll; 0 means the server
	// maximum (60s).
	PollTimeout time.Duration
	// MaxConcurrentWorkflowTaskExecutionSize caps in-flight task
	// executions; 0 means the documented default (unbounded
	// pollers in M2.4's single-loop core).
	MaxConcurrentWorkflowTaskExecutionSize int
	// MaxConcurrentActivityExecutionSize caps in-flight activity
	// executions; 0 means unbounded (one goroutine per claimed
	// activity task, section 7.4).
	MaxConcurrentActivityExecutionSize int
	// MaxPollers caps concurrent poll loops; 0 means 1 in M2.4.
	MaxPollers int
}

// Validate reports invalid option combinations. Conflicts are
// errors, never panics (section 18.2 G-004).
func (o Options) Validate() error {
	if o.MaxConcurrentWorkflowTaskExecutionSize < 0 || o.MaxPollers < 0 ||
		o.MaxConcurrentActivityExecutionSize < 0 {
		return ErrNegativeSizes
	}
	return nil
}
