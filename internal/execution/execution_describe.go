package execution

import (
	"context"
	"fmt"
	"time"
	"uuid"

	"github.com/ccoveille/go-safecast/v2"

	"github.com/hambosto/chronos/internal/persistence"
)

// DescribeQueueRequest selects one task-queue describe (Q02,
// section 7.15). Kind is one of workflow/activity/bridge.
type DescribeQueueRequest struct {
	Queue       string
	Kind        string
	NamespaceID uuid.UUID
}

// PollerInfo is one live poller summary (Q02).
type PollerInfo struct {
	LastPollAt   time.Time
	LastAccessAt time.Time
	Identity     string
}

// QueueDescription is DescribeTaskQueue's core projection (Q02):
// pollers with DB-stamped last poll/access times, backlog
// count/age, and 30-second add/dispatch/backlog-increase rates.
type QueueDescription struct {
	Queue                string
	Kind                 string
	Pollers              []PollerInfo
	BacklogCount         int64
	OldestTaskAgeSeconds float64
	AddRatePerSec        float64
	DispatchRatePerSec   float64
	BacklogIncreaseRate  float64
}

// DescribeTaskQueue reads one queue's stats core inside one
// transaction (Q02): live pollers (5-minute expiry judged by DB
// now(), DECISIONS section 65), backlog count and oldest-task age,
// and 30-second window rates. Rates exclude eager-dispatched
// tasks by construction (no eager path exists in Tier 1).
func (s *Service) DescribeTaskQueue(ctx context.Context, req DescribeQueueRequest) (QueueDescription, error) {
	if ctx == nil {
		return QueueDescription{}, persistence.ErrNilContext
	}
	var out QueueDescription
	err := s.persistence.Transact(ctx, func(ctx context.Context, txn Transaction) error {
		now := txn.Clock.Now()
		key := QueueStatsKey{
			NamespaceID: req.NamespaceID,
			Queue:       req.Queue,
			Kind:        req.Kind,
			At:          now,
		}
		pollers, err := txn.Observer.ListPollers(ctx, &PollerKey{
			NamespaceID: req.NamespaceID,
			Queue:       req.Queue,
			Kind:        req.Kind,
			Identity:    "",
			At:          now,
		})
		if err != nil {
			return fmt.Errorf("execution: list pollers: %w", err)
		}
		count, oldest, err := txn.Observer.BacklogStats(ctx, key)
		if err != nil {
			return fmt.Errorf("execution: backlog: %w", err)
		}
		rates, err := txn.Observer.RateCounts(ctx, key)
		if err != nil {
			return fmt.Errorf("execution: rates: %w", err)
		}
		infos := make([]PollerInfo, 0, len(pollers))
		for _, poller := range pollers {
			infos = append(infos, PollerInfo(poller))
		}
		ageSeconds, err := safecast.Convert[float64](now.Sub(oldest).Seconds())
		if err != nil {
			return fmt.Errorf("execution: backlog age: %w", err)
		}
		if count == 0 {
			ageSeconds = 0
		}
		addRate, err := safecast.Convert[float64](rates["add"])
		if err != nil {
			return fmt.Errorf("execution: add rate: %w", err)
		}
		dispatchRate, err := safecast.Convert[float64](rates["dispatch"])
		if err != nil {
			return fmt.Errorf("execution: dispatch rate: %w", err)
		}
		out = QueueDescription{
			Queue:                req.Queue,
			Kind:                 req.Kind,
			Pollers:              infos,
			BacklogCount:         count,
			OldestTaskAgeSeconds: ageSeconds,
			AddRatePerSec:        addRate / RateWindowSeconds,
			DispatchRatePerSec:   dispatchRate / RateWindowSeconds,
			BacklogIncreaseRate:  (addRate - dispatchRate) / RateWindowSeconds,
		}
		return nil
	})
	if err != nil {
		return QueueDescription{}, fmt.Errorf("describe task queue: %w", err)
	}
	return out, nil
}

// RecordPoller stamps one poller's liveness with DB now() inside
// its own transaction (Q02). Poll records before waiting and
// after claiming, so describe's last-poll/last-access are fresh
// regardless of delivery.
func (s *Service) RecordPoller(ctx context.Context, req *PollerKey) error {
	if ctx == nil {
		return persistence.ErrNilContext
	}
	if err := s.persistence.Transact(ctx, func(ctx context.Context, txn Transaction) error {
		req.At = txn.Clock.Now()
		return txn.Observer.RecordPoller(ctx, req)
	}); err != nil {
		return fmt.Errorf("record poller: %w", err)
	}
	return nil
}
