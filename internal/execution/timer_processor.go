package execution

import (
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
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

// ApplyTimerFired applies one claimed user-timer row's effect
// (section 7.5) inside the caller's transaction: it records
// TimerFired, removes the open timer, and delivers the event —
// buffered behind an outstanding workflow task (section
// 7.2.5) or appended directly followed by a fresh workflow
// task. The caller holds the execution lock, validated the
// timer is open, and already consumed the timer row.
func (s *Service) ApplyTimerFired(
	ctx context.Context,
	txn *Transaction,
	row *Execution,
	mutable *MutableState,
	timer *TimerState,
	key string,
) error {
	now := txn.Clock.Now()
	data, err := json.Marshal(struct {
		TimerID        string `json:"timer_id"`
		StartedEventID int64  `json:"started_event_id"`
	}{
		TimerID:        timer.ID,
		StartedEventID: timer.ScheduledEventID,
	}, json.Deterministic(true))
	if err != nil {
		return fmt.Errorf("execution: timer fired data: %w", err)
	}
	delete(mutable.Timers, key)
	previousVersion := row.DBVersion
	row.DBVersion++
	if mutable.WorkflowTask != nil {
		mutable.BufferedEvents = append(mutable.BufferedEvents, BufferedEvent{
			Type: EventTimerFired,
			Data: data,
		})
		mutable.WorkflowTask.DBVersion = row.DBVersion
		encoded, err := mutable.Encode()
		if err != nil {
			return err
		}
		row.MutableState = encoded
		if err := txn.Rows.UpdateExecution(ctx, &Write{
			Row:               row,
			ExpectedDBVersion: previousVersion,
		}); err != nil {
			return fmt.Errorf("apply timer fired: %w", err)
		}
		return nil
	}
	firedID := row.NextEventID
	workflowScheduledID := firedID + 1
	if err := txn.History.AppendEvents(ctx, []Event{
		{
			NamespaceID: row.NamespaceID,
			WorkflowID:  row.WorkflowID,
			RunID:       row.RunID,
			EventID:     firedID,
			Type:        EventTimerFired,
			Timestamp:   now,
			Data:        data,
		},
		{
			NamespaceID: row.NamespaceID,
			WorkflowID:  row.WorkflowID,
			RunID:       row.RunID,
			EventID:     workflowScheduledID,
			Type:        EventWorkflowTaskScheduled,
			Timestamp:   now,
			Data:        []byte("{}"),
		},
	}); err != nil {
		return fmt.Errorf("apply timer fired: %w", err)
	}
	mutable.AppendEventRef(firedID, EventTimerFired)
	mutable.AppendEventRef(workflowScheduledID, EventWorkflowTaskScheduled)
	row.HistoryLength += 2
	row.HistoryBytes += int64(len(data)) + EmptyEventBytes
	nextID := workflowScheduledID + 1
	if err := txn.WorkflowTasks.InsertQueueTask(ctx, &QueueTask{
		NamespaceID:      row.NamespaceID,
		Queue:            row.TaskQueue,
		Kind:             KindWorkflow,
		WorkflowID:       row.WorkflowID,
		RunID:            row.RunID,
		ScheduledEventID: workflowScheduledID,
		Attempt:          1,
		Priority:         DefaultTaskPriority,
		FairnessWeight:   1,
		Vtime:            0,
		VisibleAt:        now,
	}); err != nil {
		return fmt.Errorf("apply timer fired: %w", err)
	}
	if err := txn.Observer.RecordQueueEvent(ctx, &QueueEvent{
		NamespaceID: row.NamespaceID,
		Queue:       row.TaskQueue,
		Kind:        KindWorkflow,
		Event:       QueueEventAdd,
		At:          now,
	}); err != nil {
		return fmt.Errorf("apply timer fired: %w", err)
	}
	encoded, err := mutable.Encode()
	if err != nil {
		return err
	}
	row.NextEventID = nextID
	row.MutableState = encoded
	if err := txn.Rows.UpdateExecution(ctx, &Write{
		Row:               row,
		ExpectedDBVersion: previousVersion,
	}); err != nil {
		return fmt.Errorf("apply timer fired: %w", err)
	}
	if err := s.SyncCatalog(ctx, txn.Catalog, CatalogKey{
		NamespaceID: row.NamespaceID,
		RunID:       row.RunID,
	}, row.HistoryLength, row.HistoryBytes, "", nil); err != nil {
		return err
	}
	if err := txn.History.NotifyTasks(ctx, row.TaskQueue); err != nil {
		return fmt.Errorf("execution: notify tasks: %w", err)
	}
	return nil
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

// ApplyExecutionTimeout closes the chain on a fired
// execution/run timeout row (Appendix B; DECISIONS section
// 70(4)): ExecutionTimedOut with timeout_type recorded,
// catalog/current closed as timed_out, pending tasks and
// timers deleted — all in the processor's transaction. The
// caller holds the execution lock, the row is still running,
// and the timer row is already consumed. New-run creation on
// retry is M6.5 scope; new_run_id stays null until then.
func (s *Service) ApplyExecutionTimeout(ctx context.Context, txn *Transaction, row *Execution, kind string) error {
	timeoutType := TimeoutTypeExecution
	if kind == TimerRunTimeout {
		timeoutType = TimeoutTypeRun
	}
	// Workflow retry (§93(1)): a timeout retries like a
	// failure when a policy is set and attempts remain; the
	// successor mints here and new_run_id rides the event.
	mutable, err := DecodeMutableState(row.MutableState)
	if err != nil {
		return err
	}
	policy := RetryPolicyForRow(row)
	newRunID, decision, rerr := s.MaybeRetrySuccessor(ctx, txn, row, &mutable, policy, "TimeoutError", false, 0, txn.Clock.Now())
	if rerr != nil {
		return rerr
	}
	retryState := decision.RetryState
	// A no-policy timeout close records `timeout` (the M4.2
	// verified spelling): retry_policy_not_set is the
	// failure-path state, timeout is the timeout-path one.
	if retryState == "" || retryState == RetryStatePolicyNotSet {
		retryState = RetryStateTimeout
	}
	var newRunPtr *string
	if decision.Continue {
		text := newRunID.String()
		newRunPtr = &text
	}
	data, err := json.Marshal(map[string]any{
		"timeout_type": timeoutType,
		RetryStateKey:  retryState,
		NewRunIDKey:    newRunPtr,
	}, json.Deterministic(true))
	if err != nil {
		return fmt.Errorf("execution: execution timed out data: %w", err)
	}
	return s.Terminate(ctx, txn, &TerminateRequest{
		Execution: *row,
		Status:    StatusTimedOut,
		EventType: EventExecutionTimedOut,
		EventData: data,
	})
}
