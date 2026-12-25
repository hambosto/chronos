package execution

import (
	"context"
	"encoding/json/jsontext"
	"errors"
	"fmt"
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

// ActivityTimeoutFailure builds the recorded TimeoutError
// failure payload for one timeout kind (Appendix B).
func (s *Service) ActivityTimeoutFailure(kind string) []byte {
	message := "activity timeout"
	switch kind {
	case TimeoutKindScheduleToStart:
		message = "schedule-to-start timeout"
	case TimeoutKindStartToClose:
		message = "start-to-close timeout"
	case TimeoutKindScheduleToClose:
		message = "schedule-to-close timeout"
	case TimeoutKindHeartbeat:
		message = "heartbeat timeout"
	}
	return fmt.Appendf(nil, `{"type":"TimeoutError","kind":%q,"message":%q}`, kind, message)
}

// RunTimerProcessor is the durable timer actor (section 7.5):
// claim-and-apply per row in one transaction each, sleeping
// until the nearest due time (bounded sweep cap) between
// claims. Transient store errors retry on the sweep cadence;
// context end exits. Owned by the server lifecycle
// (internal/bootstrap).
func (s *Service) RunTimerProcessor(ctx context.Context) error {
	if ctx == nil {
		return persistence.ErrNilContext
	}
	for {
		select {
		case <-ctx.Done():
			return nil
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
			return nil
		case <-timer.C:
		}
	}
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
		if timer.Kind == TimerExecutionTimeout || timer.Kind == TimerRunTimeout {
			return s.ApplyExecutionTimeout(ctx, &txn, &row, timer.Kind)
		}
		if timer.EventID == nil {
			return nil
		}
		mutable, err := DecodeMutableState(row.MutableState)
		if err != nil {
			return err
		}
		if timer.Kind == TimerUser {
			open, timerKey, found := mutable.TimerByScheduled(*timer.EventID)
			if !found {
				return nil
			}
			return s.ApplyTimerFired(ctx, &txn, &row, &mutable, open, timerKey)
		}
		act, actKey, found := mutable.ActivityByScheduled(*timer.EventID)
		if !found {
			return nil
		}
		return s.ApplyActivityTimer(ctx, &txn, &row, &mutable, act, actKey, &timer)
	})
	if err != nil {
		return false, 0, fmt.Errorf("process due timer: %w", err)
	}
	return processed, wait, nil
}

// ApplyActivityTimer applies one claimed timer's effect
// (section 7.4/7.5) inside the caller's transaction. Validity
// is judged against mutable state (status, attempt, heartbeat
// version): superseded rows are no-ops, the row itself is
// already consumed by the caller.
func (s *Service) ApplyActivityTimer(
	ctx context.Context,
	txn *Transaction,
	row *Execution,
	mutable *MutableState,
	act *ActivityState,
	actKey string,
	timer *TimerRow,
) error {
	switch timer.Kind {
	case TimerActivityScheduleToStart:
		if act.Status != ActivityStatusScheduled || timer.Attempt == nil || act.Attempt != *timer.Attempt {
			return nil
		}
		// Schedule-to-start expiry is non-retryable by design
		// (Appendix B): terminal timeout, policy bypassed.
		return s.AppendActivityTerminal(
			ctx, txn, row, mutable, act, actKey,
			EventActivityTimedOut,
			jsontext.Value(s.ActivityTimeoutFailure(TimeoutKindScheduleToStart)),
			"TimeoutError", RetryStateTimeout,
		)
	case TimerActivityScheduleToClose:
		// Overall deadline: terminal regardless of attempt.
		return s.AppendActivityTerminal(
			ctx, txn, row, mutable, act, actKey,
			EventActivityTimedOut,
			jsontext.Value(s.ActivityTimeoutFailure(TimeoutKindScheduleToClose)),
			"TimeoutError", RetryStateTimeout,
		)
	case TimerActivityStartToClose:
		if act.Status != ActivityStatusRunning || timer.Attempt == nil || act.Attempt != *timer.Attempt {
			return nil
		}
		_, err := s.ResolveActivityFailure(
			ctx, txn, row, mutable, act, actKey,
			jsontext.Value(s.ActivityTimeoutFailure(TimeoutKindStartToClose)),
			"TimeoutError", TimeoutKindStartToClose,
		)
		return err
	case TimerActivityHeartbeat:
		if act.Status != ActivityStatusRunning || timer.Attempt == nil ||
			act.Attempt != *timer.Attempt || timer.Version != act.HeartbeatCount {
			return nil
		}
		_, err := s.ResolveActivityFailure(
			ctx, txn, row, mutable, act, actKey,
			jsontext.Value(s.ActivityTimeoutFailure(TimeoutKindHeartbeat)),
			"TimeoutError", TimeoutKindHeartbeat,
		)
		return err
	default:
		return nil
	}
}
