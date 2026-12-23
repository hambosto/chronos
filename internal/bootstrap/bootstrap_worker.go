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
