package execution

// QueueObserver surface (section 18.2): the poller-liveness and
// queue-stats port (Q02), declared with its key/row types.

import (
	"context"
	"time"
	"uuid"
)

// QueueObserver records task-queue poller liveness and stats events
// (Q02 rates, §7.15) and reads backlog/rate aggregates.
type QueueObserver interface {
	// RecordPoller upserts one poller's liveness stamps (Q02).
	RecordPoller(ctx context.Context, in *PollerKey) error
	// RecordQueueEvent appends one add/dispatch/delete queue-stats
	// event inside the caller's transaction (Q02 rates).
	RecordQueueEvent(ctx context.Context, in *QueueEvent) error
	// ListPollers returns pollers live at now (5-minute expiry, Q02).
	ListPollers(ctx context.Context, in *PollerKey) ([]PollerRow, error)
	// BacklogStats returns the pending count and oldest visible_at.
	BacklogStats(ctx context.Context, in QueueStatsKey) (int64, time.Time, error)
	// RateCounts returns 30-second window event counts (Q02).
	RateCounts(ctx context.Context, in QueueStatsKey) (map[string]int64, error)
}

// PollerKey identifies one task-queue poller liveness row (Q02).
type PollerKey struct {
	At          time.Time
	Queue       string
	Kind        string
	Identity    string
	NamespaceID uuid.UUID
}

// PollerRow is one live poller row (Q02).
type PollerRow struct {
	LastPollAt   time.Time
	LastAccessAt time.Time
	Identity     string
}

// QueueEvent is one task-queue stats event (Q02 rates).
type QueueEvent struct {
	At          time.Time
	Queue       string
	Kind        string
	Event       string
	NamespaceID uuid.UUID
}

// QueueStatsKey identifies one task queue for stats reads (Q02).
type QueueStatsKey struct {
	At          time.Time
	Queue       string
	Kind        string
	NamespaceID uuid.UUID
}
