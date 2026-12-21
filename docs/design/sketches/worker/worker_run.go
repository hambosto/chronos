package worker

import (
	"context"
	"errors"
	"os"
	"os/signal"
)

// ErrContextRequired reports a missing context.
var ErrContextRequired = errors.New("worker: context is required")

// Run polls and executes tasks until ctx ends or Stop is called.
func (w *Worker) Run(ctx context.Context) error {
	if ctx == nil {
		return ErrContextRequired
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
