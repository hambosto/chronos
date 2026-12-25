package queue

import (
	"context"
	"fmt"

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

// Notify issues the in-transaction chronos_tasks wakeup (generated
// pg_notify query, section 18.7: delivery happens exactly at commit).
func (r Repository) Notify(ctx context.Context, payload string) error {
	if err := r.q.NotifyChronosTasks(ctx, payload); err != nil {
		return fmt.Errorf("queue: notify: %w", err)
	}
	return nil
}
