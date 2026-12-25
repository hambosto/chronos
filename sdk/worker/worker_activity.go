package worker

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"sync"
	"time"

	"go.uber.org/zap"

	"github.com/hambosto/chronos/sdk/activity"
	"github.com/hambosto/chronos/sdk/client"
	"github.com/hambosto/chronos/sdk/converter"
)

// DefaultPollTimeout bounds one long-poll wait.
const DefaultPollTimeout = 60 * time.Second

// RunActivityLoop long-polls activity tasks and executes
// them concurrently until ctx ends (section 7.4): each claimed
// task runs on its own goroutine (bounded by the semaphore
// when MaxConcurrentActivityExecutionSize is set) so one
// long-blocked handler never stalls dispatch of the next
// attempt. Owned by Run: same lifecycle as the workflow loop
// (Stop cancels the shared run context; in-flight executions
// are joined before returning).
func (w *Worker) RunActivityLoop(ctx context.Context) error {
	if ctx == nil {
		return ErrContextRequired
	}
	var slots chan struct{}
	if w.opts.MaxConcurrentActivityExecutionSize > 0 {
		slots = make(chan struct{}, w.opts.MaxConcurrentActivityExecutionSize)
	}
	var waitGroup sync.WaitGroup
	defer waitGroup.Wait()
	for {
		select {
		case <-ctx.Done():
			return nil
		default:
		}
		pollTimeout := w.opts.PollTimeout
		if pollTimeout <= 0 {
			pollTimeout = DefaultPollTimeout
		}
		task, err := w.client.PollActivityTask(ctx, w.taskQueue, w.Identity(), pollTimeout)
		if err != nil {
			if (errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded)) && ctx.Err() == nil {
				continue
			}
			if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
				return nil
			}
			return fmt.Errorf("worker: poll activity: %w", err)
		}
		if len(task.Token) == 0 {
			continue
		}
		if slots != nil {
			select {
			case slots <- struct{}{}:
			case <-ctx.Done():
				return nil
			}
		}
		waitGroup.Go(func() {
			if slots != nil {
				defer func() { <-slots }()
			}
			execCtx := ctx
			var execCancel context.CancelFunc
			if task.StartToClose > 0 {
				execCtx, execCancel = context.WithTimeout(ctx, task.StartToClose)
			}
			if err := w.ExecuteActivityTask(execCtx, &task); err != nil {
				w.logger.Error("activity task execution failed",
					zap.String("activity_id", task.ActivityID),
					zap.String("activity_type", task.ActivityType),
					zap.Error(err))
			}
			if execCancel != nil {
				execCancel()
			}
		})
	}
}

