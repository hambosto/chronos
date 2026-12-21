package worker

import (
	"chronos/design/sketches/converter"
	"chronos/design/sketches/interceptor"
	"errors"
	"time"

	"go.uber.org/zap"
)

// ErrAutoscalingConflict reports autoscaling combined with fixed poller counts.
var ErrAutoscalingConflict = errors.New("worker: autoscaling pollers conflict with fixed poller counts")

// ErrNegativeSizes reports negative max concurrent sizes.
var ErrNegativeSizes = errors.New("worker: max concurrent sizes must not be negative")

// Options configures a Worker. Zero semantics are per field.
type Options struct {
	Identity                               string
	Logger                                 *zap.Logger                     // nil means zap.NewNop()
	WorkerStopTimeout                      time.Duration                   // 0 means the documented default bound
	MaxConcurrentWorkflowTaskExecutionSize int                             // 0 means the documented default
	MaxConcurrentActivityExecutionSize     int                             // 0 means the documented default
	WorkflowCacheSize                      int                             // 0 means the documented default
	AffinityScheduleToStartTimeout         time.Duration                   // 0 means the documented default
	ActivitiesPerSecondLimit               int                             // 0 means unlimited
	MaxConcurrentSessions                  int                             // 0 means unlimited host sessions
	Interceptors                           []interceptor.WorkerInterceptor // nil means no worker interceptors
	PayloadConverter                       converter.PayloadConverter      // nil means the default converter
	PreferredVersionProvider               PreferredVersionProvider        // nil means no preference
	WorkflowTaskPollerBehavior             PollerBehavior                  // Unspecified means auto-enroll where required
	ActivityTaskPollerBehavior             PollerBehavior                  // Unspecified means auto-enroll where required
	BridgeTaskPollerBehavior               PollerBehavior                  // Unspecified means auto-enroll where required
	MaxWorkflowPollers                     int                             // 0 means the documented default
	MaxActivityPollers                     int                             // 0 means the documented default
	SessionMode                            SessionMode                     // nil means no session mode
	Release                                ReleaseOptions
	// Eager activities (section 7.14): reservations default 3 and must
	// be positive; concurrent size 0 means unlimited (explicit parity
	// semantics, Appendix B).
	MaxEagerActivityReservationsPerWorkflowTask int
	DisableEagerActivities                      bool
	MaxConcurrentEagerActivityExecutionSize     int
}

// Validate reports invalid option combinations. Conflicts are errors,
// never panics (G-004).
func (o Options) Validate() error {
	if o.WorkflowTaskPollerBehavior == PollerBehaviorAutoscaling && o.MaxWorkflowPollers > 0 {
		return ErrAutoscalingConflict
	}
	if o.ActivityTaskPollerBehavior == PollerBehaviorAutoscaling && o.MaxActivityPollers > 0 {
		return ErrAutoscalingConflict
	}
	if o.BridgeTaskPollerBehavior == PollerBehaviorAutoscaling && o.MaxWorkflowPollers > 0 {
		return ErrAutoscalingConflict
	}
	if o.MaxConcurrentWorkflowTaskExecutionSize < 0 || o.MaxConcurrentActivityExecutionSize < 0 {
		return ErrNegativeSizes
	}
	return nil
}
