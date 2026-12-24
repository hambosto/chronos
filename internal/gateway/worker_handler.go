package gateway

import (
	"context"
	"errors"
	"fmt"
	"time"
	"uuid"

	"connectrpc.com/connect/v2"
	chronos "github.com/hambosto/chronos/api/chronos"
	"github.com/hambosto/chronos/internal/administration"
	"github.com/hambosto/chronos/internal/dispatch"
	"github.com/hambosto/chronos/internal/execution"
	"github.com/hambosto/chronos/internal/persistence"
)

// WorkerPort is the gateway's consumer-declared worker port
// (section 18.2): the dispatcher + engine operations the worker
// handler serves (section 7.2 lifecycle).
type WorkerPort interface {
	// PollWorkflowTask long-polls one workflow task from a queue.
	PollWorkflowTask(ctx context.Context, in dispatch.PollRequest) (execution.ClaimedTask, error)
	// DescribeTaskQueue returns one queue's stats core (Q02).
	DescribeTaskQueue(ctx context.Context, in dispatch.DescribeRequest) (execution.QueueDescription, error)
	// CompleteWorkflowTask applies one completion (I4/I6).
	CompleteWorkflowTask(ctx context.Context, in execution.CompleteRequest) error
	// FailWorkflowTask records a task failure and reschedules.
	FailWorkflowTask(ctx context.Context, in execution.FailRequest) error
	// TimeoutWorkflowTask records a task timeout and reschedules.
	TimeoutWorkflowTask(ctx context.Context, in execution.TimeoutRequest) error
	// CompleteQueryTask records one worker query answer.
	CompleteQueryTask(ctx context.Context, in execution.CompleteQueryRequest) error
	// PollActivityTask long-polls one activity task (section 7.4).
	PollActivityTask(ctx context.Context, in dispatch.PollRequest) (execution.ClaimedActivity, error)
	// CompleteActivity records one activity completion by token.
	CompleteActivity(ctx context.Context, in execution.ActivityCompleteRequest) error
	// FailActivity records one activity failure by token.
	FailActivity(ctx context.Context, in execution.ActivityFailRequest) error
	// RecordHeartbeat stores heartbeat details by token.
	RecordHeartbeat(ctx context.Context, in execution.HeartbeatRequest) (execution.HeartbeatResponse, error)
	// RecordHeartbeatByID stores heartbeat details by ID.
	RecordHeartbeatByID(ctx context.Context, in execution.HeartbeatByIDRequest) (execution.HeartbeatResponse, error)
	// CompleteActivityByID completes one activity by ID.
	CompleteActivityByID(ctx context.Context, in execution.ActivityCompleteByIDRequest) error
	// FailActivityByID fails one activity by ID.
	FailActivityByID(ctx context.Context, in execution.ActivityFailByIDRequest) error
	// CancelActivity requests cancellation by token.
	CancelActivity(ctx context.Context, in execution.CancelActivityRequest) error
	// CancelActivityByID requests cancellation by ID.
	CancelActivityByID(ctx context.Context, in execution.CancelActivityByIDRequest) error
}

// WorkerNamespaces resolves namespace names for the handler.
type WorkerNamespaces interface {
	DescribeNamespace(ctx context.Context, name string) (administration.Namespace, error)
}

// WorkerHandler implements the generated WorkerServiceHandler
// (section 8): thin wire<->engine translation for the workflow-task
// lifecycle (section 7.2 steps 1-2, 4, 6). PollActivityTasks and
// the registry/settings/heartbeat RPCs land with their milestones
// and return CodeUnimplemented honestly.
type WorkerHandler struct {
	Worker WorkerPort
	Admin  WorkerNamespaces
}