// ExecuteActivityTask runs one delivered activity task
// (section 7.4): decode input, invoke the registered function
// with attempt info in context, then complete or fail by token.
// A panic fails the attempt (ActivityWorkerUnhandledFailure),
// never the worker process; ErrCompletionPending leaves the
// attempt for async completion (A04).
func (w *Worker) ExecuteActivityTask(ctx context.Context, task *client.ActivityTask) (err error) {
	activityFunc, ok := w.ActivityFuncFor(task.ActivityType)
	if !ok {
		failure, ferr := json.Marshal(map[string]any{
			FailureTypeKey:    ActivityUnhandledType,
			FailureMessageKey: fmt.Sprintf("%s: %s", ErrActivityNotRegistered.Error(), task.ActivityType),
		}, json.Deterministic(true))
		if ferr != nil {
			return fmt.Errorf("worker: encode unregistered failure: %w", ferr)
		}
		if cerr := w.client.FailActivity(ctx, task.Token, converter.Payload{
			Metadata: map[string]string{converter.EncodingKey: converter.EncodingJSON},
			Data:     failure,
		}); cerr != nil {
			return fmt.Errorf("worker: fail unregistered activity: %w", cerr)
		}
		return fmt.Errorf("worker: %w: %s", ErrActivityNotRegistered, task.ActivityType)
	}
	var decodedInput any
	if len(task.Input.Data) > 0 {
		if derr := w.client.Converter().FromPayload(task.Input, &decodedInput); derr != nil {
			return fmt.Errorf("worker: decode activity input: %w", derr)
		}
	}
	actCtx := activity.NewContext(ctx, &activity.AttemptInfo{
		ActivityID:       task.ActivityID,
		ActivityType:     task.ActivityType,
		Attempt:          task.Attempt,
		WorkflowID:       task.WorkflowID,
		RunID:            task.RunID,
		ScheduledEventID: task.ScheduledEventID,
		StartedEventID:   task.StartedEventID,
		HeartbeatTimeout: task.HeartbeatTimeout,
		HeartbeatDetails: task.HeartbeatDetails.Data,
	}, func(details []byte) (bool, bool, error) {
		return w.client.RecordHeartbeat(ctx, task.Token, converter.Payload{
			Metadata: map[string]string{converter.EncodingKey: converter.EncodingJSON},
			Data:     details,
		})
	}, w.logger)
	defer func() {
		if recovered := recover(); recovered != nil {
			w.logger.Error("activity panicked",
				zap.Any("panic", recovered),
				zap.String("activity_id", task.ActivityID),
				zap.String("workflow_id", task.WorkflowID))
			failure, ferr := json.Marshal(map[string]any{
				FailureTypeKey:    ActivityUnhandledType,
				FailureMessageKey: "activity panicked",
			}, json.Deterministic(true))
			if ferr != nil {
				err = fmt.Errorf("worker: encode panic failure: %w", ferr)
				return
			}
			if cerr := w.client.FailActivity(ctx, task.Token, converter.Payload{
				Metadata: map[string]string{converter.EncodingKey: converter.EncodingJSON},
				Data:     failure,
			}); cerr != nil {
				err = fmt.Errorf("worker: fail panicked activity: %w", cerr)
				return
			}
			err = nil
		}
	}()
	result, runErr := activityFunc(actCtx, decodedInput) //nolint:contextcheck // actCtx derives via activity.NewContext (WithCancelCause inside; checker cannot see through the Context type)
	if runErr != nil {
		if errors.Is(runErr, activity.ErrCompletionPending) {
			return nil
		}
		if errors.Is(context.Cause(actCtx), activity.ErrCanceled) { //nolint:contextcheck // actCtx is the activity.Context (WithCancelCause inside); checker cannot see through the type
			failure, ferr := json.Marshal(map[string]any{
				FailureTypeKey:    "CanceledError",
				FailureMessageKey: "activity canceled",
			}, json.Deterministic(true))
			if ferr != nil {
				return fmt.Errorf("worker: encode canceled failure: %w", ferr)
			}
			if cerr := w.client.FailActivity(ctx, task.Token, converter.Payload{
				Metadata: map[string]string{converter.EncodingKey: converter.EncodingJSON},
				Data:     failure,
			}); cerr != nil {
				return fmt.Errorf("worker: fail canceled activity: %w", cerr)
			}
			return nil
		}
		failureConv, convOK := w.client.Converter().(interface {
			ToFailure(v any) (converter.Payload, error)
		})
		if !convOK {
			return ErrConverterLacksFailureSupport
		}
		failure, ferr := failureConv.ToFailure(runErr)
		if ferr != nil {
			return fmt.Errorf("execute activity task: %w", ferr)
		}
		if cerr := w.client.FailActivity(ctx, task.Token, failure); cerr != nil {
			return fmt.Errorf("worker: fail activity: %w", cerr)
		}
		return nil
	}
	payload, perr := w.client.Converter().ToPayload(result)
	if perr != nil {
		return fmt.Errorf("worker: encode activity result: %w", perr)
	}
	if cerr := w.client.CompleteActivity(ctx, task.Token, payload); cerr != nil {
		return fmt.Errorf("worker: complete activity: %w", cerr)
	}
	return nil
}
