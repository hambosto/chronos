package delivery

import (
	"context"
	"errors"
	"fmt"
	"math"
	"time"

	"github.com/hambosto/chronos/internal/execution"
	"github.com/hambosto/chronos/internal/persistence"
)

// Outbox delivery retry (section 7.7, DECISIONS §92(8)/§93(10)):
// exponential backoff, 1s initial, coefficient 2.0, 1h cap,
// unlimited attempts, applied to ALL outbox kinds through this
// one loop.
const (
	OutboxInitialInterval    = time.Second
	OutboxBackoffCoefficient = 2.0
	OutboxMaximumInterval    = time.Hour
	// OutboxSweepInterval caps processor sleep when idle:
	// correctness never depends on the wakeup, only latency
	// (section 7.5 bounded nearest-due fallback pattern).
	OutboxSweepInterval = 500 * time.Millisecond
	// OutboxRetryInterval paces retries after transient store
	// errors inside the processor loop.
	OutboxRetryInterval = 100 * time.Millisecond
)

// NextInterval computes the exact outbox retry delay after the
// given 1-based attempt failed: min(1h, 1s · 2.0^(attempt-1)),
// no jitter (section 7.7).
func NextInterval(attempt int32) time.Duration {
	interval := float64(OutboxInitialInterval) * math.Pow(OutboxBackoffCoefficient, float64(attempt-1))
	if interval >= float64(OutboxMaximumInterval) {
		return OutboxMaximumInterval
	}
	return time.Duration(interval)
}

// RunOutboxProcessor is the durable outbox actor (section 7.7):
// lease-and-apply per row in one transaction each, sleeping
// until the nearest visible row (bounded sweep cap) between
// leases. Transient store errors retry on the sweep cadence;
// context end exits. Owned by the server lifecycle
// (internal/bootstrap).
func (s *Service) RunOutboxProcessor(ctx context.Context) error {
	if ctx == nil {
		return ErrNilContext
	}
	for {
		select {
		case <-ctx.Done():
			return nil
		default:
		}
		processed, wait, err := s.ProcessOutbox(ctx)
		if err != nil {
			wait = OutboxRetryInterval
		} else if processed {
			continue
		}
		wait = max(min(wait, OutboxSweepInterval), 0)
		timer := time.NewTimer(wait)
		select {
		case <-ctx.Done():
			timer.Stop()
			return nil
		case <-timer.C:
		}
	}
}

// ProcessOutbox applies at most one outbox row in one
// transaction (section 7.7 lease + delete-after-commit): the
// claimed row is deleted as consumed when its apply succeeds;
// a failed apply reschedules the row with attempts+1 and the
// §92 backoff. When nothing is due it reports the DB-computed
// wait until the nearest pending row is visible.
func (s *Service) ProcessOutbox(ctx context.Context) (bool, time.Duration, error) {
	if ctx == nil {
		return false, 0, ErrNilContext
	}
	processed := false
	var wait time.Duration
	err := s.persistence.Transact(ctx, func(ctx context.Context, txn execution.Transaction) error {
		now := txn.Clock.Now()
		row, err := txn.Outbox.ClaimOutboxTask(ctx, now)
		if err != nil {
			if errors.Is(err, persistence.ErrNoRows) {
				nearest, ferr := txn.Outbox.NextOutboxWait(ctx, now)
				if ferr != nil {
					return fmt.Errorf("delivery: next outbox wait: %w", ferr)
				}
				wait = nearest
				return nil
			}
			return fmt.Errorf("delivery: claim outbox task: %w", err)
		}
		processed = true
		if applyErr := s.ApplyRow(ctx, &txn, &row); applyErr != nil {
			attempts := row.Attempts + 1
			visibleAt := now.Add(NextInterval(attempts))
			if rerr := txn.Outbox.RescheduleOutboxTask(ctx, row.ID, attempts, visibleAt); rerr != nil {
				return fmt.Errorf("delivery: reschedule outbox task: %w", rerr)
			}
			return nil
		}
		if err := txn.Outbox.DeleteOutboxTask(ctx, row.ID); err != nil {
			return fmt.Errorf("delivery: delete outbox task: %w", err)
		}
		return nil
	})
	if err != nil {
		return false, 0, fmt.Errorf("process outbox: %w", err)
	}
	return processed, wait, nil
}

// ApplyRow dispatches one leased row to its effect (section
// 7.7): unknown kinds are a no-op success (consumed), so a
// future-kind row written by a newer binary never wedges the
// loop.
func (s *Service) ApplyRow(ctx context.Context, txn *execution.Transaction, row *execution.OutboxRow) error {
	switch row.Kind {
	case execution.OutboxKindChildStart:
		if err := s.applier.DeliverChildStart(ctx, txn, row); err != nil {
			return fmt.Errorf("delivery: child start: %w", err)
		}
	case execution.OutboxKindParentNotification:
		if err := s.applier.DeliverParentNotification(ctx, txn, row); err != nil {
			return fmt.Errorf("delivery: parent notification: %w", err)
		}
	case execution.OutboxKindExternalSignal:
		if err := s.applier.DeliverExternalSignal(ctx, txn, row); err != nil {
			return fmt.Errorf("delivery: external signal: %w", err)
		}
	case execution.OutboxKindExternalCancel:
		if err := s.applier.DeliverExternalCancel(ctx, txn, row); err != nil {
			return fmt.Errorf("delivery: external cancel: %w", err)
		}
	default:
		return nil
	}
	return nil
}
