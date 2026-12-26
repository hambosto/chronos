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
	Logger                                 *zap.Logger
	Identity                               string
	PollTimeout                            time.Duration
	MaxConcurrentWorkflowTaskExecutionSize int
	MaxConcurrentActivityExecutionSize     int
	MaxPollers                             int
	// Autoscaling requests server-driven poller scaling
	// decisions (Q18, Tier 2). Combined with MaxPollers it is
	// a conflict (ErrAutoscalingConflict).
	Autoscaling bool
}

// Validate reports invalid option combinations. Conflicts are
// errors, never panics (section 18.2 G-004).
func (o Options) Validate() error {
	if o.MaxConcurrentWorkflowTaskExecutionSize < 0 || o.MaxPollers < 0 ||
		o.MaxConcurrentActivityExecutionSize < 0 {
		return ErrNegativeSizes
	}
	if o.Autoscaling && o.MaxPollers > 0 {
		return ErrAutoscalingConflict
	}
	return nil
}
