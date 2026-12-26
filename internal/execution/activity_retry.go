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
// failure payload for one timeout kind (Appendix B).
func ActivityTimeoutFailure(kind string) []byte {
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
	var failureAttrs struct {
		NonRetryable     bool  `json:"non_retryable"`
		NextRetryDelayNs int64 `json:"next_retry_delay_ns"`
	}
	decodeOK := json.Unmarshal(failure, &failureAttrs) == nil
	nonRetryable := decodeOK && failureAttrs.NonRetryable ||
		slices.Contains(policy.NonRetryableErrorTypes, failureType)
	exhausted := policy.MaximumAttempts > 0 && act.Attempt >= policy.MaximumAttempts
	if nonRetryable || exhausted {
		retryState := RetryStateMaximumAttempts
		if nonRetryable {
			retryState = RetryStateNonRetryableFailure
		} else if timeoutKind != "" {
			retryState = RetryStateTimeout
		}
		err := s.AppendActivityTerminal(ctx, txn, row, mutable, act, key, terminalType, failure, failureType, retryState)
		return err == nil, err
	}
	delay := policy.NextInterval(act.Attempt)
	if decodeOK && failureAttrs.NextRetryDelayNs > 0 {
		delay = time.Duration(failureAttrs.NextRetryDelayNs)
	}
	now := txn.Clock.Now()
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
