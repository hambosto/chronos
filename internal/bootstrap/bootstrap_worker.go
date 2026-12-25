package bootstrap

import (
	"context"
	"fmt"

	"github.com/hambosto/chronos/internal/dispatch"
	"github.com/hambosto/chronos/internal/execution"
)

// WorkerAdapter composes the dispatcher's poll surface with the
// engine's completion surface into the gateway's three worker
// ports — WorkflowTaskPort, ActivityTaskPort, and QueueStatsPort
// (section 18.2, one narrow interface per responsibility):
// bootstrap is the only concrete-wiring site (section 17.1), so
// the composition lives here, not in a slice.
type WorkerAdapter struct {
	Dispatcher *dispatch.Service
	Engine     *execution.Service
}

// PollWorkflowTask long-polls through the dispatcher.
func (a WorkerAdapter) PollWorkflowTask(ctx context.Context, in dispatch.PollRequest) (execution.ClaimedTask, error) {
	claimed, err := a.Dispatcher.PollWorkflowTask(ctx, in)
	if err != nil {
		return execution.ClaimedTask{}, fmt.Errorf("bootstrap: poll workflow task: %w", err)
	}
	return claimed, nil
}

// PollActivityTask long-polls activities through the dispatcher.
func (a WorkerAdapter) PollActivityTask(ctx context.Context, in dispatch.PollRequest) (execution.ClaimedActivity, error) {
	claimed, err := a.Dispatcher.PollActivityTasks(ctx, in)
	if err != nil {
		return execution.ClaimedActivity{}, fmt.Errorf("bootstrap: poll activity task: %w", err)
	}
	return claimed, nil
}

// CompleteActivity completes one activity through the engine.
func (a WorkerAdapter) CompleteActivity(ctx context.Context, in execution.ActivityCompleteRequest) error {
	if err := a.Engine.CompleteActivity(ctx, in); err != nil {
		return fmt.Errorf("bootstrap: complete activity: %w", err)
	}
	return nil
}

// FailActivity fails one activity through the engine.
func (a WorkerAdapter) FailActivity(ctx context.Context, in execution.ActivityFailRequest) error {
	if err := a.Engine.FailActivity(ctx, in); err != nil {
		return fmt.Errorf("bootstrap: fail activity: %w", err)
	}
	return nil
}

// RecordHeartbeat stores heartbeat details through the engine.
func (a WorkerAdapter) RecordHeartbeat(ctx context.Context, in execution.HeartbeatRequest) (execution.HeartbeatResponse, error) {
	resp, err := a.Engine.RecordHeartbeat(ctx, in)
	if err != nil {
		return execution.HeartbeatResponse{}, fmt.Errorf("bootstrap: record heartbeat: %w", err)
	}
	return resp, nil
}

// RecordHeartbeatByID stores heartbeat details by ID through
// the engine.
func (a WorkerAdapter) RecordHeartbeatByID(ctx context.Context, in execution.HeartbeatByIDRequest) (execution.HeartbeatResponse, error) {
	resp, err := a.Engine.RecordHeartbeatByID(ctx, in)
	if err != nil {
		return execution.HeartbeatResponse{}, fmt.Errorf("bootstrap: record heartbeat by id: %w", err)
	}
	return resp, nil
}

// CompleteActivityByID completes one activity by ID through
// the engine.
func (a WorkerAdapter) CompleteActivityByID(ctx context.Context, in *execution.ActivityCompleteByIDRequest) error {
	if err := a.Engine.CompleteActivityByID(ctx, in); err != nil {
		return fmt.Errorf("bootstrap: complete activity by id: %w", err)
	}
	return nil
}

// FailActivityByID fails one activity by ID through the engine.
func (a WorkerAdapter) FailActivityByID(ctx context.Context, in *execution.ActivityFailByIDRequest) error {
	if err := a.Engine.FailActivityByID(ctx, in); err != nil {
		return fmt.Errorf("bootstrap: fail activity by id: %w", err)
	}
	return nil
}

// CancelActivity requests cancellation through the engine.
func (a WorkerAdapter) CancelActivity(ctx context.Context, in execution.CancelActivityRequest) error {
	if err := a.Engine.CancelActivity(ctx, in); err != nil {
		return fmt.Errorf("bootstrap: cancel activity: %w", err)
	}
	return nil
}

// CancelActivityByID requests cancellation by ID through the
// engine.
func (a WorkerAdapter) CancelActivityByID(ctx context.Context, in execution.CancelActivityByIDRequest) error {
	if err := a.Engine.CancelActivityByID(ctx, in); err != nil {
		return fmt.Errorf("bootstrap: cancel activity by id: %w", err)
	}
	return nil
}

// DescribeTaskQueue reads stats through the dispatcher.
func (a WorkerAdapter) DescribeTaskQueue(ctx context.Context, in execution.DescribeQueueRequest) (execution.QueueDescription, error) {
	desc, err := a.Dispatcher.DescribeTaskQueue(ctx, in)
	if err != nil {
		return execution.QueueDescription{}, fmt.Errorf("bootstrap: describe task queue: %w", err)
	}
	return desc, nil
}

// CompleteWorkflowTask applies a completion through the engine.
func (a WorkerAdapter) CompleteWorkflowTask(ctx context.Context, in execution.CompleteRequest) error {
	if err := a.Engine.CompleteWorkflowTask(ctx, in); err != nil {
		return fmt.Errorf("bootstrap: complete workflow task: %w", err)
	}
	return nil
}

// FailWorkflowTask records a failure through the engine.
func (a WorkerAdapter) FailWorkflowTask(ctx context.Context, in execution.FailRequest) error {
	if err := a.Engine.FailWorkflowTask(ctx, in); err != nil {
		return fmt.Errorf("bootstrap: fail workflow task: %w", err)
	}
	return nil
}

// TimeoutWorkflowTask records a timeout through the engine.
func (a WorkerAdapter) TimeoutWorkflowTask(ctx context.Context, in execution.TimeoutRequest) error {
	if err := a.Engine.TimeoutWorkflowTask(ctx, in); err != nil {
		return fmt.Errorf("bootstrap: timeout workflow task: %w", err)
	}
	return nil
}

// CompleteQueryTask records one query answer through the engine.
func (a WorkerAdapter) CompleteQueryTask(ctx context.Context, in *execution.CompleteQueryRequest) error {
	if err := a.Engine.CompleteQueryTask(ctx, in); err != nil {
		return fmt.Errorf("bootstrap: complete query task: %w", err)
	}
	return nil
}
