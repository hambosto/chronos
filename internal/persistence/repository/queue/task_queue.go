package queue

import (
	"context"
	"fmt"

	"github.com/hambosto/chronos/internal/execution"
	"github.com/hambosto/chronos/internal/persistence/query"
)

// Repository is the task-queue repository bound to one transaction
// (constructed by the bundle with the tx-bound generated queries;
// repositories never open transactions themselves).
//
// task_queue.go is type + constructor only; claim mechanics live in
// task_queue_claim.go (section 18.1).
type Repository struct {
	q *query.Queries
}

// New constructs a Repository over tx-bound generated queries.
func New(q *query.Queries) Repository {
	return Repository{q: q}
}

// DeleteByScheduled deletes one scheduled workflow queue row.
func (r Repository) DeleteByScheduled(ctx context.Context, in execution.Key, scheduledEventID int64) error {
	if _, err := r.q.DeleteQueueTaskByScheduled(ctx, query.DeleteQueueTaskByScheduledParams{
		NamespaceID: in.NamespaceID, WorkflowID: in.WorkflowID, RunID: in.RunID,
		ScheduledEventID: scheduledEventID,
	}); err != nil {
		return fmt.Errorf("queue: delete scheduled task: %w", err)
	}
	return nil
}
