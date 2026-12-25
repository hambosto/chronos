package bootstrap

import (
	"context"

	"github.com/hambosto/chronos/internal/dispatch"
	"github.com/hambosto/chronos/internal/execution"
)

// WorkerAdapter composes the dispatcher's poll surface with the
// engine's completion surface into the gateway's WorkerPort
// (section 18.2): bootstrap is the only concrete-wiring site
// (section 17.1), so the composition lives here, not in a slice.
type WorkerAdapter struct {
	Dispatcher *dispatch.Service
	Engine     *execution.Service
}

// PollWorkflowTask long-polls through the dispatcher.
func (a WorkerAdapter) PollWorkflowTask(ctx context.Context, in dispatch.PollRequest) (execution.ClaimedTask, error) {
	return a.Dispatcher.PollWorkflowTask(ctx, in)
}

// PollActivityTask long-polls activities through the dispatcher.
func (a WorkerAdapter) PollActivityTask(ctx context.Context, in dispatch.PollRequest) (execution.ClaimedActivity, error) {
	return a.Dispatcher.PollActivityTasks(ctx, in)
}

// CompleteActivity completes one activity through the engine.
func (a WorkerAdapter) CompleteActivity(ctx context.Context, in execution.ActivityCompleteRequest) error {
	return a.Engine.CompleteActivity(ctx, in)
}

// FailActivity fails one activity through the engine.
func (a WorkerAdapter) FailActivity(ctx context.Context, in execution.ActivityFailRequest) error {
	return a.Engine.FailActivity(ctx, in)
}

// RecordHeartbeat stores heartbeat details through the engine.
func (a WorkerAdapter) RecordHeartbeat(ctx context.Context, in execution.HeartbeatRequest) (execution.HeartbeatResponse, error) {
	return a.Engine.RecordHeartbeat(ctx, in)
}

// RecordHeartbeatByID stores heartbeat details by ID through
// the engine.
func (a WorkerAdapter) RecordHeartbeatByID(ctx context.Context, in execution.HeartbeatByIDRequest) (execution.HeartbeatResponse, error) {
	return a.Engine.RecordHeartbeatByID(ctx, in)
}

// CompleteActivityByID completes one activity by ID through
// the engine.
func (a WorkerAdapter) CompleteActivityByID(ctx context.Context, in *execution.ActivityCompleteByIDRequest) error {
	return a.Engine.CompleteActivityByID(ctx, in)
}

// FailActivityByID fails one activity by ID through the engine.
func (a WorkerAdapter) FailActivityByID(ctx context.Context, in *execution.ActivityFailByIDRequest) error {
	return a.Engine.FailActivityByID(ctx, in)
}

// CancelActivity requests cancellation through the engine.
func (a WorkerAdapter) CancelActivity(ctx context.Context, in execution.CancelActivityRequest) error {
	return a.Engine.CancelActivity(ctx, in)
}

// CancelActivityByID requests cancellation by ID through the
// engine.
func (a WorkerAdapter) CancelActivityByID(ctx context.Context, in execution.CancelActivityByIDRequest) error {
	return a.Engine.CancelActivityByID(ctx, in)
}

// DescribeTaskQueue reads stats through the dispatcher.
func (a WorkerAdapter) DescribeTaskQueue(ctx context.Context, in dispatch.DescribeRequest) (execution.QueueDescription, error) {
	return a.Dispatcher.DescribeTaskQueue(ctx, in)
}

// CompleteWorkflowTask applies a completion through the engine.
func (a WorkerAdapter) CompleteWorkflowTask(ctx context.Context, in execution.CompleteRequest) error {
	return a.Engine.CompleteWorkflowTask(ctx, in)
}

// FailWorkflowTask records a failure through the engine.
func (a WorkerAdapter) FailWorkflowTask(ctx context.Context, in execution.FailRequest) error {
	return a.Engine.FailWorkflowTask(ctx, in)
}

// TimeoutWorkflowTask records a timeout through the engine.
func (a WorkerAdapter) TimeoutWorkflowTask(ctx context.Context, in execution.TimeoutRequest) error {
	return a.Engine.TimeoutWorkflowTask(ctx, in)
}

// CompleteQueryTask records one query answer through the engine.
func (a WorkerAdapter) CompleteQueryTask(ctx context.Context, in *execution.CompleteQueryRequest) error {
	return a.Engine.CompleteQueryTask(ctx, in)
}