// PollWorkflowTasks long-polls one workflow task queue (section
// 7.2 step 1): an empty poll returns the empty response (no token)
// rather than an error, matching long-poll semantics.
func (h WorkerHandler) PollWorkflowTasks(ctx context.Context, req *chronos.PollWorkflowTasksRequest) (*chronos.PollWorkflowTasksResponse, error) {
	if _, err := RequireKey(ctx, req.GetNamespace(), "worker"); err != nil {
		return nil, err
	}
	ns, err := h.Admin.DescribeNamespace(ctx, req.GetNamespace())
	if err != nil {
		return nil, AdminError(err)
	}
	timeout := time.Duration(req.GetTimeoutSeconds()) * time.Second
	claimed, err := h.Worker.PollWorkflowTask(ctx, dispatch.PollRequest{
		NamespaceID: ns.ID, Queue: req.GetQueue(),
		Identity: req.GetWorkerIdentity(), Timeout: timeout,
	})
	if err != nil {
		if errors.Is(err, dispatch.ErrPollTimeout) {
			return &chronos.PollWorkflowTasksResponse{}, nil
		}
		return nil, WorkerError(err)
	}
	history := make([]*chronos.Payload, 0, len(claimed.History))
	for _, event := range claimed.History {
		history = append(history, &chronos.Payload{
			Data: event.Data,
			Metadata: map[string]string{
				"event_type":    event.Type,
				"event_id":      fmt.Sprint(event.EventID),
				"event_time_ns": fmt.Sprint(event.Timestamp.UnixNano()),
			},
		})
	}
	resp := &chronos.PollWorkflowTasksResponse{
		TaskToken:          claimed.Token,
		Namespace:          req.GetNamespace(),
		WorkflowId:         claimed.WorkflowID,
		RunId:              claimed.RunID.String(),
		ScheduledEventId:   claimed.ScheduledEventID,
		StartedEventId:     claimed.StartedEventID,
		Attempt:            claimed.Attempt,
		HistoryEvents:      history,
		TaskTimeoutSeconds: int64(claimed.TaskTimeoutSeconds),
		QueryOnly:          claimed.QueryOnly,
	}
	if claimed.QueryID != "" {
		resp.QueryId = claimed.QueryID
		resp.QueryType = claimed.QueryType
		resp.QueryInput = &chronos.Payload{Data: claimed.QueryInput}
	}
	for _, delivery := range claimed.Updates {
		resp.Updates = append(resp.Updates, &chronos.UpdateDelivery{
			UpdateId: delivery.UpdateID, Name: delivery.Name,
			Input: &chronos.Payload{Data: delivery.Input},
		})
	}
	return resp, nil
}

// CompleteQueryTask records one query answer from a worker
// (section 7.6); no history event is written.
func (h WorkerHandler) CompleteQueryTask(ctx context.Context, req *chronos.CompleteQueryTaskRequest) (*chronos.CompleteQueryTaskResponse, error) {
	if _, ok := VerifiedKeyFromContext(ctx); !ok {
		return nil, connect.NewError(connect.CodeUnauthenticated, "missing verified identity")
	}
	if err := h.Worker.CompleteQueryTask(ctx, execution.CompleteQueryRequest{
		Token: req.GetTaskToken(), QueryID: req.GetQueryId(),
		Answer:         req.GetAnswer().GetData(),
		AnswerMetadata: req.GetAnswer().GetMetadata(),
		Failure:        req.GetFailure().GetData(),
	}); err != nil {
		return nil, WorkerError(err)
	}
	return &chronos.CompleteQueryTaskResponse{}, nil
}

