package client

import (
	"context"
	"time"

	"github.com/hambosto/chronos/sdk/converter"
	"github.com/hambosto/chronos/sdk/internal/wire"
)

// PollWorkflowTask long-polls one workflow task (section 7.2
// step 1) through the worker surface. An empty poll (no task)
// returns a zero Task with nil error after the server timeout;
// callers loop.
func (c *Client) PollWorkflowTask(ctx context.Context, queue, identity string, timeout time.Duration) (Task, error) {
	callCtx, cancel, err := c.CallContext(ctx)
	if err != nil {
		return Task{}, err
	}
	defer cancel()
	if identity == "" {
		return Task{}, ErrIdentityRequired
	}
	task, err := c.wire.PollWorkflowTasks(callCtx, wire.PollRequest{
		Namespace: c.opts.Namespace,
		Queue:     queue,
		Identity:  identity,
		Timeout:   timeout,
	})
	if err != nil {
		return Task{}, c.TranslateError(err)
	}
	if len(task.Token) == 0 {
		return Task{}, nil
	}
	history := make([]HistoryEvent, 0, len(task.History))
	for _, event := range task.History {
		history = append(history, HistoryEvent{
			Type:    event.Type,
			EventID: event.EventID,
			Data:    converter.Payload{Metadata: event.Metadata, Data: event.Data},
		})
	}
	updates := make([]Update, 0, len(task.Updates))
	for _, delivery := range task.Updates {
		updates = append(updates, Update{
			UpdateID: delivery.UpdateID, Name: delivery.Name,
			Input: converter.Payload{Data: delivery.Input},
		})
	}
	return Task{
		Token:            task.Token,
		WorkflowID:       task.WorkflowID,
		RunID:            task.RunID,
		ScheduledEventID: task.ScheduledEventID,
		StartedEventID:   task.StartedEventID,
		Attempt:          task.Attempt,
		History:          history,
		TaskTimeout:      task.TaskTimeout,
		QueryID:          task.QueryID,
		QueryType:        task.QueryType,
		QueryInput:       converter.Payload{Data: task.QueryInput},
		QueryOnly:        task.QueryOnly,
		Updates:          updates,
	}, nil
}

// Update is one pending update attached to a delivered task.
type Update struct {
	// UpdateID is the dedupe identity within the run.
	UpdateID string
	// Name is the registered update-handler name.
	Name string
	// Input is the update input payload.
	Input converter.Payload
}

// CompleteQueryTask records one query answer for the worker
// (section 7.6). Exactly one of answer/failure is meaningful.
func (c *Client) CompleteQueryTask(ctx context.Context, token []byte, queryID string, answer, failure converter.Payload) error {
	callCtx, cancel, err := c.CallContext(ctx)
	if err != nil {
		return err
	}
	defer cancel()
	return c.TranslateError(c.wire.CompleteQueryTask(callCtx, token, queryID, answer.Metadata, answer.Data, failure.Data))
}

// CompleteWorkflowTask applies one completion (I4/I6).
func (c *Client) CompleteWorkflowTask(ctx context.Context, token []byte, commands []Command) error {
	callCtx, cancel, err := c.CallContext(ctx)
	if err != nil {
		return err
	}
	defer cancel()
	wireCommands := make([]wire.Command, 0, len(commands))
	for _, command := range commands {
		wireCommands = append(wireCommands, wire.Command{
			Kind:            command.Kind,
			ResultMetadata:  command.Result.Metadata,
			ResultData:      command.Result.Data,
			FailureMetadata: command.Failure.Metadata,
			FailureData:     command.Failure.Data,
			UpdateID:        command.UpdateID,
			Outcome:         command.Outcome,
		})
	}
	if err := c.wire.CompleteWorkflowTask(callCtx, token, wireCommands); err != nil {
		return c.TranslateError(err)
	}
	return nil
}

// FailWorkflowTask records a task failure (section 7.2.6).
func (c *Client) FailWorkflowTask(ctx context.Context, token []byte, cause string) error {
	callCtx, cancel, err := c.CallContext(ctx)
	if err != nil {
		return err
	}
	defer cancel()
	return c.TranslateError(c.wire.FailWorkflowTask(callCtx, token, cause))
}

// TimeoutWorkflowTask records a task timeout (section 7.2.6).
func (c *Client) TimeoutWorkflowTask(ctx context.Context, token []byte) error {
	callCtx, cancel, err := c.CallContext(ctx)
	if err != nil {
		return err
	}
	defer cancel()
	return c.TranslateError(c.wire.TimeoutWorkflowTask(callCtx, token))
}

