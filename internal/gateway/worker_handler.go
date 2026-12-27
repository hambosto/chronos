package gateway

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"uuid"

	"connectrpc.com/connect/v2"

	"github.com/hambosto/chronos/api/chronos"
	"github.com/hambosto/chronos/internal/administration"
	"github.com/hambosto/chronos/internal/dispatch"
	"github.com/hambosto/chronos/internal/execution"
	"github.com/hambosto/chronos/internal/persistence"
)

// Stream event attribute keys (section 8 subscription payload).
const (
	EventTypeKey   = "event_type"
	EventIDKey     = "event_id"
	EventTimeNsKey = "event_time_ns"
)

// WorkflowTaskPort is the gateway's consumer-declared port for the
// workflow-task RPC surface (section 18.2): one narrow interface
// per responsibility, never one giant worker interface.
type WorkflowTaskPort interface {
	// PollWorkflowTask long-polls one workflow task from a queue.
	PollWorkflowTask(ctx context.Context, in dispatch.PollRequest) (execution.ClaimedTask, error)
	// CompleteWorkflowTask applies one completion (I4/I6).
	CompleteWorkflowTask(ctx context.Context, in execution.CompleteRequest) error
	// FailWorkflowTask records a task failure and reschedules.
	FailWorkflowTask(ctx context.Context, in execution.FailRequest) error
	// TimeoutWorkflowTask records a task timeout and reschedules.
	TimeoutWorkflowTask(ctx context.Context, in execution.TimeoutRequest) error
	// CompleteQueryTask records one worker query answer.
	CompleteQueryTask(ctx context.Context, in *execution.CompleteQueryRequest) error
}

// ActivityTaskPort is the worker's activity RPC surface (§7.4):
// claim, report, heartbeat, and control by token or by ID.
type ActivityTaskPort interface {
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
	CompleteActivityByID(ctx context.Context, in *execution.ActivityCompleteByIDRequest) error
	// FailActivityByID fails one activity by ID.
	FailActivityByID(ctx context.Context, in *execution.ActivityFailByIDRequest) error
	// CancelActivity requests cancellation by token.
	CancelActivity(ctx context.Context, in execution.CancelActivityRequest) error
	// CancelActivityByID requests cancellation by ID.
	CancelActivityByID(ctx context.Context, in execution.CancelActivityByIDRequest) error
}

// QueueStatsPort is the task-queue describe surface (Q02, §7.15).
type QueueStatsPort interface {
	// DescribeTaskQueue returns one queue's stats core (Q02).
	DescribeTaskQueue(ctx context.Context, in execution.DescribeQueueRequest) (execution.QueueDescription, error)
}

// WorkerHandler implements the generated WorkerServiceHandler
// (section 8): thin wire<->engine translation for the workflow-task
// lifecycle (section 7.2 steps 1-2, 4, 6). PollActivityTasks and
// the registry/settings/heartbeat RPCs land with their milestones
// and return CodeUnimplemented honestly.
type WorkerHandler struct {
	WorkflowTasks WorkflowTaskPort
	ActivityTasks ActivityTaskPort
	QueueStats    QueueStatsPort
	Admin         NamespaceResolver
}