// CompleteWorkflowTask applies one worker completion (section 7.2
// step 4): token + db_version precondition, ordered atomic
// commands. A stale token is FailedPrecondition (I6).
func (h WorkerHandler) CompleteWorkflowTask(ctx context.Context, req *chronos.CompleteWorkflowTaskRequest) (*chronos.CompleteWorkflowTaskResponse, error) {
	if _, ok := VerifiedKeyFromContext(ctx); !ok {
		return nil, connect.NewError(connect.CodeUnauthenticated, "missing verified identity")
	}
	commands := make([]execution.Command, 0, len(req.GetCommands()))
	for _, command := range req.GetCommands() {
		commands = append(commands, execution.Command{
			Kind:     command.GetKind(),
			Result:   command.GetResult().GetData(),
			Failure:  command.GetFailure().GetData(),
			UpdateID: command.GetUpdateId(),
			Outcome:  command.GetOutcome(),
		})
	}
	if err := h.Worker.CompleteWorkflowTask(ctx, execution.CompleteRequest{
		Token:             req.GetTaskToken(),
		ExpectedDbVersion: req.GetExpectedDbVersion(),
		Commands:          commands,
	}); err != nil {
		return nil, WorkerError(err)
	}
	return &chronos.CompleteWorkflowTaskResponse{}, nil
}

// FailWorkflowTask records a workflow-task failure (section 7.2.6).
func (h WorkerHandler) FailWorkflowTask(ctx context.Context, req *chronos.FailWorkflowTaskRequest) (*chronos.FailWorkflowTaskResponse, error) {
	if _, ok := VerifiedKeyFromContext(ctx); !ok {
		return nil, connect.NewError(connect.CodeUnauthenticated, "missing verified identity")
	}
	if err := h.Worker.FailWorkflowTask(ctx, execution.FailRequest{
		Token: req.GetTaskToken(), Cause: req.GetCause(),
	}); err != nil {
		return nil, WorkerError(err)
	}
	return &chronos.FailWorkflowTaskResponse{}, nil
}

// TimeoutWorkflowTask records a workflow-task timeout (section
// 7.2.6).
func (h WorkerHandler) TimeoutWorkflowTask(ctx context.Context, req *chronos.TimeoutWorkflowTaskRequest) (*chronos.TimeoutWorkflowTaskResponse, error) {
	if _, ok := VerifiedKeyFromContext(ctx); !ok {
		return nil, connect.NewError(connect.CodeUnauthenticated, "missing verified identity")
	}
	if err := h.Worker.TimeoutWorkflowTask(ctx, execution.TimeoutRequest{
		Token: req.GetTaskToken(),
	}); err != nil {
		return nil, WorkerError(err)
	}
	return &chronos.TimeoutWorkflowTaskResponse{}, nil
}

// DescribeTaskQueue returns one queue's stats core (Q02, section
// 7.15).
func (h WorkerHandler) DescribeTaskQueue(ctx context.Context, req *chronos.DescribeTaskQueueRequest) (*chronos.DescribeTaskQueueResponse, error) {
	if _, err := RequireKey(ctx, req.GetNamespace(), "read"); err != nil {
		return nil, err
	}
	ns, err := h.Admin.DescribeNamespace(ctx, req.GetNamespace())
	if err != nil {
		return nil, AdminError(err)
	}
	kind := req.GetKind()
	if kind == "" {
		kind = "workflow"
	}
	desc, err := h.Worker.DescribeTaskQueue(ctx, dispatch.DescribeRequest{
		NamespaceID: ns.ID, Queue: req.GetQueue(), Kind: kind,
	})
	if err != nil {
		return nil, WorkerError(err)
	}
	pollers := make([]*chronos.PollerSample, 0, len(desc.Pollers))
	for _, poller := range desc.Pollers {
		pollers = append(pollers, &chronos.PollerSample{
			Identity:             poller.Identity,
			LastPollEpochNanos:   poller.LastPollAt.UnixNano(),
			LastAccessEpochNanos: poller.LastAccessAt.UnixNano(),
		})
	}
	return &chronos.DescribeTaskQueueResponse{
		Queue:                desc.Queue,
		Kind:                 desc.Kind,
		Pollers:              pollers,
		BacklogCount:         desc.BacklogCount,
		OldestTaskAgeSeconds: desc.OldestTaskAgeSeconds,
		AddRatePerSec:        desc.AddRatePerSec,
		DispatchRatePerSec:   desc.DispatchRatePerSec,
		BacklogIncreaseRate:  desc.BacklogIncreaseRate,
	}, nil
}

