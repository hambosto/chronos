package worker

import (
	"cmp"
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"strconv"
	"time"

	"go.uber.org/zap"

	"github.com/hambosto/chronos/sdk/client"
	"github.com/hambosto/chronos/sdk/converter"
	"github.com/hambosto/chronos/sdk/internal/coroutine"
	"github.com/hambosto/chronos/sdk/workflow"
)

// SuggestRolloverKey is the WorkflowTaskStarted attribute key
// carrying the suggest stamp (section 7.9).
const SuggestRolloverKey = "suggest_rollover"

// EventWorkflowTaskStarted is the started-task event type.
const EventWorkflowTaskStarted = "WorkflowTaskStarted"

// History event type strings matched during execution (section 5).
const (
	EventExecutionStarted            = "ExecutionStarted"
	EventActivityFailed              = "ActivityFailed"
	EventActivityTimedOut            = "ActivityTimedOut"
	EventTimerFired                  = "TimerFired"
	EventTimerCanceled               = "TimerCanceled"
	EventExecutionCompleted          = "ExecutionCompleted"
	EventExecutionFailed             = "ExecutionFailed"
	EventExecutionCanceled           = "ExecutionCanceled"
	EventWorkflowExecutionTerminated = "WorkflowExecutionTerminated"
	EventWorkflowExecutionTimedOut   = "WorkflowExecutionTimedOut"
	EventChildWorkflowFailed         = "ChildWorkflowFailed"
	EventChildWorkflowCanceled       = "ChildWorkflowCanceled"
	EventChildWorkflowTimedOut       = "ChildWorkflowTimedOut"
	EventChildWorkflowTerminated     = "ChildWorkflowTerminated"
)

// UpdateResponseKind and update outcome strings (section 7.6).
const (
	UpdateResponseKind    = "UpdateResponse"
	OutcomeRejected       = "rejected"
	OutcomeCompleted      = "completed"
	ActivityUnhandledType = "ActivityWorkerUnhandledFailure"
)

// FailureTypeKey and FailureMessageKey are failure payload keys.
const (
	FailureTypeKey    = "type"
	FailureMessageKey = "message"
)

// DecimalBase is the radix for epoch-ns metadata parsing.
const DecimalBase = 10

