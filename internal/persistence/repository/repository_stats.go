package repository

import (
	"context"
	"fmt"
	"time"

	"github.com/hambosto/chronos/internal/execution"
)

// Stats delegates (section 18.2): the poller-liveness and
// queue-stats methods (Q02) of the execution slice's Transaction,
// each delegating 1:1 to the queue repository bound to this
// transaction.

// RecordPoller upserts one poller liveness row inside the transaction.
func (r Repositories) RecordPoller(ctx context.Context, in *execution.PollerKey) error {
	if err := r.TaskQueues.RecordPoller(ctx, in.NamespaceID, in.Queue, in.Kind, in.Identity, in.At); err != nil {
		return fmt.Errorf("repository: record poller: %w", err)
	}
	return nil
}

// RecordQueueEvent appends one queue-stats event inside the transaction.
func (r Repositories) RecordQueueEvent(ctx context.Context, in *execution.QueueEvent) error {
	if err := r.TaskQueues.RecordEvent(ctx, in.NamespaceID, in.Queue, in.Kind, in.Event, in.At); err != nil {
		return fmt.Errorf("repository: record queue event: %w", err)
	}
	return nil
}

// ListPollers returns live poller rows inside the transaction.
func (r Repositories) ListPollers(ctx context.Context, in *execution.PollerKey) ([]execution.PollerRow, error) {
	rows, err := r.TaskQueues.ListPollers(ctx, in.NamespaceID, in.Queue, in.Kind, in.At)
	if err != nil {
		return nil, fmt.Errorf("repository: list pollers: %w", err)
	}
	out := make([]execution.PollerRow, 0, len(rows))
	for _, row := range rows {
		out = append(out, execution.PollerRow{
			Identity:     row.Identity,
			LastPollAt:   row.LastPollAt,
			LastAccessAt: row.LastAccessAt,
		})
	}
	return out, nil
}

// BacklogStats returns pending count and oldest visible_at.
func (r Repositories) BacklogStats(ctx context.Context, in execution.QueueStatsKey) (int64, time.Time, error) {
	count, oldest, err := r.TaskQueues.BacklogStats(ctx, in.NamespaceID, in.Queue, in.Kind, in.At)
	if err != nil {
		return 0, time.Time{}, fmt.Errorf("repository: backlog stats: %w", err)
	}
	return count, oldest, nil
}

// RateCounts returns 30-second window counts.
func (r Repositories) RateCounts(ctx context.Context, in execution.QueueStatsKey) (map[string]int64, error) {
	v, err := r.TaskQueues.RateCounts(ctx, in.NamespaceID, in.Queue, in.Kind, in.At)
	if err != nil {
		return nil, fmt.Errorf("repository: rate counts: %w", err)
	}
	return v, nil
}