// PollActivityTasks long-polls one activity task queue
// (section 7.4): an empty poll returns the empty response.
func (h WorkerHandler) PollActivityTasks(ctx context.Context, req *chronos.PollActivityTasksRequest) (*chronos.PollActivityTasksResponse, error) {
	if _, err := RequireKey(ctx, req.GetNamespace(), "worker"); err != nil {
		return nil, err
	}
	ns, err := h.Admin.DescribeNamespace(ctx, req.GetNamespace())
	if err != nil {
		return nil, AdminError(err)
	}
	timeout := time.Duration(req.GetTimeoutSeconds()) * time.Second
	claimed, err := h.Worker.PollActivityTask(ctx, dispatch.PollRequest{
		NamespaceID: ns.ID, Queue: req.GetQueue(),
		Identity: req.GetWorkerIdentity(), Timeout: timeout,
	})
	if err != nil {
		if errors.Is(err, dispatch.ErrPollTimeout) {
			return &chronos.PollActivityTasksResponse{}, nil
		}
		return nil, WorkerError(err)
	}
	return &chronos.PollActivityTasksResponse{
		TaskToken:             claimed.Token,
		Namespace:             req.GetNamespace(),
		WorkflowId:            claimed.WorkflowID,
		RunId:                 claimed.RunID.String(),
		ActivityId:            claimed.ActivityID,
		ActivityType:          claimed.ActivityType,
		ScheduledEventId:      claimed.ScheduledEventID,
		StartedEventId:        claimed.StartedEventID,
		Attempt:               claimed.Attempt,
		Input:                 &chronos.Payload{Data: claimed.Input},
		StartToCloseTimeoutNs: claimed.StartToCloseNs,
		HeartbeatDetails:      &chronos.Payload{Data: claimed.HeartbeatDetails},
		HeartbeatTimeoutNs:    claimed.HeartbeatTimeoutNs,
	}, nil
}

// CompleteActivity applies one activity completion by token
// (I6; stale tokens are FailedPrecondition).
func (h WorkerHandler) CompleteActivity(ctx context.Context, req *chronos.CompleteActivityRequest) (*chronos.CompleteActivityResponse, error) {
	if _, ok := VerifiedKeyFromContext(ctx); !ok {
		return nil, connect.NewError(connect.CodeUnauthenticated, "missing verified identity")
	}
	if err := h.Worker.CompleteActivity(ctx, execution.ActivityCompleteRequest{
		Token: req.GetTaskToken(), Result: req.GetResult().GetData(),
	}); err != nil {
		return nil, WorkerError(err)
	}
	return &chronos.CompleteActivityResponse{}, nil
}

// FailActivity applies one activity failure by token.
func (h WorkerHandler) FailActivity(ctx context.Context, req *chronos.FailActivityRequest) (*chronos.FailActivityResponse, error) {
	if _, ok := VerifiedKeyFromContext(ctx); !ok {
		return nil, connect.NewError(connect.CodeUnauthenticated, "missing verified identity")
	}
	if err := h.Worker.FailActivity(ctx, execution.ActivityFailRequest{
		Token: req.GetTaskToken(), Failure: req.GetFailure().GetData(),
		FailureType: req.GetFailureType(),
	}); err != nil {
		return nil, WorkerError(err)
	}
	return &chronos.FailActivityResponse{}, nil
}