// ExecuteTask runs one delivered workflow task (M2.4 fresh
// execution; replay lands M2.5/M2.6).
func (w *Worker) ExecuteTask(ctx context.Context, task *client.Task) error {
	// Decode (workflow_type, input) from the ExecutionStarted
	// event in delivered history (input rides as raw JSON — no
	// decode/re-encode round trip).
	var input converter.Payload
	wfType := ""
	for _, event := range task.History {
		if event.Type != EventExecutionStarted {
			continue
		}
		var attrs struct {
			WorkflowType string         `json:"workflow_type"`
			Input        jsontext.Value `json:"input"`
		}
		if err := json.Unmarshal(event.Data.Data, &attrs); err != nil {
			continue
		}
		wfType = attrs.WorkflowType
		wfType = cmp.Or(wfType, "unknown")
		input.Metadata = map[string]string{converter.EncodingKey: converter.EncodingJSON}
		input.Data = attrs.Input
		if len(input.Data) == 0 {
			input.Data = []byte("null")
		}
		break
	}
	wfType = cmp.Or(wfType, task.WorkflowID)
	workflowFunc, found := w.WorkflowFuncFor(wfType)
	if !found {
		// Alternate lookup by workflow ID (clients start with
		// WorkflowType equal to the function name in M2.4 tests).
		if alt, altOK := w.WorkflowFuncFor(task.WorkflowID); altOK {
			workflowFunc = alt
			found = true
		}
	}
	if !found {
		failErr := w.client.FailWorkflowTask(ctx, task.Token, "WorkerUnhandledFailure")
		if failErr != nil {
			return fmt.Errorf("worker: %w: fail unregistered task: %w", ErrWorkflowNotRegistered, failErr)
		}
		return fmt.Errorf("worker: %w: %s", ErrWorkflowNotRegistered, wfType)
	}
	// Task clock seed: the WorkflowTaskStarted event's delivery
	// timestamp (epoch-ns metadata); zero when absent. Workflow
	// time is event-carried, never the wall clock (section 18.6).
	now := time.Time{}
	for _, event := range task.History {
		if event.Type == EventWorkflowTaskStarted {
			if text, timeOK := event.Data.Metadata["event_time_ns"]; timeOK {
				if nanos, parseErr := strconv.ParseInt(text, DecimalBase, 64); parseErr == nil {
					now = time.Unix(0, nanos).UTC()
				}
			}
		}
	}
	var decodedInput any
	if len(input.Data) > 0 {
		if err := w.client.Converter().FromPayload(input, &decodedInput); err != nil {
			return fmt.Errorf("worker: decode input: %w", err)
		}
	}
	// Run through the deterministic scheduler (M2.5): primitives
	// park on the dispatcher; a panic becomes a task failure,
	// never a worker crash (section 7.2.6).
	// Suggest stamp (section 7.9): read from the latest
	// WorkflowTaskStarted attrs in delivered history.
	suggested := false
	for _, event := range task.History {
		if event.Type != EventWorkflowTaskStarted {
			continue
		}
		var attrs struct {
			SuggestRollover bool `json:"suggest_rollover"`
		}
		if err := json.Unmarshal(event.Data.Data, &attrs); err == nil {
			suggested = attrs.SuggestRollover
		}
	}
	sched := workflow.NewScheduler(workflow.ExecutionInfo{
		WorkflowID:          task.WorkflowID,
		WorkflowType:        wfType,
		TaskQueue:           w.taskQueue,
		IsRolloverSuggested: suggested,
	}, now)
	replayer := NewWorkflowReplayer()
	sched.SetRecordedActivities(replayer.RecordedActivitiesFromHistory(task.History))
	sched.SetRecordedTimers(replayer.RecordedTimersFromHistory(task.History))
	sched.SetRecordedSignals(replayer.RecordedSignalsFromHistory(task.History))
	sched.SetRecordedMarkers(replayer.RecordedMarkersFromHistory(task.History))
	sched.SetRecordedChildren(replayer.RecordedChildrenFromHistory(task.History))
	sched.SetRecordedExternals(replayer.RecordedExternalsFromHistory(task.History))
	sched.SetRecordedAnnotations(replayer.RecordedAnnotationsFromHistory(task.History))
	sched.SetRecordedIndexed(replayer.RecordedIndexedFromHistory(task.History))
	// Cooperative cancellation (section 7.8): the latest
	// ExecutionCancelRequested in delivered history seeds the
	// scope cause; a workflow observing Done/Cause on this
	// task reacts (and may still complete successfully).
	for _, event := range task.History {
		if event.Type != "ExecutionCancelRequested" {
			continue
		}
		var attrs struct {
			Cause  string `json:"cause"`
			Reason string `json:"reason"`
		}
		_ = json.Unmarshal(event.Data.Data, &attrs)
		reason := attrs.Reason
		if reason == "" {
			reason = attrs.Cause
		}
		if reason != "" {
			sched.SeedCancelCause(&workflow.CancelCauseError{Reason: reason})
		} else {
			sched.SeedCancelCause(nil)
		}
	}
	var result any
	var runErr error
	completed := false
	sched.Spawn(func(wctx workflow.Context) {
		result, runErr = workflowFunc(wctx, decodedInput)
		completed = !sched.BoundaryReached()
	})
	if err := sched.RunToBoundary(ctx); err != nil {
		if panicErr, found := errors.AsType[*coroutine.PanicError](err); found {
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
	if sched.BoundaryReached() {
		// Parked at the task boundary: the function's
		// teardown unwind is abandonment, not a return — its
		// error value is a teardown artifact and is dropped.
		completed = false
		runErr = nil
	}
	// Query answering (section 7.6): handlers registered
	// during this run answer the query the task carries
	// before the completion commits; handler failures ride
	// the failure payload, never a task failure.
	if task.QueryID != "" {
		var answer converter.Payload
		var failure converter.Payload
		var handlerErr error
		var err error
		if task.QueryType == "__stack_trace" {
			answer, err = w.client.Converter().ToPayload(sched.StackTrace())
			if err != nil {
				return fmt.Errorf("worker: encode stack trace: %w", err)
			}
		} else if handler, found := sched.QueryHandlerFor(task.QueryType); !found {
			handlerErr = fmt.Errorf("%w for %q", ErrQueryHandlerNotRegistered, task.QueryType)
		} else if result, herr := w.RunQueryHandler(handler, task.QueryInput.Data); herr != nil {
			handlerErr = herr
		} else {
			answer, err = w.client.Converter().ToPayload(result)
			if err != nil {
				return fmt.Errorf("worker: encode query answer: %w", err)
			}
		}
		if handlerErr != nil {
			failureConv, convOK := w.client.Converter().(interface {
				ToFailure(v any) (converter.Payload, error)
			})
			if !convOK {
				return ErrConverterLacksFailureSupport
			}
			failure, err = failureConv.ToFailure(handlerErr)
			if err != nil {
				return fmt.Errorf("worker: encode query failure: %w", err)
			}
		}
		if err := w.client.CompleteQueryTask(ctx, task.Token, task.QueryID, answer, failure); err != nil {
			return fmt.Errorf("worker: complete query: %w", err)
		}
		if task.QueryOnly {
			// Speculative closed-workflow delivery: no
			// workflow-task lifecycle follows (section 7.6).
			return nil
		}
	}
	// Fresh commands from scheduled workflow code ride first
	// (in deterministic execution order), then the terminal
	// command when the workflow function returned. A parked
	// function (blocked on a pending activity future) completes
	// the task with schedules only; the terminal activity
	// event drives the next task (section 7.4).
	commands := make([]client.Command, 0, len(sched.Commands())+1)
	for _, emitted := range sched.Commands() {
		commands = append(commands, client.Command{
			Kind: emitted.Kind,
			Result: converter.Payload{
				Metadata: map[string]string{converter.EncodingKey: converter.EncodingJSON},
				Data:     emitted.Attrs,
			},
		})
	}
	// Update resolution (section 7.6): each pending update
	// this task carries is validated, accepted, and completed
	// in delivery order; a missing handler rejects, a handler
	// failure completes with a failure outcome, and a
	// validator rejection completes the batch as rejected
	// with no history event server-side.
	for _, delivery := range task.Updates {
		entry, found := sched.UpdateHandlerFor(delivery.Name)
		if !found {
			failure, ferr := w.UpdateFailurePayload(fmt.Errorf("%w for %q", ErrUpdateHandlerNotRegistered, delivery.Name))
			if ferr != nil {
				return ferr
			}
			commands = append(commands, client.Command{
				Kind:     UpdateResponseKind,
				UpdateID: delivery.UpdateID,
				Outcome:  OutcomeRejected,
				Failure:  failure,
			})
			continue
		}
		result, handlerErr := sched.RunUpdateHandler(entry, delivery.Input.Data)
		if handlerErr != nil && errors.Is(handlerErr, workflow.ErrUpdateRejected) {
			failure, ferr := w.UpdateFailurePayload(handlerErr)
			if ferr != nil {
				return ferr
			}
			commands = append(commands, client.Command{
				Kind:     UpdateResponseKind,
				UpdateID: delivery.UpdateID,
				Outcome:  OutcomeRejected,
				Failure:  failure,
			})
			continue
		}
		commands = append(commands, client.Command{
			Kind:     UpdateResponseKind,
			UpdateID: delivery.UpdateID,
			Outcome:  "accepted",
			Result: converter.Payload{
				Metadata: map[string]string{converter.EncodingKey: converter.EncodingJSON},
				Data:     []byte(`{}`),
			},
		})
		if handlerErr != nil {
			failure, ferr := w.UpdateFailurePayload(handlerErr)
			if ferr != nil {
				return ferr
			}
			commands = append(commands, client.Command{
				Kind:     UpdateResponseKind,
				UpdateID: delivery.UpdateID,
				Outcome:  OutcomeCompleted,
				Failure:  failure,
			})
			continue
		}
		resultPayload, err := w.client.Converter().ToPayload(result)
		if err != nil {
			return fmt.Errorf("worker: encode update result: %w", err)
		}
		commands = append(commands, client.Command{
			Kind:     UpdateResponseKind,
			UpdateID: delivery.UpdateID,
			Outcome:  OutcomeCompleted,
			Result:   resultPayload,
		})
	}
	switch {
	case runErr != nil && workflow.IsRolloverError(runErr):
		// Rollover (section 7.9): a returned RolloverError
		// emits the Rollover command instead of failing the
		// workflow; the new run's input is the workflow's
		// returned value when present (nil result here).
		initialBehavior := ""
		if rolloverErr, ok := errors.AsType[*workflow.RolloverError](runErr); ok {
			initialBehavior = rolloverErr.Options.InitialBehavior
		}
		attrs, err := workflow.EncodeRolloverAttrs(wfType, w.taskQueue, result, initialBehavior)
		if err != nil {
			return fmt.Errorf("worker: encode rollover: %w", err)
		}
		commands = append(commands, client.Command{
			Kind: "Rollover",
			Result: converter.Payload{
				Metadata: map[string]string{converter.EncodingKey: converter.EncodingJSON},
				Data:     attrs,
			},
		})
	case runErr != nil:
		failureConv, convOK := w.client.Converter().(interface {
			ToFailure(v any) (converter.Payload, error)
		})
		if !convOK {
			return ErrConverterLacksFailureSupport
		}
		failure, ferr := failureConv.ToFailure(runErr)
		if ferr != nil {
			return fmt.Errorf("execute task: %w", ferr)
		}
		commands = append(commands, client.Command{
			Kind:    "FailWorkflow",
			Failure: failure,
		})
	case completed:
		resultPayload, err := w.client.Converter().ToPayload(result)
		if err != nil {
			return fmt.Errorf("worker: encode result: %w", err)
		}
		commands = append(commands, client.Command{
			Kind:   "CompleteWorkflow",
			Result: resultPayload,
		})
	}
	if cerr := w.client.CompleteWorkflowTask(ctx, task.Token, commands); cerr != nil {
		return fmt.Errorf("worker: complete: %w", cerr)
	}
	return nil
}

// UpdateFailurePayload encodes one update failure via the
// client's failure converter.
func (w *Worker) UpdateFailurePayload(err error) (converter.Payload, error) {
	failureConv, ok := w.client.Converter().(interface {
		ToFailure(v any) (converter.Payload, error)
	})
	if !ok {
		return converter.Payload{}, ErrConverterLacksFailureSupport
	}
	payload, failureErr := failureConv.ToFailure(err)
	if failureErr != nil {
		return converter.Payload{}, fmt.Errorf("worker: encode failure: %w", failureErr)
	}
	return payload, nil
}

// RunQueryHandler invokes one query handler, converting a
// panic into an error so a bad handler fails only the query
// (section 7.6), never the worker process.
func (w *Worker) RunQueryHandler(handler workflow.QueryHandlerFunc, input []byte) (result any, err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			result = nil
			err = fmt.Errorf("%w: %v", ErrQueryHandlerPanicked, recovered)
		}
	}()
	return handler(input)
}
