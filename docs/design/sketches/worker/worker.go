// Package worker is the Chronos worker API sketch (section 9.3/9.7).
package worker

import (
	"chronos/design/sketches/client"
	"context"
	"errors"
	"fmt"
	"os"
	"time"

	"go.uber.org/zap"
)

// PollerBehavior selects how pollers are sized.
type PollerBehavior int

const (
	// PollerBehaviorFixed uses the Max*Pollers options.
	PollerBehaviorFixed PollerBehavior = iota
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

// Options configures a Worker. Zero semantics are per field.
type Options struct {
	Identity                               string
	Logger                                 *zap.Logger
	WorkerStopTimeout                      time.Duration
	MaxConcurrentWorkflowTaskExecutionSize int
	MaxConcurrentActivityExecutionSize     int
	WorkflowTaskPollerBehavior             PollerBehavior
	ActivityTaskPollerBehavior             PollerBehavior
	BridgeTaskPollerBehavior               PollerBehavior
	MaxWorkflowPollers                     int
	MaxActivityPollers                     int
	SessionMode                            SessionMode // nil means no session mode
	Release                                ReleaseOptions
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
	return &Worker{client: c, taskQueue: taskQueue, opts: opts, stop: make(chan struct{})}, nil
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
func (w *Worker) RegisterBridge(handler any) error { return nil }

// Run polls and executes tasks until ctx ends or Stop is called.
func (w *Worker) Run(ctx context.Context) error { return ctx.Err() }

// Stop gracefully stops the worker, bounded by WorkerStopTimeout.
// It is idempotent and safe to call concurrently with Run.
func (w *Worker) Stop() {}

// InterruptChannel returns a channel closed on OS interrupt signals.
func (w *Worker) InterruptChannel() <-chan os.Signal { return nil }

// Info returns a consistent slot-usage snapshot.
func (w *Worker) Info() Info { return Info{} }
