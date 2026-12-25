// Package queue is the task-queue repository (queue_tasks, timer_tasks,
// outbox_tasks): claims with FOR UPDATE SKIP LOCKED. Task queue claim
// mechanics live in queue_claim.go (section 18.1).
package queue

import (
	"context"
	"errors"
	"fmt"
	"time"
	"uuid"

	"github.com/hambosto/chronos/internal/execution"
	"github.com/hambosto/chronos/internal/persistence/query"
)

// ErrOldestVisibleType reports an OldestVisibleAtNs result whose
// COALESCE value is none of the expected numeric driver types.
var ErrOldestVisibleType = errors.New("queue: oldest visible type")

// Repository is the task-queue repository bound to one transaction
// (constructed by the bundle with the tx-bound generated queries;
// repositories never open transactions themselves).
//
// queue.go is type + constructor only; claim mechanics live in
// queue_claim.go (section 18.1).
type Repository struct {
	q *query.Queries
}

// New constructs a Repository over tx-bound generated queries.
func New(q *query.Queries) Repository {
	return Repository{q: q}
}

// PollerRow is one live task-queue poller row.
type PollerRow struct {
	LastPollAt   time.Time
	LastAccessAt time.Time
	Identity     string
}

// RecordPoller upserts one poller's liveness stamps.
func (r Repository) RecordPoller(ctx context.Context, namespaceID uuid.UUID, queue, kind, identity string, now time.Time) error {
	if err := r.q.RecordPoller(ctx, query.RecordPollerParams{
		NamespaceID: namespaceID,
		Queue:       queue,
		Kind:        kind,
		Identity:    identity,
		Now:         now,
	}); err != nil {
		return fmt.Errorf("queue: record poller: %w", err)
	}
	return nil
}

// ListPollers returns pollers live at now (5-minute expiry).
func (r Repository) ListPollers(ctx context.Context, namespaceID uuid.UUID, queue, kind string, now time.Time) ([]PollerRow, error) {
	rows, err := r.q.ListPollers(ctx, query.ListPollersParams{
		NamespaceID: namespaceID,
		Queue:       queue,
		Kind:        kind,
		Now:         now,
	})
	if err != nil {
		return nil, fmt.Errorf("queue: list pollers: %w", err)
	}
	out := make([]PollerRow, 0, len(rows))
	for _, row := range rows {
		out = append(out, PollerRow{
			Identity:     row.Identity,
			LastPollAt:   row.LastPollAt,
			LastAccessAt: row.LastAccessAt,
		})
	}
	return out, nil
}

// BacklogStats returns the pending count and oldest visible_at.
func (r Repository) BacklogStats(ctx context.Context, namespaceID uuid.UUID, queue, kind string, now time.Time) (int64, time.Time, error) {
	count, err := r.q.BacklogStats(ctx, query.BacklogStatsParams{
		NamespaceID: namespaceID,
		Queue:       queue,
		Kind:        kind,
	})
	if err != nil {
		return 0, time.Time{}, fmt.Errorf("queue: backlog stats: %w", err)
	}
	// Epoch-ns bigint per section 18.7's computed-timestamp rule;
	// sqlc types the COALESCE expression as any, translated here.
	raw, err := r.q.OldestVisibleAtNs(ctx, query.OldestVisibleAtNsParams{
		NamespaceID: namespaceID,
		Queue:       queue,
		Kind:        kind,
	})
	if err != nil {
		return 0, time.Time{}, fmt.Errorf("queue: oldest visible: %w", err)
	}
	var oldestNs int64
	switch value := raw.(type) {
	case int64:
		oldestNs = value
	case float64:
		oldestNs = int64(value)
	case int:
		oldestNs = int64(value)
	default:
		return 0, time.Time{}, fmt.Errorf("%w: %T", ErrOldestVisibleType, raw)
	}
	if oldestNs == 0 {
		return count, now, nil
	}
	return count, time.Unix(0, oldestNs).UTC(), nil
}

// RecordEvent appends one add/dispatch/delete queue event.
func (r Repository) RecordEvent(ctx context.Context, namespaceID uuid.UUID, queue, kind, event string, now time.Time) error {
	if err := r.q.RecordQueueEvent(ctx, query.RecordQueueEventParams{
		NamespaceID: namespaceID,
		Queue:       queue,
		Kind:        kind,
		Event:       event,
		Now:         now,
	}); err != nil {
		return fmt.Errorf("queue: record event: %w", err)
	}
	return nil
}

// RateCounts returns the 30-second window event counts by kind.
func (r Repository) RateCounts(ctx context.Context, namespaceID uuid.UUID, queue, kind string, now time.Time) (map[string]int64, error) {
	rows, err := r.q.QueueRateWindow(ctx, query.QueueRateWindowParams{
		NamespaceID: namespaceID,
		Queue:       queue,
		Kind:        kind,
		Now:         now,
	})
	if err != nil {
		return nil, fmt.Errorf("queue: rate window: %w", err)
	}
	out := map[string]int64{}
	for _, row := range rows {
		out[row.Event] = row.N
	}
	return out, nil
}

// DeleteByScheduled deletes one scheduled workflow queue row.
func (r Repository) DeleteByScheduled(ctx context.Context, in execution.Key, scheduledEventID int64) error {
	if _, err := r.q.DeleteQueueTaskByScheduled(ctx, query.DeleteQueueTaskByScheduledParams{
		NamespaceID:      in.NamespaceID,
		WorkflowID:       in.WorkflowID,
		RunID:            in.RunID,
		ScheduledEventID: scheduledEventID,
	}); err != nil {
		return fmt.Errorf("queue: delete scheduled task: %w", err)
	}
	return nil
}

// DeleteActivityByScheduled deletes one scheduled activity queue row
// (terminal outcome or retry requeue replaces the lease row).
func (r Repository) DeleteActivityByScheduled(ctx context.Context, in execution.Key, scheduledEventID int64) error {
	if _, err := r.q.DeleteActivityQueueTaskByScheduled(ctx, query.DeleteActivityQueueTaskByScheduledParams{
		NamespaceID:      in.NamespaceID,
		WorkflowID:       in.WorkflowID,
		RunID:            in.RunID,
		ScheduledEventID: scheduledEventID,
	}); err != nil {
		return fmt.Errorf("queue: delete scheduled activity task: %w", err)
	}
	return nil
}
