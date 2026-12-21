package worker

import (
	"chronos/design/sketches/client"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"sync"
	"syscall"
)

// ErrClientRequired reports a missing client.
var ErrClientRequired = errors.New("worker: client is required")

// ErrTaskQueueRequired reports a missing task queue.
var ErrTaskQueueRequired = errors.New("worker: task queue is required")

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
		return nil, ErrClientRequired
	}
	if taskQueue == "" {
		return nil, ErrTaskQueueRequired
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
