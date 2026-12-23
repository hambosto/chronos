// Package worker is the Chronos worker API sketch (section 9.3/9.7).
//
// Files (section 18.1): worker.go (sentinels at top, Worker, New, Info snapshot), worker_options.go (validation sentinels at top, Options, Validate, PollerBehavior, SessionMode, BuildOptions/ReleaseOptions/PreferredVersionProvider), worker_register.go (registration sentinels at top, Register*), worker_run.go (ErrContextRequired at top, Run, Stop, InterruptChannel).
package worker

import (
	"context"
	"errors"
	"fmt"
	"os"
	"sync"

	"chronos/design/sketches/client"
	"chronos/design/sketches/workflow"
	"go.uber.org/zap"
)

// ErrClientRequired reports a missing client.
var ErrClientRequired = errors.New("worker: client is required")

// ErrTaskQueueRequired reports a missing task queue.
var ErrTaskQueueRequired = errors.New("worker: task queue is required")

// ErrWorkflowFunctionRequired reports a missing workflow function.
var ErrWorkflowFunctionRequired = errors.New("worker: workflow function is required")

// ErrWorkflowNotRegistered reports a task for an unregistered type.
var ErrWorkflowNotRegistered = errors.New("worker: workflow not registered")

// ErrDuplicateWorkflow reports registering one name twice.
var ErrDuplicateWorkflow = errors.New("worker: workflow already registered")

// WorkflowFunc is one registered workflow function shape (M2.4
// core: context plus decoded input, output converts to the
// CompleteWorkflow result).
type WorkflowFunc func(workflow.Context, any) (any, error)

// Worker polls and executes workflow tasks from one queue. It
// is safe for concurrent use: registration and Stop may race
// with Run; execution itself is single-goroutine (the Run loop).
type Worker struct {
	client    *client.Client
	taskQueue string
	opts      Options
	logger    *zap.Logger

	mu        sync.Mutex
	workflows map[string]WorkflowFunc
	cancel    context.CancelFunc

	stop      chan struct{}
	stopOnce  sync.Once
	interrupt chan os.Signal
}

// New constructs a Worker. Validation failures return errors.
func New(c *client.Client, taskQueue string, opts Options) (*Worker, error) {
	if c == nil {
		return nil, ErrClientRequired
	}
	if taskQueue == "" {
		return nil, ErrTaskQueueRequired
	}
	if err := opts.Validate(); err != nil {
		return nil, fmt.Errorf("worker options: %w", err)
	}
	logger := opts.Logger
	if logger == nil {
		logger = zap.NewNop()
	}
	w := &Worker{
		client:    c,
		taskQueue: taskQueue,
		opts:      opts,
		logger:    logger,
		workflows: map[string]WorkflowFunc{},
		stop:      make(chan struct{}),
		interrupt: make(chan os.Signal, 1),
	}
	// Signal subscription is registered in Run, not here: a
	// constructed-but-never-run Worker must not swallow signals.
	return w, nil
}

// RegisterWorkflow registers fn under name. A nil fn or a
// duplicate name is an error.
func (w *Worker) RegisterWorkflow(name string, fn WorkflowFunc) error {
	if fn == nil || name == "" {
		return ErrWorkflowFunctionRequired
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if _, exists := w.workflows[name]; exists {
		return fmt.Errorf("worker: %s: %w", name, ErrDuplicateWorkflow)
	}
	w.workflows[name] = fn
	return nil
}

// TaskQueue returns the worker's queue.
func (w *Worker) TaskQueue() string { return w.taskQueue }

// Identity returns the poll identity (options win, then client).
func (w *Worker) Identity() string {
	if w.opts.Identity != "" {
		return w.opts.Identity
	}
	if id := w.client.Identity(); id != "" {
		return id
	}
	return "worker"
}

// WorkflowFuncFor resolves a registered function by type name.
func (w *Worker) WorkflowFuncFor(name string) (WorkflowFunc, bool) {
	w.mu.Lock()
	defer w.mu.Unlock()
	fn, ok := w.workflows[name]
	return fn, ok
}
