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

// OutboxStore is the transactional-outbox surface (section 4/7.7):
// insert in the initiating transaction, lease-claim, apply, then
// delete-after-commit in the delivery loop (internal/delivery).
type OutboxStore interface {
	// InsertOutboxTask writes one outbox row in this transaction.
	InsertOutboxTask(ctx context.Context, in *OutboxTask) error
	// ClaimOutboxTask leases one due outbox row lock-first
	// (FOR UPDATE SKIP LOCKED) inside the caller's transaction.
	ClaimOutboxTask(ctx context.Context, now time.Time) (OutboxRow, error)
	// DeleteOutboxTask deletes one applied outbox row.
	DeleteOutboxTask(ctx context.Context, id int64) error
	// RescheduleOutboxTask pushes one row to its next visible
	// time with a bumped attempt count (section 7.7 retry).
	RescheduleOutboxTask(ctx context.Context, id int64, attempts int32, visibleAt time.Time) error
	// NextOutboxWait returns the DB-computed wait until the
	// nearest pending outbox row is visible.
	NextOutboxWait(ctx context.Context, now time.Time) (time.Duration, error)
}

// OutboxTask is one outbox row inserted inside a transaction.
type OutboxTask struct {
	VisibleAt        time.Time
	SourceWorkflowID *string
	SourceRunID      *uuid.UUID
	Kind             string
	Payload          []byte
	Attempts         int32
	NamespaceID      uuid.UUID
}

// OutboxRow is one claimed outbox row (delivery processor input).
type OutboxRow struct {
	SourceWorkflowID *string
	SourceRunID      *uuid.UUID
	Kind             string
	Payload          []byte
	Attempts         int32
	ID               int64
	NamespaceID      uuid.UUID
}
