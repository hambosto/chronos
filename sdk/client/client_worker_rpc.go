package client

import (
	"context"
	"strconv"
	"time"

	chronos "github.com/hambosto/chronos/api/chronos"
	"github.com/hambosto/chronos/sdk/converter"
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
	_, workerClient := c.Clients()
	resp, err := workerClient.PollWorkflowTasks(callCtx, &chronos.PollWorkflowTasksRequest{
		Namespace:      c.opts.Namespace,
		Queue:          queue,
		WorkerIdentity: identity,
		TimeoutSeconds: int64(timeout / time.Second),
	})
	if err != nil {
		return Task{}, c.TranslateError(err)
	}
	if len(resp.GetTaskToken()) == 0 {
		return Task{}, nil
	}
	history := make([]HistoryEvent, 0, len(resp.GetHistoryEvents()))
	for _, payload := range resp.GetHistoryEvents() {
		eventID, parseErr := strconv.ParseInt(payload.GetMetadata()["event_id"], 10, 64)
		if parseErr != nil {
			eventID = 0
		}
		history = append(history, HistoryEvent{
			Type:    payload.GetMetadata()["event_type"],
			EventID: eventID,
			Data:    converter.Payload{Metadata: payload.GetMetadata(), Data: payload.GetData()},
		})
	}
	return Task{
		Token:            resp.GetTaskToken(),
		WorkflowID:       resp.GetWorkflowId(),
		RunID:            resp.GetRunId(),
		ScheduledEventID: resp.GetScheduledEventId(),
		StartedEventID:   resp.GetStartedEventId(),
		Attempt:          resp.GetAttempt(),
		History:          history,
		TaskTimeout:      time.Duration(resp.GetTaskTimeoutSeconds()) * time.Second,
	}, nil
}

// CompleteWorkflowTask applies one completion (I4/I6).
func (c *Client) CompleteWorkflowTask(ctx context.Context, token []byte, commands []Command) error {
	callCtx, cancel, err := c.CallContext(ctx)
	if err != nil {
		return err
	}
	defer cancel()
	wireCommands := make([]*chronos.WorkflowTaskCommand, 0, len(commands))
	for _, command := range commands {
		wireCommands = append(wireCommands, &chronos.WorkflowTaskCommand{
			Kind:    command.Kind,
			Result:  &chronos.Payload{Metadata: command.Result.Metadata, Data: command.Result.Data},
			Failure: &chronos.Payload{Metadata: command.Failure.Metadata, Data: command.Failure.Data},
		})
	}
	_, workerClient := c.Clients()
	_, err = workerClient.CompleteWorkflowTask(callCtx, &chronos.CompleteWorkflowTaskRequest{
		TaskToken: token, Commands: wireCommands,
	})
	if err != nil {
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
	_, workerClient := c.Clients()
	_, err = workerClient.FailWorkflowTask(callCtx, &chronos.FailWorkflowTaskRequest{
		TaskToken: token, Cause: cause,
	})
	return c.TranslateError(err)
}

// TimeoutWorkflowTask records a task timeout (section 7.2.6).
func (c *Client) TimeoutWorkflowTask(ctx context.Context, token []byte) error {
	callCtx, cancel, err := c.CallContext(ctx)
	if err != nil {
		return err
	}
	defer cancel()
	_, workerClient := c.Clients()
	_, err = workerClient.TimeoutWorkflowTask(callCtx, &chronos.TimeoutWorkflowTaskRequest{
		TaskToken: token,
	})
	return c.TranslateError(err)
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
}
