package worker

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"go.uber.org/zap"
)

// ErrContextRequired reports a missing context.
var ErrContextRequired = errors.New("worker: context is required")

// Run polls empty-or-delivered and executes tasks until ctx ends
// or Stop closes. Each delivery runs its registered function
// with the workflow input decoded from the started event;
// success completes with CompleteWorkflow, a returned error
// fails the workflow, and an unregistered type fails the task
// (section 7.2.6: the task reschedules for a fixed deploy).
func (w *Worker) Run(ctx context.Context) error {
	if ctx == nil {
		return ErrContextRequired
	}
	// Signal subscription lives in Run (not New): constructing a
	// Worker must never swallow SIGINT/SIGTERM for the process.
	signal.Notify(w.interrupt, os.Interrupt, syscall.SIGTERM)
	defer signal.Stop(w.interrupt)
	// Stop cancels the run context so a mid-poll Run returns
	// promptly; in-flight execution detaches via
	// context.WithoutCancel so Stop drains it (§7.26 grace).
	runCtx, cancel := context.WithCancel(ctx)
	w.mu.Lock()
	w.cancel = cancel
	w.mu.Unlock()
	defer func() {
		cancel()
		w.mu.Lock()
		if w.cancel != nil {
			w.cancel = nil
		}
		w.mu.Unlock()
	}()
	go func() {
		select {
		case <-w.interrupt:
			w.Stop()
		case <-w.stop:
		case <-runCtx.Done():
		}
	}()
	// Activity poll loop runs alongside the workflow loop when
	// activities were registered before Run (section 7.4).
	w.mu.Lock()
	hasActivities := len(w.activities) > 0
	w.mu.Unlock()
	if hasActivities {
		go func() {
			if err := w.RunActivityLoop(runCtx); err != nil && runCtx.Err() == nil {
				w.logger.Error("activity poll loop failed", zap.Error(err))
			}
		}()
	}
	for {
		select {
		case <-runCtx.Done():
			if ctx.Err() != nil {
				return fmt.Errorf("worker: run: %w", ctx.Err())
			}
			return nil
		case <-w.stop:
			return nil
		default:
		}
		pollTimeout := w.opts.PollTimeout
		if pollTimeout <= 0 {
			pollTimeout = DefaultPollTimeout
		}
		task, err := w.client.PollWorkflowTask(runCtx, w.taskQueue, w.Identity(), pollTimeout)
		if err != nil {
			// A poll deadline from the client's RPC cap is an
			// empty-poll retry, not a fatal error, while we are
			// not shutting down (RPCTimeout < PollTimeout must
			// not kill the loop).
			if (errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded)) && runCtx.Err() == nil {
				continue
			}
			if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
				return fmt.Errorf("run: %w", err)
			}
			return fmt.Errorf("worker: poll: %w", err)
		}
		if len(task.Token) == 0 {
			continue // empty poll: loop and poll again (or exit on ctx)
		}
		// Execution runs detached from runCtx (§7.26 grace:
		// Stop stops polling but lets in-flight tasks finish
		// until their start-to-close timeout), bounded by the
		// task's start-to-close timeout. The poll response
		// carries the extended timeout (§7.2.6), so the bound
		// includes the post-attempt-3 extension.
		execCtx := context.WithoutCancel(runCtx)
		var execCancel context.CancelFunc
		if task.TaskTimeout > 0 {
			execCtx, execCancel = context.WithTimeout(execCtx, task.TaskTimeout)
		}
		err = w.ExecuteTask(execCtx, &task)
		// The task blew its start-to-close bound (section
		// 7.2.6): record WorkflowTaskTimedOut so the server
		// reschedules the next attempt immediately.
		timedOut := err != nil && execCancel != nil &&
			errors.Is(execCtx.Err(), context.DeadlineExceeded) && runCtx.Err() == nil
		if execCancel != nil {
			execCancel()
		}
		if timedOut {
			if terr := w.client.TimeoutWorkflowTask(runCtx, task.Token); terr != nil {
				w.logger.Error("record workflow task timeout failed",
					zap.String("workflow_id", task.WorkflowID),
					zap.String("run_id", task.RunID),
					zap.Error(terr))
			}
		}
		if err != nil {
			w.logger.Error("workflow task execution failed",
				zap.String("workflow_id", task.WorkflowID),
				zap.String("run_id", task.RunID),
				zap.Error(err))
			// A completion-side failure (stale token) is logged,
			// not fatal: the next poll continues the loop.
		}
	}
}

// Stop gracefully stops the worker (§7.26): polling stops at
// once, in-flight tasks run to completion until their
// start-to-close timeout, then Run returns. Idempotent and
// safe to call concurrently with Run.
func (w *Worker) Stop() {
	w.stopOnce.Do(func() {
		signal.Stop(w.interrupt)
		close(w.stop)
		w.mu.Lock()
		cancel := w.cancel
		w.mu.Unlock()
		if cancel != nil {
			cancel()
		}
	})
}

// InterruptChannel returns the signal channel fed while Run is
// active. It is never closed; Run's internal watcher is the
// competing consumer — embedders should call Stop on shutdown
// rather than reading this channel themselves.
func (w *Worker) InterruptChannel() <-chan os.Signal { return w.interrupt }