// RecordHeartbeat stores heartbeat details for the token's
// running attempt and returns the cancel/paused flags.
func (h WorkerHandler) RecordHeartbeat(ctx context.Context, req *chronos.RecordHeartbeatRequest) (*chronos.RecordHeartbeatResponse, error) {
	if _, ok := VerifiedKeyFromContext(ctx); !ok {
		return nil, connect.NewError(connect.CodeUnauthenticated, "missing verified identity")
	}
	response, err := h.Worker.RecordHeartbeat(ctx, execution.HeartbeatRequest{
		Token: req.GetTaskToken(), Details: req.GetDetails().GetData(),
	})
	if err != nil {
		return nil, WorkerError(err)
	}
	return &chronos.RecordHeartbeatResponse{
		CancelRequested: response.CancelRequested,
		Paused:          response.Paused,
	}, nil
}

// RecordHeartbeatById stores heartbeat details addressed by
// workflow and activity ID.
func (h WorkerHandler) RecordHeartbeatById(ctx context.Context, req *chronos.RecordHeartbeatByIdRequest) (*chronos.RecordHeartbeatByIdResponse, error) {
	if _, err := RequireKey(ctx, req.GetNamespace(), "worker"); err != nil {
		return nil, err
	}
	ns, err := h.Admin.DescribeNamespace(ctx, req.GetNamespace())
	if err != nil {
		return nil, AdminError(err)
	}
	response, err := h.Worker.RecordHeartbeatByID(ctx, execution.HeartbeatByIDRequest{
		NamespaceID: ns.ID, WorkflowID: req.GetWorkflowId(),
		ActivityID: req.GetActivityId(), Details: req.GetDetails().GetData(),
	})
	if err != nil {
		return nil, WorkerError(err)
	}
	return &chronos.RecordHeartbeatByIdResponse{
		CancelRequested: response.CancelRequested,
		Paused:          response.Paused,
	}, nil
}

// CompleteActivityById completes one open activity addressed
// by workflow/activity ID (optional run ID).
func (h WorkerHandler) CompleteActivityById(ctx context.Context, req *chronos.CompleteActivityByIdRequest) (*chronos.CompleteActivityByIdResponse, error) {
	if _, err := RequireKey(ctx, req.GetNamespace(), "worker"); err != nil {
		return nil, err
	}
	ns, err := h.Admin.DescribeNamespace(ctx, req.GetNamespace())
	if err != nil {
		return nil, AdminError(err)
	}
	var runID uuid.UUID
	if req.GetRunId() != "" {
		parsed, parseErr := uuid.Parse(req.GetRunId())
		if parseErr != nil {
			return nil, connect.NewError(connect.CodeInvalidArgument, "invalid run_id")
		}
		runID = parsed
	}
	if err := h.Worker.CompleteActivityByID(ctx, execution.ActivityCompleteByIDRequest{
		NamespaceID: ns.ID, WorkflowID: req.GetWorkflowId(),
		ActivityID: req.GetActivityId(), RunID: runID,
		Result: req.GetResult().GetData(),
	}); err != nil {
		return nil, WorkerError(err)
	}
	return &chronos.CompleteActivityByIdResponse{}, nil
}

// FailActivityById fails one open activity addressed by
// workflow/activity ID through the retry policy.
func (h WorkerHandler) FailActivityById(ctx context.Context, req *chronos.FailActivityByIdRequest) (*chronos.FailActivityByIdResponse, error) {
	if _, err := RequireKey(ctx, req.GetNamespace(), "worker"); err != nil {
		return nil, err
	}
	ns, err := h.Admin.DescribeNamespace(ctx, req.GetNamespace())
	if err != nil {
		return nil, AdminError(err)
	}
	var runID uuid.UUID
	if req.GetRunId() != "" {
		parsed, parseErr := uuid.Parse(req.GetRunId())
		if parseErr != nil {
			return nil, connect.NewError(connect.CodeInvalidArgument, "invalid run_id")
		}
		runID = parsed
	}
	if err := h.Worker.FailActivityByID(ctx, execution.ActivityFailByIDRequest{
		NamespaceID: ns.ID, WorkflowID: req.GetWorkflowId(),
		ActivityID: req.GetActivityId(), RunID: runID,
		Failure: req.GetFailure().GetData(), FailureType: req.GetFailureType(),
	}); err != nil {
		return nil, WorkerError(err)
	}
	return &chronos.FailActivityByIdResponse{}, nil
}

