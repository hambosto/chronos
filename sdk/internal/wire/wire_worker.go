package wire

import (
	"context"
	"strconv"
	"time"

	chronos "github.com/hambosto/chronos/api/chronos"
)

// PollRequest carries one workflow-task long-poll.
type PollRequest struct {
	Namespace string
	Queue     string
	Identity  string
	Timeout   time.Duration
}

// Task is one delivered workflow task (plain values).
type Task struct {
	Token            []byte
	WorkflowID       string
	RunID            string
	ScheduledEventID int64
	StartedEventID   int64
	Attempt          int32
	History          []Event
	TaskTimeout      time.Duration
}

// PollWorkflowTasks long-polls one workflow task queue. An empty
// poll returns a zero Task (no token) with nil error.
func (w *Wire) PollWorkflowTasks(ctx context.Context, req PollRequest) (Task, error) {
	_, workerClient := w.Clients()
	resp, err := workerClient.PollWorkflowTasks(ctx, &chronos.PollWorkflowTasksRequest{
		Namespace:      req.Namespace,
		Queue:          req.Queue,
		WorkerIdentity: req.Identity,
		TimeoutSeconds: int64(req.Timeout / time.Second),
	})
	if err != nil {
		return Task{}, w.Translate(err)
	}
	if len(resp.GetTaskToken()) == 0 {
		return Task{}, nil
	}
	history := make([]Event, 0, len(resp.GetHistoryEvents()))
	for _, payload := range resp.GetHistoryEvents() {
		eventID, parseErr := strconv.ParseInt(payload.GetMetadata()["event_id"], 10, 64)
		if parseErr != nil {
			eventID = 0
		}
		history = append(history, Event{
			EventID:  eventID,
			Type:     payload.GetMetadata()["event_type"],
			Metadata: payload.GetMetadata(),
			Data:     payload.GetData(),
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

// Command is one completion command (plain values).
type Command struct {
	Kind            string
	ResultMetadata  map[string]string
	ResultData      []byte
	FailureMetadata map[string]string
	FailureData     []byte
}

// CompleteWorkflowTask applies one completion.
func (w *Wire) CompleteWorkflowTask(ctx context.Context, token []byte, commands []Command) error {
	wireCommands := make([]*chronos.WorkflowTaskCommand, 0, len(commands))
	for _, command := range commands {
		wireCommands = append(wireCommands, &chronos.WorkflowTaskCommand{
			Kind:    command.Kind,
			Result:  &chronos.Payload{Metadata: command.ResultMetadata, Data: command.ResultData},
			Failure: &chronos.Payload{Metadata: command.FailureMetadata, Data: command.FailureData},
		})
	}
	_, workerClient := w.Clients()
	_, err := workerClient.CompleteWorkflowTask(ctx, &chronos.CompleteWorkflowTaskRequest{
		TaskToken: token, Commands: wireCommands,
	})
	if err != nil {
		return w.Translate(err)
	}
	return nil
}

// FailWorkflowTask records a task failure.
func (w *Wire) FailWorkflowTask(ctx context.Context, token []byte, cause string) error {
	_, workerClient := w.Clients()
	_, err := workerClient.FailWorkflowTask(ctx, &chronos.FailWorkflowTaskRequest{
		TaskToken: token, Cause: cause,
	})
	return w.Translate(err)
}

// TimeoutWorkflowTask records a task timeout.
func (w *Wire) TimeoutWorkflowTask(ctx context.Context, token []byte) error {
	_, workerClient := w.Clients()
	_, err := workerClient.TimeoutWorkflowTask(ctx, &chronos.TimeoutWorkflowTaskRequest{
		TaskToken: token,
	})
	return w.Translate(err)
}
