package execution

import (
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"slices"
	"time"
)

// ActivityTimeoutFailure builds the recorded TimeoutError
// failure payload for one timeout kind (Appendix B), carrying
// the last heartbeat details (upstream
// TimeoutFailureInfo.LastHeartbeatDetails,
// timer_queue_active_task_executor.go:360).
func ActivityTimeoutFailure(kind string, heartbeatDetails jsontext.Value) []byte {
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
	if len(heartbeatDetails) == 0 {
		return fmt.Appendf(nil, `{"type":"TimeoutError","kind":%q,"message":%q}`, kind, message)
	}
	return fmt.Appendf(nil, `{"type":"TimeoutError","kind":%q,"message":%q,"heartbeat_details":%s}`, kind, message, heartbeatDetails)
}

// ResolveActivityFailure applies the retry policy to one
// failed attempt inside the caller's transaction (section 7.4,
// A01): non-retryable types and exhausted attempts append the
// terminal event (ActivityFailed, or ActivityTimedOut when
// timeoutKind is set); otherwise the attempt requeues at the
// exact backoff (next-retry-delay override wins) with no
// history event. Returns done=true when the activity closed
// (terminal append, possibly buffered), false when it requeued.
func (s *Service) ResolveActivityFailure(
	ctx context.Context,
	txn *Transaction,
	row *Execution,
	mutable *MutableState,
	act *ActivityState,
	key string,
	failure jsontext.Value,
	failureType string,
	timeoutKind string,
) (bool, error) {
	terminalType := EventActivityFailed
	if timeoutKind != "" {
		terminalType = EventActivityTimedOut
	}
	if !act.HasRetryPolicy() {
		err := s.AppendActivityTerminal(ctx, txn, row, mutable, act, key, terminalType, failure, failureType, RetryStatePolicyNotSet)
		return err == nil, err
	}
	policy := act.RetryPolicy
	now := txn.Clock.Now()
	// Upstream RetryActivity ordering (mutable_state_impl.go:
	// 7000-7076): no-policy, then CancelRequested →
	// RETRY_STATE_CANCEL_REQUESTED, then S2S/S2C timeout state,
	// then IsRetryableFailure, then nextBackoffInterval
	// (attempts → cap → expiration). S2S/S2C timeouts never reach
	// here (terminal in ApplyActivityTimer), so the
	// cancel-requested check leads.
	if act.CancelRequested {
		err := s.AppendActivityTerminal(ctx, txn, row, mutable, act, key, terminalType, failure, failureType, RetryStateCancelRequested)
		return err == nil, err
	}
	var failureAttrs struct {
		NonRetryable     bool  `json:"non_retryable"`
		NextRetryDelayNs int64 `json:"next_retry_delay_ns"`
	}
	decodeOK := json.Unmarshal(failure, &failureAttrs) == nil
	// Non-retryable match (upstream IsRetryableFailure,
	// retrypolicy/retry_policy.go:36-62): the failure flag, the
	// type list, and — for START_TO_CLOSE/HEARTBEAT timeouts —
	// the TemporalTimeout:<TYPE> list entries.
	timeoutListed := timeoutKind == TimeoutKindStartToClose || timeoutKind == TimeoutKindHeartbeat
	nonRetryable := decodeOK && failureAttrs.NonRetryable ||
		slices.Contains(policy.NonRetryableErrorTypes, failureType) ||
		(timeoutListed && slices.Contains(policy.NonRetryableErrorTypes, TimeoutFailureTypePrefix+timeoutKind))
	// Upstream nextBackoffInterval ordering (workflow/retry.go:
	// 95-110): attempts check first, then the expiration check
	// (now+interval past the schedule-to-close deadline).
	exhausted := policy.MaximumAttempts > 0 && act.Attempt >= policy.MaximumAttempts
	if nonRetryable || exhausted {
		retryState := RetryStateMaximumAttempts
		if nonRetryable {
			retryState = RetryStateNonRetryableFailure
		}
		err := s.AppendActivityTerminal(ctx, txn, row, mutable, act, key, terminalType, failure, failureType, retryState)
		return err == nil, err
	}
	delay := policy.NextInterval(act.Attempt)
	if decodeOK && failureAttrs.NextRetryDelayNs > 0 {
		// Override replaces the computed interval, then the
		// maximum-interval cap applies (workflow/retry.go:104-106).
		delay = min(time.Duration(failureAttrs.NextRetryDelayNs), time.Duration(policy.MaximumIntervalNs))
	}
	if act.ScheduleToCloseNs > 0 && act.FirstScheduledNs > 0 {
		deadline := time.Unix(0, act.FirstScheduledNs).Add(time.Duration(act.ScheduleToCloseNs))
		if now.Add(delay).After(deadline) {
			err := s.AppendActivityTerminal(ctx, txn, row, mutable, act, key, terminalType, failure, failureType, RetryStateTimeout)
			return err == nil, err
		}
	}
	act.Attempt++
	act.Status = ActivityStatusScheduled
	act.LastFailure = failure
	act.LastFailureType = failureType
	act.LastFailureRetryState = RetryStateInProgress
	if err := txn.ActivityTasks.DeleteActivityQueueTaskByScheduled(ctx, Key{
		NamespaceID: row.NamespaceID,
		WorkflowID:  row.WorkflowID,
		RunID:       row.RunID,
	}, act.ScheduledEventID); err != nil {
		return false, fmt.Errorf("execution: delete activity queue row: %w", err)
	}
	// Per-attempt timers died with the attempt; the overall
	// schedule-to-close row stays armed across retries.
	for _, kind := range []string{
		TimerActivityStartToClose,
		TimerActivityHeartbeat,
	} {
		if err := txn.Timers.DeleteActivityTimerByKind(ctx, Key{
			NamespaceID: row.NamespaceID,
			WorkflowID:  row.WorkflowID,
			RunID:       row.RunID,
		}, act.ScheduledEventID, kind); err != nil {
			return false, fmt.Errorf("execution: delete attempt timer: %w", err)
		}
	}
	// Re-arm schedule-to-start for the new attempt at its
	// visibility moment (upstream per-attempt S2S timer,
	// timer_sequence.go:295-323): without it a retry queued
	// behind backoff never times out on attempt >= 2.
	if act.ScheduleToStartNs > 0 {
		newAttempt := act.Attempt
		if err := txn.Timers.InsertTimer(ctx, &Timer{
			NamespaceID: row.NamespaceID,
			WorkflowID:  row.WorkflowID,
			RunID:       row.RunID,
			Kind:        TimerActivityScheduleToStart,
			FireAt:      now.Add(delay).Add(time.Duration(act.ScheduleToStartNs)),
			EventID:     &act.ScheduledEventID,
			Attempt:     &newAttempt,
			Version:     0,
			Payload:     act.TimerPayload(),
		}); err != nil {
			return false, fmt.Errorf("execution: re-arm schedule-to-start timer: %w", err)
		}
	}
	if err := txn.WorkflowTasks.InsertQueueTask(ctx, &QueueTask{
		NamespaceID:      row.NamespaceID,
		Queue:            act.TaskQueue,
		Kind:             KindActivity,
		WorkflowID:       row.WorkflowID,
		RunID:            row.RunID,
		ScheduledEventID: act.ScheduledEventID,
		Attempt:          act.Attempt,
		Priority:         MaxTaskPriority - act.Priority,
		FairnessWeight:   1,
		Vtime:            0,
		VisibleAt:        now.Add(delay),
	}); err != nil {
		return false, fmt.Errorf("resolve activity failure: %w", err)
	}
	if err := txn.Observer.RecordQueueEvent(ctx, &QueueEvent{
		NamespaceID: row.NamespaceID,
		Queue:       act.TaskQueue,
		Kind:        KindActivity,
		Event:       QueueEventAdd,
		At:          now,
	}); err != nil {
		return false, fmt.Errorf("resolve activity failure: %w", err)
	}
	encoded, err := mutable.Encode()
	if err != nil {
		return false, err
	}
	previousVersion := row.DBVersion
	row.DBVersion++
	row.MutableState = encoded
	if err := txn.Rows.UpdateExecution(ctx, &Write{
		Row:               row,
		ExpectedDBVersion: previousVersion,
	}); err != nil {
		return false, fmt.Errorf("resolve activity failure: %w", err)
	}
	if err := txn.History.NotifyTasks(ctx, act.TaskQueue); err != nil {
		return false, fmt.Errorf("resolve activity failure: %w", err)
	}
	return false, nil
}
