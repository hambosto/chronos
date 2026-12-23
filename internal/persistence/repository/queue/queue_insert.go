package queue

import (
	"context"
	"fmt"

	"github.com/hambosto/chronos/internal/execution"
	"github.com/hambosto/chronos/internal/persistence/query"
)

// InsertRow inserts one queue task from the core domain value.
func (r Repository) InsertRow(ctx context.Context, in execution.QueueTask) error {
	if err := r.q.InsertQueueTask(ctx, query.InsertQueueTaskParams{
		NamespaceID: in.NamespaceID, Queue: in.Queue, Kind: in.Kind,
		WorkflowID: in.WorkflowID, RunID: in.RunID, ScheduledEventID: in.ScheduledEventID,
		Attempt: in.Attempt, Priority: in.Priority, FairnessKey: in.FairnessKey,
		FairnessWeight: in.FairnessWeight, Vtime: in.Vtime, ConcurrencyKey: in.ConcurrencyKey,
		Build: in.Build, VisibleAt: in.VisibleAt, ExpiresAt: in.ExpiresAt,
	}); err != nil {
		return fmt.Errorf("queue: insert task: %w", err)
	}
	return nil
}

// DeleteForRun deletes pending queue tasks for one run (termination cleanup).
func (r Repository) DeleteForRun(ctx context.Context, in execution.Key) error {
	if _, err := r.q.DeleteQueueTasksForRun(ctx, query.DeleteQueueTasksForRunParams{
		NamespaceID: in.NamespaceID, WorkflowID: in.WorkflowID, RunID: in.RunID,
	}); err != nil {
		return fmt.Errorf("queue: delete tasks: %w", err)
	}
	return nil
}

// InsertTimerRow inserts one timer task from the core domain value.
func (r Repository) InsertTimerRow(ctx context.Context, in execution.Timer) error {
	if err := r.q.InsertTimerTask(ctx, query.InsertTimerTaskParams{
		NamespaceID: in.NamespaceID, WorkflowID: in.WorkflowID, RunID: in.RunID,
		Kind: in.Kind, FireAt: in.FireAt, EventID: in.EventID, Attempt: in.Attempt,
		Version: in.Version, Payload: in.Payload,
	}); err != nil {
		return fmt.Errorf("queue: insert timer: %w", err)
	}
	return nil
}

// DeleteTimersForRun deletes timer tasks for one run (termination cleanup).
func (r Repository) DeleteTimersForRun(ctx context.Context, in execution.Key) error {
	if _, err := r.q.DeleteTimerTasksForRun(ctx, query.DeleteTimerTasksForRunParams{
		NamespaceID: in.NamespaceID, WorkflowID: in.WorkflowID, RunID: in.RunID,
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
