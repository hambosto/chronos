package gateway

import (
	"context"
	"errors"
	"fmt"
	"time"
	"uuid"

	"connectrpc.com/connect/v2"

	"github.com/hambosto/chronos/api/chronos"
	"github.com/hambosto/chronos/internal/dispatch"
	"github.com/hambosto/chronos/internal/execution"
)

// PollActivityTasks long-polls one activity task queue
// (section 7.4): an empty poll returns the empty response.
func (h WorkerHandler) PollActivityTasks(ctx context.Context, req *chronos.PollActivityTasksRequest) (*chronos.PollActivityTasksResponse, error) {
	if _, err := RequireKey(ctx, req.GetNamespace(), "worker"); err != nil {
		return nil, err
	}
	namespace, err := h.Admin.DescribeNamespace(WithNamespaceName(ctx, req.GetNamespace()), req.GetNamespace())
	if err != nil {
		return nil, AdminError(ctx, err)
	}
	timeout := time.Duration(req.GetTimeoutSeconds()) * time.Second
	claimed, err := h.ActivityTasks.PollActivityTask(ctx, dispatch.PollRequest{
		NamespaceID: namespace.ID,
		Queue:       req.GetQueue(),
		Identity:    req.GetWorkerIdentity(),
		Timeout:     timeout,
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
	if err := h.RequireWorkerForToken(ctx, req.GetTaskToken(), false); err != nil {
		return nil, err
	}
	if err := h.ActivityTasks.CompleteActivity(ctx, execution.ActivityCompleteRequest{
		Token:  req.GetTaskToken(),
		Result: req.GetResult().GetData(),
	}); err != nil {
		return nil, WorkerError(err)
	}
	return &chronos.CompleteActivityResponse{}, nil
}

// FailActivity applies one activity failure by token.
func (h WorkerHandler) FailActivity(ctx context.Context, req *chronos.FailActivityRequest) (*chronos.FailActivityResponse, error) {
	if err := h.RequireWorkerForToken(ctx, req.GetTaskToken(), false); err != nil {
		return nil, err
	}
	if err := h.ActivityTasks.FailActivity(ctx, execution.ActivityFailRequest{
		Token:       req.GetTaskToken(),
		Failure:     req.GetFailure().GetData(),
		FailureType: req.GetFailureType(),
	}); err != nil {
		return nil, WorkerError(err)
	}
	return &chronos.FailActivityResponse{}, nil
}

// RecordHeartbeat stores heartbeat details for the token's
// running attempt and returns the cancel/paused flags.
func (h WorkerHandler) RecordHeartbeat(ctx context.Context, req *chronos.RecordHeartbeatRequest) (*chronos.RecordHeartbeatResponse, error) {
	if err := h.RequireWorkerForToken(ctx, req.GetTaskToken(), false); err != nil {
		return nil, err
	}
	response, err := h.ActivityTasks.RecordHeartbeat(ctx, execution.HeartbeatRequest{
		Token:   req.GetTaskToken(),
		Details: req.GetDetails().GetData(),
	})
	if err != nil {
		return nil, WorkerError(err)
	}
	return &chronos.RecordHeartbeatResponse{
		CancelRequested: response.CancelRequested,
		Paused:          response.Paused,
	}, nil
}

// requireActivityIDs rejects empty activity/workflow IDs on
// by-ID activity RPCs (upstream errActivityIDNotSet /
// errWorkflowIDNotSet, workflow_handler.go:1595-1605).
func requireActivityIDs(workflowID, activityID string) error {
	if activityID == "" {
		return fmt.Errorf("activity: %w", connect.NewError(connect.CodeInvalidArgument, "activity_id is required"))
	}
	if workflowID == "" {
		return fmt.Errorf("activity: %w", connect.NewError(connect.CodeInvalidArgument, "workflow_id is required"))
	}
	return nil
}

// RecordHeartbeatById stores heartbeat details addressed by
// workflow and activity ID.
func (h WorkerHandler) RecordHeartbeatById(ctx context.Context, req *chronos.RecordHeartbeatByIdRequest) (*chronos.RecordHeartbeatByIdResponse, error) { //nolint:revive,staticcheck // implements the generated handler; wire RPC names stay unchanged (DECISIONS G-015)
	if _, err := RequireKey(ctx, req.GetNamespace(), "worker"); err != nil {
		return nil, err
	}
	if err := requireActivityIDs(req.GetWorkflowId(), req.GetActivityId()); err != nil {
		return nil, err
	}
	namespace, err := h.Admin.DescribeNamespace(WithNamespaceName(ctx, req.GetNamespace()), req.GetNamespace())
	if err != nil {
		return nil, AdminError(ctx, err)
	}
	response, err := h.ActivityTasks.RecordHeartbeatByID(ctx, execution.HeartbeatByIDRequest{
		NamespaceID: namespace.ID,
		WorkflowID:  req.GetWorkflowId(),
		ActivityID:  req.GetActivityId(),
		Details:     req.GetDetails().GetData(),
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
func (h WorkerHandler) CompleteActivityById(ctx context.Context, req *chronos.CompleteActivityByIdRequest) (*chronos.CompleteActivityByIdResponse, error) { //nolint:revive,staticcheck // implements the generated handler; wire RPC names stay unchanged (DECISIONS G-015)
	if _, err := RequireKey(ctx, req.GetNamespace(), "worker"); err != nil {
		return nil, err
	}
	if err := requireActivityIDs(req.GetWorkflowId(), req.GetActivityId()); err != nil {
		return nil, err
	}
	namespace, err := h.Admin.DescribeNamespace(WithNamespaceName(ctx, req.GetNamespace()), req.GetNamespace())
	if err != nil {
		return nil, AdminError(ctx, err)
	}
	var runID uuid.UUID
	if req.GetRunId() != "" {
		parsed, parseErr := uuid.Parse(req.GetRunId())
		if parseErr != nil {
			return nil, fmt.Errorf("complete activity by id: %w", connect.NewError(connect.CodeInvalidArgument, "invalid run_id"))
		}
		runID = parsed
	}
	if err := h.ActivityTasks.CompleteActivityByID(ctx, &execution.ActivityCompleteByIDRequest{
		NamespaceID: namespace.ID,
		WorkflowID:  req.GetWorkflowId(),
		ActivityID:  req.GetActivityId(),
		RunID:       runID,
		Result:      req.GetResult().GetData(),
	}); err != nil {
		return nil, WorkerError(err)
	}
	return &chronos.CompleteActivityByIdResponse{}, nil
}

// FailActivityById fails one open activity addressed by
// workflow/activity ID through the retry policy.
func (h WorkerHandler) FailActivityById(ctx context.Context, req *chronos.FailActivityByIdRequest) (*chronos.FailActivityByIdResponse, error) { //nolint:revive,staticcheck // implements the generated handler; wire RPC names stay unchanged (DECISIONS G-015)
	if _, err := RequireKey(ctx, req.GetNamespace(), "worker"); err != nil {
		return nil, err
	}
	if err := requireActivityIDs(req.GetWorkflowId(), req.GetActivityId()); err != nil {
		return nil, err
	}
	namespace, err := h.Admin.DescribeNamespace(WithNamespaceName(ctx, req.GetNamespace()), req.GetNamespace())
	if err != nil {
		return nil, AdminError(ctx, err)
	}
	var runID uuid.UUID
	if req.GetRunId() != "" {
		parsed, parseErr := uuid.Parse(req.GetRunId())
		if parseErr != nil {
			return nil, fmt.Errorf("fail activity by id: %w", connect.NewError(connect.CodeInvalidArgument, "invalid run_id"))
		}
		runID = parsed
	}
	if err := h.ActivityTasks.FailActivityByID(ctx, &execution.ActivityFailByIDRequest{
		NamespaceID: namespace.ID,
		WorkflowID:  req.GetWorkflowId(),
		ActivityID:  req.GetActivityId(),
		RunID:       runID,
		Failure:     req.GetFailure().GetData(),
		FailureType: req.GetFailureType(),
	}); err != nil {
		return nil, WorkerError(err)
	}
	return &chronos.FailActivityByIdResponse{}, nil
}

// CancelActivity requests cancellation for the token's open
// activity (at most once per activity, section 7.4).
func (h WorkerHandler) CancelActivity(ctx context.Context, req *chronos.CancelActivityRequest) (*chronos.CancelActivityResponse, error) {
	if err := h.RequireWorkerForToken(ctx, req.GetTaskToken(), false); err != nil {
		return nil, err
	}
	if err := h.ActivityTasks.CancelActivity(ctx, execution.CancelActivityRequest{
		Token:               req.GetTaskToken(),
		WaitForCancellation: req.GetWaitForCancellation(),
	}); err != nil {
		return nil, WorkerError(err)
	}
	return &chronos.CancelActivityResponse{}, nil
}

// CancelActivityById requests cancellation for one open
// activity addressed by workflow/activity ID.
func (h WorkerHandler) CancelActivityById(ctx context.Context, req *chronos.CancelActivityByIdRequest) (*chronos.CancelActivityByIdResponse, error) { //nolint:revive,staticcheck // implements the generated handler; wire RPC names stay unchanged (DECISIONS G-015)
	if _, err := RequireKey(ctx, req.GetNamespace(), "worker"); err != nil {
		return nil, err
	}
	if err := requireActivityIDs(req.GetWorkflowId(), req.GetActivityId()); err != nil {
		return nil, err
	}
	namespace, err := h.Admin.DescribeNamespace(WithNamespaceName(ctx, req.GetNamespace()), req.GetNamespace())
	if err != nil {
		return nil, AdminError(ctx, err)
	}
	var runID uuid.UUID
	if req.GetRunId() != "" {
		parsed, parseErr := uuid.Parse(req.GetRunId())
		if parseErr != nil {
			return nil, fmt.Errorf("cancel activity by id: %w", connect.NewError(connect.CodeInvalidArgument, "invalid run_id"))
		}
		runID = parsed
	}
	if err := h.ActivityTasks.CancelActivityByID(ctx, execution.CancelActivityByIDRequest{
		NamespaceID:         namespace.ID,
		WorkflowID:          req.GetWorkflowId(),
		ActivityID:          req.GetActivityId(),
		RunID:               runID,
		WaitForCancellation: req.GetWaitForCancellation(),
	}); err != nil {
		return nil, WorkerError(err)
	}
	return &chronos.CancelActivityByIdResponse{}, nil
}
