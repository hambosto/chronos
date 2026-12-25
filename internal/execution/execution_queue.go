package execution

// WorkflowQueueStore and ActivityQueueStore surfaces
// (section 18.2): the task-queue ports, declared with the queue
// types they carry.

import (
	"context"
	"time"
	"uuid"

	"github.com/hambosto/chronos/internal/persistence"
)

// WorkflowQueueStore is the workflow-task queue surface: claim,
// insert, and delete workflow queue rows.
type WorkflowQueueStore interface {
	// ClaimWorkflowTask claims one due workflow queue row lock-first
	// (FOR UPDATE SKIP LOCKED) inside the caller's transaction.
	ClaimWorkflowTask(ctx context.Context, req persistence.ClaimRequest) (persistence.ClaimedTask, error)
	// DeleteQueueTask deletes one queue row by id (claim cleanup).
	DeleteQueueTask(ctx context.Context, id int64) error
	// InsertQueueTask inserts one queue task.
	InsertQueueTask(ctx context.Context, in *QueueTask) error
	// DeleteQueueTasksForRun deletes pending queue tasks for one run.
	DeleteQueueTasksForRun(ctx context.Context, in Key) error
	// DeleteQueueTaskByScheduled deletes one scheduled workflow task
	// row (fail/timeout reschedule replaces it).
	DeleteQueueTaskByScheduled(ctx context.Context, in Key, ScheduledEventID int64) error
}

// ActivityQueueStore is the activity-task queue surface: claim,
// lease, insert, and delete activity queue rows.
type ActivityQueueStore interface {
	// ClaimActivityTask claims one due activity queue row lock-first
	// (FOR UPDATE SKIP LOCKED) inside the caller's transaction.
	ClaimActivityTask(ctx context.Context, req persistence.ClaimRequest) (persistence.ClaimedTask, error)
	// LeaseActivityTask renews one claimed activity row's due
	// time and attempt inside the caller's transaction.
	LeaseActivityTask(ctx context.Context, id int64, attempt int32, visibleAt time.Time) error
	// DeleteActivityQueueTaskByScheduled deletes one activity queue
	// row by scheduled event (terminal/retry replaces the lease row).
	DeleteActivityQueueTaskByScheduled(ctx context.Context, in Key, ScheduledEventID int64) error
}

// QueueTask is one queue task inserted inside a transaction.
type QueueTask struct {
	VisibleAt        time.Time
	ExpiresAt        *time.Time
	Build            *string
	FairnessKey      *string
	ConcurrencyKey   *string
	Queue            string
	Kind             string
	WorkflowID       string
	Vtime            float64
	ScheduledEventID int64
	Attempt          int32
	FairnessWeight   float32
	Priority         int16
	NamespaceID      uuid.UUID
	RunID            uuid.UUID
}
