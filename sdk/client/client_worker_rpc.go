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
	task, err := c.Wire().PollWorkflowTasks(callCtx, wire.PollRequest{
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
	return Task{
		Token:            task.Token,
		WorkflowID:       task.WorkflowID,
		RunID:            task.RunID,
		ScheduledEventID: task.ScheduledEventID,
		StartedEventID:   task.StartedEventID,
		Attempt:          task.Attempt,
		History:          history,
		TaskTimeout:      task.TaskTimeout,
	}, nil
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
		})
	}
	if err := c.Wire().CompleteWorkflowTask(callCtx, token, wireCommands); err != nil {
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
	return c.TranslateError(c.Wire().FailWorkflowTask(callCtx, token, cause))
}

// TimeoutWorkflowTask records a task timeout (section 7.2.6).
func (c *Client) TimeoutWorkflowTask(ctx context.Context, token []byte) error {
	callCtx, cancel, err := c.CallContext(ctx)
	if err != nil {
		return err
	}
	defer cancel()
	return c.TranslateError(c.Wire().TimeoutWorkflowTask(callCtx, token))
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
