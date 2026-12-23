package worker

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"time"

	"github.com/hambosto/chronos/sdk/client"
	"github.com/hambosto/chronos/sdk/converter"
	"github.com/hambosto/chronos/sdk/internal/coroutine"
	"github.com/hambosto/chronos/sdk/workflow"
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
	go func() {
		select {
		case <-w.interrupt:
			w.Stop()
		case <-w.stop:
		}
	}()
	// Stop cancels the poll context so Run returns promptly even
	// mid long-poll (the 60s server timeout never blocks shutdown).
	runCtx, cancel := context.WithCancel(ctx)
	w.mu.Lock()
	w.cancel = cancel
	w.mu.Unlock()
	defer cancel()
	for {
		select {
		case <-runCtx.Done():
			if ctx.Err() != nil {
				return ctx.Err()
			}
			return nil
		case <-w.stop:
			return nil
		default:
		}
		pollTimeout := w.opts.PollTimeout
		if pollTimeout <= 0 {
			pollTimeout = 60 * time.Second
		}
		task, err := w.client.PollWorkflowTask(runCtx, w.taskQueue, w.identity(), pollTimeout)
		if err != nil {
			if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
				return err
			}
			return fmt.Errorf("worker: poll: %w", err)
		}
		if len(task.Token) == 0 {
			continue // empty poll: loop and poll again (or exit on ctx)
		}
		if err := w.executeTask(ctx, task); err != nil {
			w.logger.Error("workflow task execution failed",
				zap.String("workflow_id", task.WorkflowID),
				zap.String("run_id", task.RunID),
				zap.Error(err))
			// A completion-side failure (stale token) is logged,
			// not fatal: the next poll continues the loop.
		}
	}
}

// executeTask runs one delivered workflow task (M2.4 fresh
// execution; replay lands M2.5/M2.6).
func (w *Worker) executeTask(ctx context.Context, task client.Task) error {
	wfType, input := decodeStarted(task.History)
	if wfType == "" {
		wfType = task.WorkflowID
	}
	fn, ok := w.workflowFn(wfType)
	if !ok {
		// Alternate lookup by workflow ID (clients start with
		// WorkflowType equal to the function name in M2.4 tests).
		if alt, altOK := w.workflowFn(task.WorkflowID); altOK {
			fn = alt
			ok = true
		}
	}
	if !ok {
		failErr := w.client.FailWorkflowTask(ctx, task.Token, "WorkerUnhandledFailure")
		if failErr != nil {
			return fmt.Errorf("worker: %w: fail unregistered task: %w", ErrWorkflowNotRegistered, failErr)
		}
		return fmt.Errorf("worker: %w: %s", ErrWorkflowNotRegistered, wfType)
	}
	now := startedTime(task.History)
	var decodedInput any
	if len(input.Data) > 0 {
		if err := w.client.Converter().FromPayload(input, &decodedInput); err != nil {
			return fmt.Errorf("worker: decode input: %w", err)
		}
	}
	// Run through the deterministic scheduler (M2.5): primitives
	// park on the dispatcher; a panic becomes a task failure,
	// never a worker crash (section 7.2.6).
	sched := workflow.NewScheduler(workflow.ExecutionInfo{
		WorkflowID:   task.WorkflowID,
		WorkflowType: wfType,
		TaskQueue:    w.taskQueue,
	}, now)
	var result any
	var runErr error
	sched.Spawn(func(wctx workflow.Context) {
		result, runErr = fn(wctx, decodedInput)
	})
	if err := sched.Run(ctx); err != nil {
		if panicErr, ok := errors.AsType[*coroutine.PanicError](err); ok {
			// A coroutine panic fails the workflow task (section
			// 7.2.6): the task fails with WorkerUnhandledFailure
			// and reschedules for a fixed deploy; the workflow
			// itself does not fail. The panic value is diagnostic
			// only — it never enters history (catalog causes are
			// closed enums, Appendix D.2).
			w.logger.Error("workflow coroutine panicked",
				zap.Any("panic", panicErr.Value),
				zap.String("workflow_id", task.WorkflowID),
				zap.String("run_id", task.RunID))
			if cerr := w.client.FailWorkflowTask(ctx, task.Token, "WorkerUnhandledFailure"); cerr != nil {
				return fmt.Errorf("worker: fail panicked task: %w", cerr)
			}
			return nil
		}
		return fmt.Errorf("worker: scheduler: %w", err)
	}
	err := runErr
	if err != nil {
		failure, ferr := w.clientFailure(err)
		if ferr != nil {
			return ferr
		}
		command := client.Command{Kind: "FailWorkflow", Failure: failure}
		if cerr := w.client.CompleteWorkflowTask(ctx, task.Token, []client.Command{command}); cerr != nil {
			return fmt.Errorf("worker: complete fail: %w", cerr)
		}
		return nil
	}
	resultPayload, err := w.client.Converter().ToPayload(result)
	if err != nil {
		return fmt.Errorf("worker: encode result: %w", err)
	}
	command := client.Command{Kind: "CompleteWorkflow", Result: resultPayload}
	if cerr := w.client.CompleteWorkflowTask(ctx, task.Token, []client.Command{command}); cerr != nil {
		return fmt.Errorf("worker: complete: %w", cerr)
	}
	return nil
}

// clientFailure converts err through the client's failure
// converter for the FailWorkflow command.
func (w *Worker) clientFailure(err error) (converter.Payload, error) {
	type failureConverter interface {
		ToFailure(v any) (converter.Payload, error)
	}
	conv, ok := w.client.Converter().(failureConverter)
	if !ok {
		return converter.Payload{}, fmt.Errorf("worker: converter lacks failure support")
	}
	return conv.ToFailure(err)
}

// decodeStarted extracts (workflow_type, input) from the
// ExecutionStarted event in delivered history.
func decodeStarted(history []client.HistoryEvent) (string, converter.Payload) {
	for _, event := range history {
		if event.Type != "ExecutionStarted" {
			continue
		}
		var attrs map[string]any
		if err := json.Unmarshal(event.Data.Data, &attrs); err != nil {
			continue
		}
		wfType, typeOK := attrs["workflow_type"].(string)
		if !typeOK || wfType == "" {
			wfType = "unknown"
		}
		var input converter.Payload
		input.Metadata = map[string]string{"encoding": "json"}
		if raw, err := json.Marshal(attrs["input"]); err == nil {
			input.Data = raw
		} else {
			input.Data = []byte("null")
		}
		return wfType, input
	}
	return "", converter.Payload{}
}

// startedTime returns the task's event-carried start time from
// the WorkflowTaskStarted event's delivery metadata (epoch-ns).
// Zero when the delivery carried no timestamp (replay supplies
// recorded times; fresh execution never reads the wall clock,
// section 18.6).
func startedTime(history []client.HistoryEvent) time.Time {
	for _, event := range history {
		if event.Type == "WorkflowTaskStarted" {
			if text, ok := event.Data.Metadata["event_time_ns"]; ok {
				nanos := int64(0)
				for _, ch := range text {
					if ch < '0' || ch > '9' {
						break
					}
					nanos = nanos*10 + int64(ch-'0')
				}
				return time.Unix(0, nanos).UTC()
			}
		}
	}
	return time.Time{}
}

// Stop gracefully stops the worker. It is idempotent and safe to
// call concurrently with Run; it also cancels the run context so
// a mid-poll Run returns promptly.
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

// InterruptChannel returns a channel closed on OS interrupt signals.
func (w *Worker) InterruptChannel() <-chan os.Signal { return w.interrupt }