// PollWorkflowTasks long-polls one workflow task queue (section
// 7.2 step 1): an empty poll returns the empty response (no token)
// rather than an error, matching long-poll semantics.
func (h WorkerHandler) PollWorkflowTasks(ctx context.Context, req *chronos.PollWorkflowTasksRequest) (*chronos.PollWorkflowTasksResponse, error) {
	if _, err := RequireKey(ctx, req.GetNamespace(), "worker"); err != nil {
		return nil, err
	}
	namespace, err := h.Admin.DescribeNamespace(WithNamespaceName(ctx, req.GetNamespace()), req.GetNamespace())
	if err != nil {
		return nil, AdminError(ctx, err)
	}
	timeout := time.Duration(req.GetTimeoutSeconds()) * time.Second
	claimed, err := h.WorkflowTasks.PollWorkflowTask(ctx, dispatch.PollRequest{
		NamespaceID: namespace.ID,
		Queue:       req.GetQueue(),
		Identity:    req.GetWorkerIdentity(),
		Timeout:     timeout,
	})
	if err != nil {
		if errors.Is(err, dispatch.ErrPollTimeout) {
			return &chronos.PollWorkflowTasksResponse{}, nil
		}
		return nil, WorkerError(err)
	}
	history := make([]*chronos.Payload, 0, len(claimed.History))
	for idx := range claimed.History {
		history = append(history, &chronos.Payload{
			Data: claimed.History[idx].Data,
			Metadata: map[string]string{
				EventTypeKey:   claimed.History[idx].Type,
				EventIDKey:     fmt.Sprint(claimed.History[idx].EventID),
				EventTimeNsKey: fmt.Sprint(claimed.History[idx].Timestamp.UnixNano()),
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
		TaskTimeoutSeconds: int64(execution.StartedTimeout(&claimed).Seconds()),
		QueryOnly:          claimed.QueryOnly,
	}
	if claimed.QueryID != "" {
		resp.QueryId = claimed.QueryID
		resp.QueryType = claimed.QueryType
		resp.QueryInput = &chronos.Payload{Data: claimed.QueryInput}
	}
	for _, delivery := range claimed.Updates {
		resp.Updates = append(resp.Updates, &chronos.UpdateDelivery{
			UpdateId: delivery.UpdateID,
			Name:     delivery.Name,
			Input:    &chronos.Payload{Data: delivery.Input},
		})
	}
	return resp, nil
}

// RequireWorkerForToken authorizes a token-carrying worker
// call: the key must hold the worker permission in the
// token's namespace (resolved by ID through the admin port).
// Malformed tokens fail InvalidArgument. Token-only handlers
// previously checked key presence only — any valid key could
// complete tasks with a leaked token.
func (h WorkerHandler) RequireWorkerForToken(ctx context.Context, token []byte, workflow bool) error {
	key, ok := VerifiedKeyFromContext(ctx)
	if !ok {
		return connect.NewError(connect.CodeUnauthenticated, "missing verified identity")
	}
	var namespaceID uuid.UUID
	if workflow {
		decoded, err := execution.DecodeWorkflowTaskToken(token)
		if err != nil {
			return connect.NewError(connect.CodeInvalidArgument, "invalid task token")
		}
		namespaceID = decoded.NamespaceID
	} else {
		decoded, err := execution.DecodeActivityTaskToken(token)
		if err != nil {
			return connect.NewError(connect.CodeInvalidArgument, "invalid task token")
		}
		namespaceID = decoded.NamespaceID
	}
	if namespaceID == (uuid.UUID{}) {
		return connect.NewError(connect.CodeInvalidArgument, "invalid task token")
	}
	if h.Admin == nil {
		return connect.NewError(connect.CodeUnauthenticated, "missing verified identity")
	}
	ns, err := h.Admin.DescribeNamespaceByID(ctx, namespaceID)
	if err != nil {
		return AdminError(ctx, err)
	}
	if err := key.RequireNamespace(ns.Name, "worker"); err != nil {
		return err
	}
	return nil
}

// CompleteQueryTask records one query answer from a worker
// (section 7.6); no history event is written.
func (h WorkerHandler) CompleteQueryTask(ctx context.Context, req *chronos.CompleteQueryTaskRequest) (*chronos.CompleteQueryTaskResponse, error) {
	if _, ok := VerifiedKeyFromContext(ctx); !ok {
		return nil, fmt.Errorf("complete query task: %w", connect.NewError(connect.CodeUnauthenticated, "missing verified identity"))
	}
	if err := h.RequireWorkerForToken(ctx, req.GetTaskToken(), true); err != nil {
		return nil, err
	}
	if err := h.WorkflowTasks.CompleteQueryTask(ctx, &execution.CompleteQueryRequest{
		Token:          req.GetTaskToken(),
		QueryID:        req.GetQueryId(),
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
	if err := h.RequireWorkerForToken(ctx, req.GetTaskToken(), true); err != nil {
		return nil, err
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
	if err := h.WorkflowTasks.CompleteWorkflowTask(ctx, execution.CompleteRequest{
		Token:             req.GetTaskToken(),
		ExpectedDBVersion: req.GetExpectedDbVersion(),
		Commands:          commands,
	}); err != nil {
		return nil, WorkerError(err)
	}
	return &chronos.CompleteWorkflowTaskResponse{}, nil
}

// FailWorkflowTask records a workflow-task failure (section 7.2.6).
func (h WorkerHandler) FailWorkflowTask(ctx context.Context, req *chronos.FailWorkflowTaskRequest) (*chronos.FailWorkflowTaskResponse, error) {
	if err := h.RequireWorkerForToken(ctx, req.GetTaskToken(), true); err != nil {
		return nil, err
	}
	if err := h.WorkflowTasks.FailWorkflowTask(ctx, execution.FailRequest{
		Token: req.GetTaskToken(),
		Cause: req.GetCause(),
	}); err != nil {
		return nil, WorkerError(err)
	}
	return &chronos.FailWorkflowTaskResponse{}, nil
}

// TimeoutWorkflowTask records a workflow-task timeout (section
// 7.2.6).
func (h WorkerHandler) TimeoutWorkflowTask(ctx context.Context, req *chronos.TimeoutWorkflowTaskRequest) (*chronos.TimeoutWorkflowTaskResponse, error) {
	if err := h.RequireWorkerForToken(ctx, req.GetTaskToken(), true); err != nil {
		return nil, err
	}
	if err := h.WorkflowTasks.TimeoutWorkflowTask(ctx, execution.TimeoutRequest{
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
	if err := RequireNamespaceName(req.GetNamespace()); err != nil {
		return nil, err
	}
	namespace, err := h.Admin.DescribeNamespace(WithNamespaceName(ctx, req.GetNamespace()), req.GetNamespace())
	if err != nil {
		return nil, AdminError(ctx, err)
	}
	kind := req.GetKind()
	kind = cmp.Or(kind, "workflow")
	desc, err := h.QueueStats.DescribeTaskQueue(ctx, execution.DescribeQueueRequest{
		NamespaceID: namespace.ID,
		Queue:       req.GetQueue(),
		Kind:        kind,
	})
	if err != nil {
		return nil, WorkerError(err)
	}
	Pollers := make([]*chronos.PollerSample, 0, len(desc.Pollers))
	for _, poller := range desc.Pollers {
		Pollers = append(Pollers, &chronos.PollerSample{
			Identity:             poller.Identity,
			LastPollEpochNanos:   poller.LastPollAt.UnixNano(),
			LastAccessEpochNanos: poller.LastAccessAt.UnixNano(),
		})
	}
	return &chronos.DescribeTaskQueueResponse{
		Queue:                desc.Queue,
		Kind:                 desc.Kind,
		Pollers:              Pollers,
		BacklogCount:         desc.BacklogCount,
		OldestTaskAgeSeconds: desc.OldestTaskAgeSeconds,
		AddRatePerSec:        desc.AddRatePerSec,
		DispatchRatePerSec:   desc.DispatchRatePerSec,
		BacklogIncreaseRate:  desc.BacklogIncreaseRate,
	}, nil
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
	case errors.Is(err, execution.ErrLimitExceeded):
		// Interim mapping (complete paths convert oversize to a
		// recorded failure before this point; identifier limits
		// surface here): identifier-too-long is InvalidArgument
		// upstream, payloads keep ResourceExhausted.
		if strings.Contains(err.Error(), "IdentifierTooLong") {
			return connect.NewError(connect.CodeInvalidArgument, err.Error())
		}
		return Exhausted("PayloadsTooLarge", err.Error())
	case errors.Is(err, administration.ErrNamespaceNotFound), errors.Is(err, execution.ErrNamespaceNotFound):
		return connect.NewError(connect.CodeNotFound, "namespace not found")
	case errors.Is(err, persistence.ErrNilContext):
		return connect.NewError(connect.CodeInvalidArgument, "context must not be nil")
	default:
		return connect.Errorf(connect.CodeInternal, "internal error")
	}
}
