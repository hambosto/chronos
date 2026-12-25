// Package worker runs workflow tasks from one queue (section
// 17.1): RegisterWorkflow binds functions by name, Run long-polls
// and executes fresh tasks, Stop drains gracefully. The
// deterministic scheduler (M2.5) replaces fresh execution with
// replay; the poll/complete loop here is the honest M2.4 core
// (each task runs its registered function once, input decoded
// from the started history).
package worker

import (
	"context"
	"errors"
	"fmt"
	"os"
	"sync"

	"go.uber.org/zap"

	"github.com/hambosto/chronos/sdk/client"
	"github.com/hambosto/chronos/sdk/workflow"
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

// ErrActivityFunctionRequired reports a missing activity function.
var ErrActivityFunctionRequired = errors.New("worker: activity function is required")

// ErrDuplicateActivity reports registering one activity name twice.
var ErrDuplicateActivity = errors.New("worker: activity already registered")

// ErrActivityNotRegistered reports an activity task for an
// unregistered type.
var ErrActivityNotRegistered = errors.New("worker: activity not registered")

// ErrConverterLacksFailureSupport reports a payload converter
// without failure encoding, needed to fail a task or query.
var ErrConverterLacksFailureSupport = errors.New("worker: converter lacks failure support")

// ErrQueryHandlerNotRegistered reports a query delivery with
// no registered query handler; the query type rides wrapped (%q).
var ErrQueryHandlerNotRegistered = errors.New("worker: no query handler registered")

// ErrUpdateHandlerNotRegistered reports an update delivery with
// no registered update handler; the update name rides wrapped (%q).
var ErrUpdateHandlerNotRegistered = errors.New("worker: no update handler registered")

// ErrQueryHandlerPanicked converts a panicking query handler
// into a query failure; the recovered value rides wrapped (%v).
var ErrQueryHandlerPanicked = errors.New("worker: query handler panicked")

// WorkflowFunc is one registered workflow function shape (M2.4
// core: context plus decoded input, output converts to the
// CompleteWorkflow result).
type WorkflowFunc func(workflow.Context, any) (any, error)

// ActivityFunc is one registered activity function shape
// (section 9.3): context plus decoded input, output converts
// to the activity result payload.
type ActivityFunc func(context.Context, any) (any, error)

// Worker polls and executes workflow tasks from one queue. It
// is safe for concurrent use: registration and Stop may race
// with Run; execution itself is single-goroutine (the Run loop).
type Worker struct {
	client     *client.Client
	logger     *zap.Logger
	workflows  map[string]WorkflowFunc
	activities map[string]ActivityFunc
	cancel     context.CancelFunc
	stop       chan struct{}
	interrupt  chan os.Signal
	taskQueue  string
	opts       Options
	stopOnce   sync.Once
	mu         sync.Mutex
}

// New constructs a Worker. Validation failures return errors.
func New(chronosClient *client.Client, taskQueue string, opts Options) (*Worker, error) {
	if chronosClient == nil {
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
	worker := &Worker{
		client:            chronosClient,
		taskQueue:  taskQueue,
		opts:       opts,
		logger:     logger,
		workflows:  map[string]WorkflowFunc{},
		activities: map[string]ActivityFunc{},
		stop:       make(chan struct{}),
		interrupt:  make(chan os.Signal, 1),
	}
	// Signal subscription is registered in Run, not here: a
	// constructed-but-never-run Worker must not swallow signals.
	return worker, nil
}

// RegisterWorkflow registers fn under name. A nil fn or a
// duplicate name is an error.
func (w *Worker) RegisterWorkflow(name string, workflowFunc WorkflowFunc) error {
	if workflowFunc == nil || name == "" {
		return ErrWorkflowFunctionRequired
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if _, exists := w.workflows[name]; exists {
		return fmt.Errorf("worker: %s: %w", name, ErrDuplicateWorkflow)
	}
	w.workflows[name] = workflowFunc
	return nil
}

// RegisterActivity registers fn under name. A nil fn or a
// duplicate name is an error. Activities registered before
// Run get an activity poll loop; register before Run.
func (w *Worker) RegisterActivity(name string, activityFunc ActivityFunc) error {
	if activityFunc == nil || name == "" {
		return ErrActivityFunctionRequired
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if _, exists := w.activities[name]; exists {
		return fmt.Errorf("worker: %s: %w", name, ErrDuplicateActivity)
	}
	w.activities[name] = activityFunc
	return nil
}

// ActivityFuncFor resolves a registered activity function by
// type name.
func (w *Worker) ActivityFuncFor(name string) (ActivityFunc, bool) {
	w.mu.Lock()
	defer w.mu.Unlock()
	fn, ok := w.activities[name]
	return fn, ok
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