// PollActivityTask long-polls one activity task (section 7.4)
// through the worker surface. An empty poll returns a zero
// ActivityTask with nil error; callers loop.
func (c *Client) PollActivityTask(ctx context.Context, queue, identity string, timeout time.Duration) (ActivityTask, error) {
	callCtx, cancel, err := c.CallContext(ctx)
	if err != nil {
		return ActivityTask{}, err
	}
	defer cancel()
	if identity == "" {
		return ActivityTask{}, ErrIdentityRequired
	}
	task, err := c.wire.PollActivityTasks(callCtx, wire.PollRequest{
		Namespace: c.opts.Namespace,
		Queue:     queue,
		Identity:  identity,
		Timeout:   timeout,
	})
	if err != nil {
		return ActivityTask{}, c.TranslateError(err)
	}
	if len(task.Token) == 0 {
		return ActivityTask{}, nil
	}
	return ActivityTask{
		Token:            task.Token,
		WorkflowID:       task.WorkflowID,
		RunID:            task.RunID,
		ActivityID:       task.ActivityID,
		ActivityType:     task.ActivityType,
		ScheduledEventID: task.ScheduledEventID,
		StartedEventID:   task.StartedEventID,
		Attempt:          task.Attempt,
		Input:            converter.Payload{Data: task.Input},
		StartToClose:     task.StartToClose,
		HeartbeatDetails: converter.Payload{Data: task.HeartbeatDetails},
		HeartbeatTimeout: task.HeartbeatTimeout,
	}, nil
}

// RecordHeartbeat stores heartbeat details for the token's
// running attempt and returns the cancel/paused flags
// (section 7.4).
func (c *Client) RecordHeartbeat(ctx context.Context, token []byte, details converter.Payload) (cancelRequested, paused bool, err error) {
	callCtx, cancel, err := c.CallContext(ctx)
	if err != nil {
		return false, false, err
	}
	defer cancel()
	flags, err := c.wire.RecordHeartbeat(callCtx, token, details.Data)
	if err != nil {
		return false, false, c.TranslateError(err)
	}
	return flags.CancelRequested, flags.Paused, nil
}

// RecordHeartbeatByID stores heartbeat details addressed by
// workflow and activity ID (section 7.4).
func (c *Client) RecordHeartbeatByID(ctx context.Context, workflowID, activityID string, details converter.Payload) (cancelRequested, paused bool, err error) {
	callCtx, cancel, err := c.CallContext(ctx)
	if err != nil {
		return false, false, err
	}
	defer cancel()
	flags, err := c.wire.RecordHeartbeatByID(callCtx, c.opts.Namespace, workflowID, activityID, details.Data)
	if err != nil {
		return false, false, c.TranslateError(err)
	}
	return flags.CancelRequested, flags.Paused, nil
}

// CompleteActivity applies one activity completion by token
// (I6; stale tokens translate to a precondition server error).
func (c *Client) CompleteActivity(ctx context.Context, token []byte, result converter.Payload) error {
	callCtx, cancel, err := c.CallContext(ctx)
	if err != nil {
		return err
	}
	defer cancel()
	if err := c.wire.CompleteActivity(callCtx, token, result.Data); err != nil {
		return c.TranslateError(err)
	}
	return nil
}

// FailActivity applies one activity failure by token. The
// failure payload carries the recorded type (converter
// failure attributes); the wire failure_type stays empty.
func (c *Client) FailActivity(ctx context.Context, token []byte, failure converter.Payload) error {
	callCtx, cancel, err := c.CallContext(ctx)
	if err != nil {
		return err
	}
	defer cancel()
	if err := c.wire.FailActivity(callCtx, token, "", failure.Data); err != nil {
		return c.TranslateError(err)
	}
	return nil
}

// CompleteActivityByID completes one workflow activity by
// activity ID (section 7.4 async completion, A04). An empty
// runID resolves the current run; a second completion is
// rejected (first terminal outcome wins, DECISIONS §69).
func (c *Client) CompleteActivityByID(ctx context.Context, workflowID, activityID, runID string, result converter.Payload) error {
	callCtx, cancel, err := c.CallContext(ctx)
	if err != nil {
		return err
	}
	defer cancel()
	return c.TranslateError(c.wire.CompleteActivityByID(callCtx, wire.ActivityByIDRequest{
		Namespace: c.opts.Namespace, WorkflowID: workflowID,
		ActivityID: activityID, RunID: runID, Result: result.Data,
	}))
}

