package queue

import (
	"context"
	"fmt"
	"time"

	"github.com/hambosto/chronos/internal/execution"
	"github.com/hambosto/chronos/internal/persistence/query"
)

// InsertRow inserts one queue task from the core domain value.
func (r Repository) InsertRow(ctx context.Context, req *execution.QueueTask) error {
	if err := r.q.InsertQueueTask(ctx, query.InsertQueueTaskParams{
		NamespaceID:      req.NamespaceID,
		Queue:            req.Queue,
		Kind:             req.Kind,
		WorkflowID:       req.WorkflowID,
		RunID:            req.RunID,
		ScheduledEventID: req.ScheduledEventID,
		Attempt:          req.Attempt,
		Priority:         req.Priority,
		FairnessKey:      req.FairnessKey,
		FairnessWeight:   req.FairnessWeight,
		Vtime:            req.Vtime,
		ConcurrencyKey:   req.ConcurrencyKey,
		Build:            req.Build,
		VisibleAt:        req.VisibleAt,
		ExpiresAt:        req.ExpiresAt,
	}); err != nil {
		return fmt.Errorf("queue: insert task: %w", err)
	}
	return nil
}

// DeleteForRun deletes pending queue tasks for one run (termination cleanup).
func (r Repository) DeleteForRun(ctx context.Context, in execution.Key) error {
	if _, err := r.q.DeleteQueueTasksForRun(ctx, query.DeleteQueueTasksForRunParams{
		NamespaceID: in.NamespaceID,
		WorkflowID:  in.WorkflowID,
		RunID:       in.RunID,
	}); err != nil {
		return fmt.Errorf("queue: delete tasks: %w", err)
	}
	return nil
}

// InsertTimerRow inserts one timer task from the core domain value.
func (r Repository) InsertTimerRow(ctx context.Context, timer *execution.Timer) error {
	if err := r.q.InsertTimerTask(ctx, query.InsertTimerTaskParams{
		NamespaceID: timer.NamespaceID,
		WorkflowID:  timer.WorkflowID,
		RunID:       timer.RunID,
		Kind:        timer.Kind,
		FireAt:      timer.FireAt,
		EventID:     timer.EventID,
		Attempt:     timer.Attempt,
		Version:     timer.Version,
		Payload:     timer.Payload,
	}); err != nil {
		return fmt.Errorf("queue: insert timer: %w", err)
	}
	return nil
}

// DeleteTimersForRun deletes timer tasks for one run (termination cleanup).
func (r Repository) DeleteTimersForRun(ctx context.Context, in execution.Key) error {
	if _, err := r.q.DeleteTimerTasksForRun(ctx, query.DeleteTimerTasksForRunParams{
		NamespaceID: in.NamespaceID,
		WorkflowID:  in.WorkflowID,
		RunID:       in.RunID,
	}); err != nil {
		return fmt.Errorf("queue: delete timers: %w", err)
	}
	return nil
}

// InsertOutboxRow inserts one outbox task from the core domain
// value (section 4/7.7: written in the same transaction as the
// initiating event that caused it).
func (r Repository) InsertOutboxRow(ctx context.Context, req *execution.OutboxTask) error {
	if err := r.q.InsertOutboxTask(ctx, query.InsertOutboxTaskParams{
		NamespaceID:      req.NamespaceID,
		Kind:             req.Kind,
		SourceWorkflowID: req.SourceWorkflowID,
		SourceRunID:      req.SourceRunID,
		Payload:          req.Payload,
		Attempts:         req.Attempts,
		VisibleAt:        req.VisibleAt,
	}); err != nil {
		return fmt.Errorf("queue: insert outbox task: %w", err)
	}
	return nil
}

// ClaimOutbox claims one due outbox row lock-first inside this
// transaction (FOR UPDATE SKIP LOCKED; section 7.7 delivery loop).
func (r Repository) ClaimOutbox(ctx context.Context, now time.Time) (execution.OutboxRow, error) {
	row, err := r.q.ClaimOutboxTask(ctx, now)
	if err != nil {
		return execution.OutboxRow{}, fmt.Errorf("queue: claim outbox task: %w", err)
	}
	return execution.OutboxRow{
		ID:               row.ID,
		NamespaceID:      row.NamespaceID,
		Kind:             row.Kind,
		SourceWorkflowID: row.SourceWorkflowID,
		SourceRunID:      row.SourceRunID,
		Payload:          row.Payload,
		Attempts:         row.Attempts,
	}, nil
}

// DeleteOutbox deletes one claimed outbox row (applied delivery,
// section 7.7: delete-after-apply in the same transaction).
func (r Repository) DeleteOutbox(ctx context.Context, id int64) error {
	if err := r.q.DeleteOutboxTask(ctx, id); err != nil {
		return fmt.Errorf("queue: delete outbox task: %w", err)
	}
	return nil
}

// RescheduleOutbox pushes one claimed outbox row to its next
// visible time with a bumped attempt count (section 7.7 retry).
func (r Repository) RescheduleOutbox(ctx context.Context, id int64, attempts int32, visibleAt time.Time) error {
	if err := r.q.RescheduleOutboxTask(ctx, query.RescheduleOutboxTaskParams{
		ID:        id,
		Attempts:  attempts,
		VisibleAt: visibleAt,
	}); err != nil {
		return fmt.Errorf("queue: reschedule outbox task: %w", err)
	}
	return nil
}

// NextOutboxWait returns the DB-computed wait until the nearest
// pending outbox row is visible (epoch-ns bigint, section 18.7).
func (r Repository) NextOutboxWait(ctx context.Context, now time.Time) (time.Duration, error) {
	waitNs, err := r.q.NextOutboxWaitNs(ctx, now)
	if err != nil {
		return 0, fmt.Errorf("queue: next outbox wait: %w", err)
	}
	if waitNs < 0 {
		return 0, nil
	}
	return time.Duration(waitNs), nil
}

// Notify issues the in-transaction chronos_tasks wakeup (generated
// pg_notify query, section 18.7: delivery happens exactly at commit).
func (r Repository) Notify(ctx context.Context, payload string) error {
	if err := r.q.NotifyChronosTasks(ctx, payload); err != nil {
		return fmt.Errorf("queue: notify: %w", err)
	}
	return nil
}
