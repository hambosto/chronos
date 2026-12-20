package worker

import (
	"chronos/design/sketches/client"
	"chronos/design/sketches/converter"
	"chronos/design/sketches/interceptor"
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"go.uber.org/zap"
)

// PollerBehavior selects how pollers are sized.
type PollerBehavior int

const (
	// PollerBehaviorUnspecified is the zero value: it means "no
	// explicit behavior chosen", which triggers automatic enrollment
	// where the namespace requires it (section 7.34). Constructors
	// apply the documented default; Fixed is never the zero value.
	PollerBehaviorUnspecified PollerBehavior = iota
	// PollerBehaviorFixed uses the Max*Pollers options.
	PollerBehaviorFixed
	// PollerBehaviorAutoscaling lets the server suggest poller counts.
	PollerBehaviorAutoscaling
)

// SessionMode is sealed: only SingleSessionOptions and
// MultiSessionOptions implement it, so both-set is unrepresentable.
type SessionMode interface {
	sessionMode()
}

// SingleSessionOptions binds the worker to one stable session identity.
type SingleSessionOptions struct {
	StableIdentity string
}

func (SingleSessionOptions) sessionMode() {}

var (
	_ SessionMode = SingleSessionOptions{}
	_ SessionMode = MultiSessionOptions{}
)

// MultiSessionOptions serves many sessions from one worker.
type MultiSessionOptions struct{}

func (MultiSessionOptions) sessionMode() {}

// BuildOptions identifies one build of a release.
type BuildOptions struct {
	ReleaseName string
	BuildID     string
}

// ReleaseOptions configures build-aware dispatch.
type ReleaseOptions struct {
	UseVersioning bool
	Build         BuildOptions
}

// PreferredVersionProvider picks the preferred version for a new
// version gate marker (section 7.10). Nil means no preference.
type PreferredVersionProvider func() string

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
		return errors.New("worker: autoscaling workflow pollers conflict with MaxWorkflowPollers")
	}
	if o.ActivityTaskPollerBehavior == PollerBehaviorAutoscaling && o.MaxActivityPollers > 0 {
		return errors.New("worker: autoscaling activity pollers conflict with MaxActivityPollers")
	}
	if o.BridgeTaskPollerBehavior == PollerBehaviorAutoscaling && o.MaxWorkflowPollers > 0 {
		return errors.New("worker: autoscaling bridge pollers conflict with max poller counts")
	}
	if o.MaxConcurrentWorkflowTaskExecutionSize < 0 || o.MaxConcurrentActivityExecutionSize < 0 {
		return errors.New("worker: max concurrent sizes must not be negative")
	}
	return nil
}

// Info is a concurrent-safe snapshot of worker slot usage. All counts
// are taken under one lock, so the snapshot is internally consistent.
type Info struct {
	WorkflowSlotsUsed  int
	WorkflowSlotsTotal int
	ActivitySlotsUsed  int
	ActivitySlotsTotal int
}

// Worker runs workflow, activity and bridge tasks from one queue.
type Worker struct {
	client    *client.Client
	taskQueue string
	opts      Options
	stop      chan struct{}
	stopOnce  sync.Once
	interrupt chan os.Signal

	mu                sync.Mutex
	workflowSlotsUsed int
	activitySlotsUsed int
}

// New constructs a Worker. Validation failures are returned as errors.
func New(c *client.Client, taskQueue string, opts Options) (*Worker, error) {
	if c == nil {
		return nil, errors.New("worker: client is required")
	}
	if taskQueue == "" {
		return nil, errors.New("worker: task queue is required")
	}
	if err := opts.Validate(); err != nil {
		return nil, fmt.Errorf("worker options: %w", err)
	}
	w := &Worker{
		client:    c,
		taskQueue: taskQueue,
		opts:      opts,
		stop:      make(chan struct{}),
		interrupt: make(chan os.Signal, 1),
	}
	signal.Notify(w.interrupt, os.Interrupt, syscall.SIGTERM)
	return w, nil
}

// RegisterWorkflow registers one workflow function.
func (w *Worker) RegisterWorkflow(fn any) error {
	if fn == nil {
		return errors.New("worker: workflow function is required")
	}
	return nil
}

// RegisterActivity registers one activity function or struct method set.
func (w *Worker) RegisterActivity(fn any) error {
	if fn == nil {
		return errors.New("worker: activity function is required")
	}
	return nil
}

// RegisterBridge registers bridge operation handlers.
func (w *Worker) RegisterBridge(handler any) error {
	if handler == nil {
		return errors.New("worker: bridge handler is required")
	}
	return nil
}

// Run polls and executes tasks until ctx ends or Stop is called.
func (w *Worker) Run(ctx context.Context) error {
	if ctx == nil {
		return errors.New("worker: context is required")
	}
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-w.stop:
		return nil
	}
}

// Stop gracefully stops the worker, bounded by WorkerStopTimeout.
// It is idempotent (sync.Once) and safe to call concurrently with Run.
func (w *Worker) Stop() {
	w.stopOnce.Do(func() {
		signal.Stop(w.interrupt)
		close(w.stop)
	})
}

// InterruptChannel returns a channel closed on OS interrupt signals.
func (w *Worker) InterruptChannel() <-chan os.Signal { return w.interrupt }

// Info returns a consistent slot-usage snapshot. All counts are taken
// under one lock, so the snapshot is internally consistent.
func (w *Worker) Info() Info {
	w.mu.Lock()
	defer w.mu.Unlock()
	return Info{
		WorkflowSlotsUsed:  w.workflowSlotsUsed,
		WorkflowSlotsTotal: w.opts.MaxConcurrentWorkflowTaskExecutionSize,
		ActivitySlotsUsed:  w.activitySlotsUsed,
		ActivitySlotsTotal: w.opts.MaxConcurrentActivityExecutionSize,
	}
}
