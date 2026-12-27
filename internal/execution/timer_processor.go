package execution

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/hambosto/chronos/internal/persistence"
)

// TimerSweepInterval caps processor sleep when no timer is
// near: correctness never depends on the wakeup, only latency
// (section 7.5 bounded nearest-due fallback).
const TimerSweepInterval = 500 * time.Millisecond

// TimerRetryInterval paces retries after transient store
// errors inside the processor loop.
const TimerRetryInterval = 100 * time.Millisecond

// MaxTimerWorkers caps parallel timer claim loops (section
// 7.5 batching); the live count is half the pool, so large
// pools never spawn unbounded claimers.
const MaxTimerWorkers = 16

// TimerPoolDivisor shares the pool evenly between timer
// claimers and RPC/dispatch/delivery work.
const TimerPoolDivisor = 2

// RunTimerProcessor is the durable timer actor (section 7.5):
// claim-and-apply per row in one transaction each, sleeping
// until the nearest due time (bounded sweep cap) between
// claims. The claim-loop count derives from maxConns (half
// the pool, capped): parallel loops repeat the per-row loop
// (section 7.5 batching is repetition; each claim is its own
// transaction, so a crash can neither lose nor duplicate a
// timer). Transient store errors retry on the sweep cadence;
// context end exits all loops. Owned by the server lifecycle
// (internal/bootstrap).
func (s *Service) RunTimerProcessor(ctx context.Context, maxConns int32) error {
	if ctx == nil {
		return persistence.ErrNilContext
	}
	workers := MaxTimerWorkers
	if maxConns > 0 {
		workers = min(max(int(maxConns)/TimerPoolDivisor, 1), MaxTimerWorkers)
	}
	var group sync.WaitGroup
	group.Add(workers)
	for range workers {
		go func() {
			defer group.Done()
			for {
				select {
				case <-ctx.Done():
					return
				default:
				}
				processed, wait, err := s.ProcessDueTimer(ctx)
				if err != nil {
					wait = TimerRetryInterval
				} else if processed {
					continue
				}
				wait = max(min(wait, TimerSweepInterval), 0)
				timer := time.NewTimer(wait)
				select {
				case <-ctx.Done():
					timer.Stop()
					return
				case <-timer.C:
				}
			}
		}()
	}
	group.Wait()
	return nil
}

// ProcessDueTimer applies at most one due timer in one
// transaction (section 7.5 per-row claim): the claimed row is
// deleted as consumed, stale rows (superseded attempt, closed
// activity or execution, canceled timer) are no-ops. When
// nothing is due it reports the DB-computed wait until the
// nearest pending timer.
func (s *Service) ProcessDueTimer(ctx context.Context) (bool, time.Duration, error) {
	if ctx == nil {
		return false, 0, persistence.ErrNilContext
	}
	processed := false
	var wait time.Duration
	err := s.persistence.Transact(ctx, func(ctx context.Context, txn Transaction) error {
		timer, err := txn.Timers.ClaimDueTimer(ctx, txn.Clock.Now())
		if err != nil {
			if errors.Is(err, persistence.ErrNoRows) {
				nearest, ferr := txn.Timers.NextTimerWait(ctx)
				if ferr != nil {
					return fmt.Errorf("execution: next timer wait: %w", ferr)
				}
				wait = nearest
				return nil
			}
			return fmt.Errorf("execution: claim due timer: %w", err)
		}
		processed = true
		key := Key{
			NamespaceID: timer.NamespaceID,
			WorkflowID:  timer.WorkflowID,
			RunID:       timer.RunID,
		}
		row, err := txn.Rows.LockExecution(ctx, key)
		if err != nil {
			if errors.Is(err, persistence.ErrNoRows) {
				return txn.Timers.DeleteTimerTask(ctx, timer.ID)
			}
			return fmt.Errorf("execution: lock timer execution: %w", err)
		}
		if err := txn.Timers.DeleteTimerTask(ctx, timer.ID); err != nil {
			return fmt.Errorf("execution: delete timer task: %w", err)
		}
		if row.State == StateClosed {
			return nil
		}
		if err := s.ApplyTimerRow(ctx, &txn, &row, &timer); err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		return false, 0, fmt.Errorf("process due timer: %w", err)
	}
	return processed, wait, nil
}

// ApplyTimerRow dispatches one claimed timer row to its
// effect (section 7.5): execution/run timeouts close the run,
// user timers fire, activity rows time out. The caller holds
// the execution lock and already consumed the timer row.
func (s *Service) ApplyTimerRow(ctx context.Context, txn *Transaction, row *Execution, timer *TimerRow) error {
	if timer.Kind == TimerExecutionTimeout || timer.Kind == TimerRunTimeout {
		return s.ApplyExecutionTimeout(ctx, txn, row, timer.Kind)
	}
	if timer.EventID == nil {
		return nil
	}
	mutable, err := DecodeMutableState(row.MutableState)
	if err != nil {
		return err
	}
	if timer.Kind == TimerWorkflowTaskTimeout {
		// Server-side workflow-task start-to-close expiry
		// (upstream WorkflowTaskTimeoutTask START_TO_CLOSE): valid
		// only while this exact task is still in flight; a stale
		// row (task already completed/failed/timed out) is a no-op.
		if mutable.WorkflowTask == nil || mutable.WorkflowTask.ScheduledEventID != *timer.EventID ||
			(timer.Attempt != nil && mutable.WorkflowTask.Attempt != *timer.Attempt) {
			return nil
		}
		state := *mutable.WorkflowTask
		return s.RescheduleWorkflowTask(ctx, txn, row, state, EventWorkflowTaskTimedOut, "")
	}
	if timer.Kind == TimerUser {
		open, timerKey, found := mutable.TimerByScheduled(*timer.EventID)
		if !found {
			return nil
		}
		return s.ApplyTimerFired(ctx, txn, row, &mutable, open, timerKey)
	}
	act, actKey, found := mutable.ActivityByScheduled(*timer.EventID)
	if !found {
		return nil
	}
	return s.ApplyActivityTimer(ctx, txn, row, &mutable, act, actKey, timer)
}
