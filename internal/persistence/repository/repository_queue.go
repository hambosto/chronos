package repository

import (
	"context"
	"fmt"
	"time"

	"github.com/hambosto/chronos/internal/execution"
	"github.com/hambosto/chronos/internal/persistence"
)

// Queue delegates (section 18.2): the workflow/activity queue
// methods of the execution slice's Transaction, each delegating
// 1:1 to the queue repository bound to this transaction.

// DeleteQueueTask deletes one claimed/stale queue row by id.
func (r Repositories) DeleteQueueTask(ctx context.Context, id int64) error {
	if err := r.TaskQueues.Delete(ctx, id); err != nil {
		return fmt.Errorf("repository: delete queue task: %w", err)
	}
	return nil
}

// InsertQueueTask inserts one queue task inside the transaction.
func (r Repositories) InsertQueueTask(ctx context.Context, in *execution.QueueTask) error {
	if err := r.TaskQueues.InsertRow(ctx, in); err != nil {
		return fmt.Errorf("repository: insert row: %w", err)
	}
	return nil
}

// DeleteQueueTaskByScheduled deletes one scheduled workflow queue row.
func (r Repositories) DeleteQueueTaskByScheduled(ctx context.Context, in execution.Key, scheduledEventID int64) error {
	if err := r.TaskQueues.DeleteByScheduled(ctx, in, scheduledEventID); err != nil {
		return fmt.Errorf("repository: delete queue task by scheduled: %w", err)
	}
	return nil
}

// LeaseActivityTask renews one claimed activity row's lease inside
// the transaction (execution slice surface).
func (r Repositories) LeaseActivityTask(ctx context.Context, id int64, attempt int32, visibleAt time.Time) error {
	if err := r.TaskQueues.Lease(ctx, id, attempt, visibleAt); err != nil {
		return fmt.Errorf("repository: lease queue task: %w", err)
	}
	return nil
}

// DeleteActivityQueueTaskByScheduled deletes one activity queue row
// by scheduled event inside the transaction (execution surface).
func (r Repositories) DeleteActivityQueueTaskByScheduled(ctx context.Context, in execution.Key, scheduledEventID int64) error {
	if err := r.TaskQueues.DeleteActivityByScheduled(ctx, in, scheduledEventID); err != nil {
		return fmt.Errorf("repository: delete activity task by scheduled: %w", err)
	}
	return nil
}

// DeleteQueueTasksForRun deletes pending queue tasks for one run.
func (r Repositories) DeleteQueueTasksForRun(ctx context.Context, in execution.Key) error {
	if err := r.TaskQueues.DeleteForRun(ctx, in); err != nil {
		return fmt.Errorf("repository: delete queue tasks for run: %w", err)
	}
	return nil
}

// ClaimWorkflowTask claims due workflow tasks using the transaction
// timestamp bound by Transact.
func (r Repositories) ClaimWorkflowTask(ctx context.Context, req persistence.ClaimRequest) (persistence.ClaimedTask, error) {
	claimed, err := r.TaskQueues.ClaimWorkflowTask(ctx, req, r.now)
	if err != nil {
		return persistence.ClaimedTask{}, fmt.Errorf("repository: claim workflow task: %w", err)
	}
	return claimed, nil
}

// ClaimActivityTask claims due activity tasks using the transaction
// timestamp bound by Transact.
func (r Repositories) ClaimActivityTask(ctx context.Context, req persistence.ClaimRequest) (persistence.ClaimedTask, error) {
	claimed, err := r.TaskQueues.ClaimActivityTask(ctx, req, r.now)
	if err != nil {
		return persistence.ClaimedTask{}, fmt.Errorf("repository: claim activity task: %w", err)
	}
	return claimed, nil
}

// InsertOutboxTask delegates (section 18.2): the transactional
// outbox methods of the execution slice's Transaction.
func (r Repositories) InsertOutboxTask(ctx context.Context, in *execution.OutboxTask) error {
	if err := r.TaskQueues.InsertOutboxRow(ctx, in); err != nil {
		return fmt.Errorf("repository: insert outbox task: %w", err)
	}
	return nil
}

// ClaimOutboxTask leases one due outbox row inside the transaction.
func (r Repositories) ClaimOutboxTask(ctx context.Context, now time.Time) (execution.OutboxRow, error) {
	row, err := r.TaskQueues.ClaimOutbox(ctx, now)
	if err != nil {
		return execution.OutboxRow{}, fmt.Errorf("repository: claim outbox task: %w", err)
	}
	return row, nil
}

// DeleteOutboxTask deletes one applied outbox row.
func (r Repositories) DeleteOutboxTask(ctx context.Context, id int64) error {
	if err := r.TaskQueues.DeleteOutbox(ctx, id); err != nil {
		return fmt.Errorf("repository: delete outbox task: %w", err)
	}
	return nil
}

// RescheduleOutboxTask pushes one outbox row to its next visible time.
func (r Repositories) RescheduleOutboxTask(ctx context.Context, id int64, attempts int32, visibleAt time.Time) error {
	if err := r.TaskQueues.RescheduleOutbox(ctx, id, attempts, visibleAt); err != nil {
		return fmt.Errorf("repository: reschedule outbox task: %w", err)
	}
	return nil
}

// NextOutboxWait returns the DB-computed wait until the nearest
// pending outbox row is visible.
func (r Repositories) NextOutboxWait(ctx context.Context, now time.Time) (time.Duration, error) {
	wait, err := r.TaskQueues.NextOutboxWait(ctx, now)
	if err != nil {
		return 0, fmt.Errorf("repository: next outbox wait: %w", err)
	}
	return wait, nil
}