// CancelActivity requests cancellation for the token's open
// activity (at most once per activity, section 7.4).
func (h WorkerHandler) CancelActivity(ctx context.Context, req *chronos.CancelActivityRequest) (*chronos.CancelActivityResponse, error) {
	if _, ok := VerifiedKeyFromContext(ctx); !ok {
		return nil, connect.NewError(connect.CodeUnauthenticated, "missing verified identity")
	}
	if err := h.Worker.CancelActivity(ctx, execution.CancelActivityRequest{
		Token: req.GetTaskToken(), WaitForCancellation: req.GetWaitForCancellation(),
	}); err != nil {
		return nil, WorkerError(err)
	}
	return &chronos.CancelActivityResponse{}, nil
}

// CancelActivityById requests cancellation for one open
// activity addressed by workflow/activity ID.
func (h WorkerHandler) CancelActivityById(ctx context.Context, req *chronos.CancelActivityByIdRequest) (*chronos.CancelActivityByIdResponse, error) {
	if _, err := RequireKey(ctx, req.GetNamespace(), "worker"); err != nil {
		return nil, err
	}
	ns, err := h.Admin.DescribeNamespace(ctx, req.GetNamespace())
	if err != nil {
		return nil, AdminError(err)
	}
	var runID uuid.UUID
	if req.GetRunId() != "" {
		parsed, parseErr := uuid.Parse(req.GetRunId())
		if parseErr != nil {
			return nil, connect.NewError(connect.CodeInvalidArgument, "invalid run_id")
		}
		runID = parsed
	}
	if err := h.Worker.CancelActivityByID(ctx, execution.CancelActivityByIDRequest{
		NamespaceID: ns.ID, WorkflowID: req.GetWorkflowId(),
		ActivityID: req.GetActivityId(), RunID: runID,
		WaitForCancellation: req.GetWaitForCancellation(),
	}); err != nil {
		return nil, WorkerError(err)
	}
	return &chronos.CancelActivityByIdResponse{}, nil
}

// WorkerError translates engine/dispatch sentinels to wire codes
// at the gateway boundary (section 18.4): stale tokens and dropped
// later-attempt failures are FailedPrecondition/InvalidArgument
// per section 7.2.6; invalid commands carry their cause.
func WorkerError(err error) error {
	switch {
	case errors.Is(err, execution.ErrStaleToken):
		return connect.NewError(connect.CodeFailedPrecondition, "stale workflow task token")
	case errors.Is(err, execution.ErrStaleActivityToken):
		return connect.NewError(connect.CodeFailedPrecondition, "stale activity task token")
	case errors.Is(err, execution.ErrWorkflowTaskAttemptDropped):
		return connect.NewError(connect.CodeInvalidArgument, "workflow task failure dropped on later attempt")
	case errors.Is(err, execution.ErrInvalidToken):
		return connect.NewError(connect.CodeInvalidArgument, "invalid workflow task token")
	case errors.Is(err, execution.ErrInvalidCommand):
		return connect.NewError(connect.CodeInvalidArgument, err.Error())
	case errors.Is(err, execution.ErrQueryNotFound):
		return connect.NewError(connect.CodeFailedPrecondition, "query not found")
	case errors.Is(err, administration.ErrNamespaceNotFound), errors.Is(err, execution.ErrNamespaceNotFound):
		return connect.NewError(connect.CodeNotFound, "namespace not found")
	case errors.Is(err, persistence.ErrNilContext):
		return connect.NewError(connect.CodeInvalidArgument, "context must not be nil")
	default:
		return connect.Errorf(connect.CodeInternal, "internal error")
	}
}