// FailActivityByID fails one workflow activity by activity ID
// through the retry policy (section 7.4, A04).
func (c *Client) FailActivityByID(ctx context.Context, workflowID, activityID, runID string, failure converter.Payload) error {
	callCtx, cancel, err := c.CallContext(ctx)
	if err != nil {
		return err
	}
	defer cancel()
	return c.TranslateError(c.wire.FailActivityByID(callCtx, wire.ActivityByIDRequest{
		Namespace: c.opts.Namespace, WorkflowID: workflowID,
		ActivityID: activityID, RunID: runID, Failure: failure.Data,
	}))
}

// CancelActivity requests cancellation for the token's open
// activity (section 7.4): wait=true records the workflow's
// wait-for-cancellation option; at most one request event is
// ever recorded per activity.
func (c *Client) CancelActivity(ctx context.Context, token []byte, wait bool) error {
	callCtx, cancel, err := c.CallContext(ctx)
	if err != nil {
		return err
	}
	defer cancel()
	return c.TranslateError(c.wire.CancelActivity(callCtx, token, wait))
}

// CancelActivityByID requests cancellation for one workflow
// activity addressed by activity ID (section 7.4).
func (c *Client) CancelActivityByID(ctx context.Context, workflowID, activityID, runID string, wait bool) error {
	callCtx, cancel, err := c.CallContext(ctx)
	if err != nil {
		return err
	}
	defer cancel()
	return c.TranslateError(c.wire.CancelActivityByID(callCtx, wire.CancelActivityByIDRequest{
		Namespace: c.opts.Namespace, WorkflowID: workflowID,
		ActivityID: activityID, RunID: runID, WaitForCancellation: wait,
	}))
}

// ActivityTask is one delivered activity task (section 7.4).
type ActivityTask struct {
	// Token is the opaque completion credential (I6).
	Token []byte
	// WorkflowID is the owning workflow.
	WorkflowID string
	// RunID is the owning run.
	RunID string
	// ActivityID is the workflow-scoped activity ID.
	ActivityID string
	// ActivityType is the registered activity name.
	ActivityType string
	// ScheduledEventID is the ActivityScheduled event.
	ScheduledEventID int64
	// StartedEventID is this dispatch's ActivityStarted
	// event (0 while a retry policy defers it).
	StartedEventID int64
	// Attempt is the 1-based attempt number.
	Attempt int32
	// Input is the encoded activity input.
	Input converter.Payload
	// StartToClose bounds this attempt (zero = unbounded).
	StartToClose time.Duration
	// HeartbeatDetails is the last recorded heartbeat payload
	// from earlier attempts (resume state).
	HeartbeatDetails converter.Payload
	// HeartbeatTimeout bounds the gap between heartbeats.
	HeartbeatTimeout time.Duration
}

// Task is one delivered workflow task (section 7.2 step 2).
type Task struct {
	// Token is the opaque completion credential (I6).
	Token []byte
	// WorkflowID is the task's workflow.
	WorkflowID string
	// RunID is the task's run.
	RunID string
	// ScheduledEventID is the answered scheduled event.
	ScheduledEventID int64
	// StartedEventID is the claim's started event.
	StartedEventID int64
	// Attempt is the claim attempt number.
	Attempt int32
	// History is the dense delivered history.
	History []HistoryEvent
	// TaskTimeout is the start-to-close bound for this claim.
	TaskTimeout time.Duration
	// QueryID identifies the buffered query this task carries
	// (empty when the task carries no query).
	QueryID string
	// QueryType is the carried query's type/name.
	QueryType string
	// QueryInput is the carried query's input payload.
	QueryInput converter.Payload
	// QueryOnly marks a speculative closed-workflow query
	// delivery (no workflow-task lifecycle to complete).
	QueryOnly bool
	// Updates are the pending updates this task carries.
	Updates []Update
}

// Command is one completion command (Appendix D.1 core set).
type Command struct {
	// Kind is the command kind (CompleteWorkflow/FailWorkflow/
	// CancelWorkflow in M2.4; activity/timer/child kinds land
	// with their milestones).
	Kind string
	// Result carries the CompleteWorkflow result payload.
	Result converter.Payload
	// Failure carries the FailWorkflow failure payload.
	Failure converter.Payload
	// UpdateID identifies the update an UpdateResponse
	// command answers (empty for other kinds).
	UpdateID string
	// Outcome is the update response outcome (accepted/
	// rejected/completed) for UpdateResponse commands.
	Outcome string
}
