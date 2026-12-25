package dispatch

import (
	"context"

	"github.com/hambosto/chronos/internal/execution"
	"github.com/hambosto/chronos/internal/persistence"
)

// Claimer is the dispatch slice's consumer-declared claim port
// (section 18.2): the execution engine claims one workflow task
// per short transaction (section 7.2 step 1).
type Claimer interface {
	// ClaimWorkflowTask claims one due workflow task, or returns
	// execution.ErrTaskNotAvailable when the queue has no valid
	// due task.
	ClaimWorkflowTask(ctx context.Context, in persistence.ClaimRequest) (execution.ClaimedTask, error)
	// ClaimActivityTask claims one due activity task, or returns
	// execution.ErrTaskNotAvailable when the queue has no valid
	// due activity.
	ClaimActivityTask(ctx context.Context, in persistence.ClaimRequest) (execution.ClaimedActivity, error)
}

// StatsPort is the dispatcher's describe/poller port (section
// 18.2): the execution engine owns queue stats reads and stamps.
type StatsPort interface {
	// DescribeTaskQueue returns one queue's stats core (Q02).
	DescribeTaskQueue(ctx context.Context, in execution.DescribeQueueRequest) (execution.QueueDescription, error)
	// RecordPoller stamps one poller's liveness (Q02).
	RecordPoller(ctx context.Context, in *execution.PollerKey) error
}

// Wakeup is the dispatcher wakeup port (section 18.2): Wait blocks
// until the next chronos_tasks notification or ctx ends. A nil
// Wakeup means the poll loop relies on its periodic claim sweep
// alone (section 3: correctness never depends on the wakeup).
type Wakeup interface {
	Wait(ctx context.Context) error
}
