package wire

import (
	"context"
	"strconv"
	"time"

	"github.com/hambosto/chronos/api/chronos"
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
	QueryID          string
	WorkflowID       string
	RunID            string
	QueryType        string
	History          []Event
	Token            []byte
	QueryInput       []byte
	Updates          []Update
	TaskTimeout      time.Duration
	StartedEventID   int64
	ScheduledEventID int64
	Attempt          int32
	QueryOnly        bool
}

// Update is one pending update attached to a task.
type Update struct {
	UpdateID string
	Name     string
	Input    []byte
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
	updates := make([]Update, 0, len(resp.GetUpdates()))
	for _, delivery := range resp.GetUpdates() {
		updates = append(updates, Update{
			UpdateID: delivery.GetUpdateId(),
			Name:     delivery.GetName(),
			Input:    delivery.GetInput().GetData(),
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
		QueryID:          resp.GetQueryId(),
		QueryType:        resp.GetQueryType(),
		QueryInput:       resp.GetQueryInput().GetData(),
		QueryOnly:        resp.GetQueryOnly(),
		Updates:          updates,
	}, nil
}

// CompleteQueryTask records one query answer (plain values).
func (w *Wire) CompleteQueryTask(ctx context.Context, token []byte, queryID string, answerMetadata map[string]string, answerData, failureData []byte) error {
	_, workerClient := w.Clients()
	_, err := workerClient.CompleteQueryTask(ctx, &chronos.CompleteQueryTaskRequest{
		TaskToken: token,
		Answer: &chronos.Payload{
			Metadata: answerMetadata,
			Data:     answerData,
		},
		QueryId: queryID,
		Failure: &chronos.Payload{Data: failureData},
	})
	if err != nil {
		return w.Translate(err)
	}
	return nil
}

// ActivityTask is one delivered activity task (plain values).
type ActivityTask struct {
	WorkflowID       string
	RunID            string
	ActivityID       string
	ActivityType     string
	Token            []byte
	Input            []byte
	HeartbeatDetails []byte
	ScheduledEventID int64
	StartedEventID   int64
	StartToClose     time.Duration
	HeartbeatTimeout time.Duration
	Attempt          int32
}

// PollActivityTasks long-polls one activity task queue. An
// empty poll returns a zero ActivityTask (no token).
func (w *Wire) PollActivityTasks(ctx context.Context, req PollRequest) (ActivityTask, error) {
	_, workerClient := w.Clients()
	resp, err := workerClient.PollActivityTasks(ctx, &chronos.PollActivityTasksRequest{
		Namespace:      req.Namespace,
		Queue:          req.Queue,
		WorkerIdentity: req.Identity,
		TimeoutSeconds: int64(req.Timeout / time.Second),
	})
	if err != nil {
		return ActivityTask{}, w.Translate(err)
	}
	if len(resp.GetTaskToken()) == 0 {
		return ActivityTask{}, nil
	}
	return ActivityTask{
		Token:            resp.GetTaskToken(),
		WorkflowID:       resp.GetWorkflowId(),
		RunID:            resp.GetRunId(),
		ActivityID:       resp.GetActivityId(),
		ActivityType:     resp.GetActivityType(),
		ScheduledEventID: resp.GetScheduledEventId(),
		StartedEventID:   resp.GetStartedEventId(),
		Attempt:          resp.GetAttempt(),
		Input:            resp.GetInput().GetData(),
		StartToClose:     time.Duration(resp.GetStartToCloseTimeoutNs()),
		HeartbeatDetails: resp.GetHeartbeatDetails().GetData(),
		HeartbeatTimeout: time.Duration(resp.GetHeartbeatTimeoutNs()),
	}, nil
}

// CompleteActivity applies one activity completion by token.
func (w *Wire) CompleteActivity(
	ctx context.Context,
	token []byte,
	result []byte,
) error {
	_, workerClient := w.Clients()
	_, err := workerClient.CompleteActivity(ctx, &chronos.CompleteActivityRequest{
		TaskToken: token,
		Result:    &chronos.Payload{Data: result},
	})
	if err != nil {
		return w.Translate(err)
	}
	return nil
}

// FailActivity applies one activity failure by token.
func (w *Wire) FailActivity(ctx context.Context, token []byte, failureType string, failure []byte) error {
	_, workerClient := w.Clients()
	_, err := workerClient.FailActivity(ctx, &chronos.FailActivityRequest{
		TaskToken:   token,
		FailureType: failureType,
		Failure:     &chronos.Payload{Data: failure},
	})
	if err != nil {
		return w.Translate(err)
	}
	return nil
}

// HeartbeatFlags is the server heartbeat response (plain
// values): cancellation and pause state for the attempt.
type HeartbeatFlags struct {
	CancelRequested bool
	Paused          bool
}

// RecordHeartbeat stores heartbeat details by task token.
func (w *Wire) RecordHeartbeat(ctx context.Context, token, details []byte) (HeartbeatFlags, error) {
	_, workerClient := w.Clients()
	resp, err := workerClient.RecordHeartbeat(ctx, &chronos.RecordHeartbeatRequest{
		TaskToken: token,
		Details:   &chronos.Payload{Data: details},
	})
	if err != nil {
		return HeartbeatFlags{}, w.Translate(err)
	}
	return HeartbeatFlags{
		CancelRequested: resp.GetCancelRequested(),
		Paused:          resp.GetPaused(),
	}, nil
}

// RecordHeartbeatByID stores heartbeat details by workflow
// and activity ID.
func (w *Wire) RecordHeartbeatByID(
	ctx context.Context,
	namespace, workflowID, activityID string,
	details []byte,
) (HeartbeatFlags, error) {
	_, workerClient := w.Clients()
	resp, err := workerClient.RecordHeartbeatById(ctx, &chronos.RecordHeartbeatByIdRequest{
		Namespace:  namespace,
		WorkflowId: workflowID,
		ActivityId: activityID,
		Details:    &chronos.Payload{Data: details},
	})
	if err != nil {
		return HeartbeatFlags{}, w.Translate(err)
	}
	return HeartbeatFlags{
		CancelRequested: resp.GetCancelRequested(),
		Paused:          resp.GetPaused(),
	}, nil
}

// ActivityByIDRequest carries one by-ID completion or
// failure (plain values; empty RunID resolves the current run).
type ActivityByIDRequest struct {
	Namespace  string
	WorkflowID string
	ActivityID string
	RunID      string
	//exhaustruct:optional
	Result []byte
	//exhaustruct:optional
	Failure []byte
}

// CompleteActivityByID completes one activity by ID.
func (w *Wire) CompleteActivityByID(ctx context.Context, req *ActivityByIDRequest) error {
	_, workerClient := w.Clients()
	_, err := workerClient.CompleteActivityById(ctx, &chronos.CompleteActivityByIdRequest{
		Namespace:  req.Namespace,
		WorkflowId: req.WorkflowID,
		ActivityId: req.ActivityID,
		Result:     &chronos.Payload{Data: req.Result},
		RunId:      req.RunID,
	})
	if err != nil {
		return w.Translate(err)
	}
	return nil
}

// FailActivityByID fails one activity by ID.
func (w *Wire) FailActivityByID(ctx context.Context, req *ActivityByIDRequest) error {
	_, workerClient := w.Clients()
	_, err := workerClient.FailActivityById(ctx, &chronos.FailActivityByIdRequest{
		Namespace:  req.Namespace,
		WorkflowId: req.WorkflowID,
		ActivityId: req.ActivityID,
		Failure:    &chronos.Payload{Data: req.Failure},
		RunId:      req.RunID,
	})
	if err != nil {
		return w.Translate(err)
	}
	return nil
}

// CancelActivityByIDRequest carries one by-ID cancellation
// (plain values; empty RunID resolves the current run).
type CancelActivityByIDRequest struct {
	Namespace           string
	WorkflowID          string
	ActivityID          string
	RunID               string
	WaitForCancellation bool
}

// CancelActivity requests cancellation by task token.
func (w *Wire) CancelActivity(ctx context.Context, token []byte, wait bool) error {
	_, workerClient := w.Clients()
	_, err := workerClient.CancelActivity(ctx, &chronos.CancelActivityRequest{
		TaskToken:           token,
		WaitForCancellation: wait,
	})
	if err != nil {
		return w.Translate(err)
	}
	return nil
}

// CancelActivityByID requests cancellation by ID.
func (w *Wire) CancelActivityByID(ctx context.Context, req CancelActivityByIDRequest) error {
	_, workerClient := w.Clients()
	_, err := workerClient.CancelActivityById(ctx, &chronos.CancelActivityByIdRequest{
		Namespace:           req.Namespace,
		WorkflowId:          req.WorkflowID,
		ActivityId:          req.ActivityID,
		WaitForCancellation: req.WaitForCancellation,
		RunId:               req.RunID,
	})
	if err != nil {
		return w.Translate(err)
	}
	return nil
}

// Command is one completion command (plain values).
type Command struct {
	ResultMetadata  map[string]string
	FailureMetadata map[string]string
	Kind            string
	UpdateID        string
	Outcome         string
	ResultData      []byte
	FailureData     []byte
}

// CompleteWorkflowTask applies one completion.
func (w *Wire) CompleteWorkflowTask(ctx context.Context, token []byte, commands []Command) error {
	wireCommands := make([]*chronos.WorkflowTaskCommand, 0, len(commands))
	for _, command := range commands {
		wireCommands = append(wireCommands, &chronos.WorkflowTaskCommand{
			Kind: command.Kind,
			Result: &chronos.Payload{
				Metadata: command.ResultMetadata,
				Data:     command.ResultData,
			},
			Failure: &chronos.Payload{
				Metadata: command.FailureMetadata,
				Data:     command.FailureData,
			},
			UpdateId: command.UpdateID,
			Outcome:  command.Outcome,
		})
	}
	_, workerClient := w.Clients()
	_, err := workerClient.CompleteWorkflowTask(ctx, &chronos.CompleteWorkflowTaskRequest{
		TaskToken: token,
		Commands:  wireCommands,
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
		TaskToken: token,
		Cause:     cause,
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
