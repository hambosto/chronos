package execution

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"
	"uuid"

	"github.com/hambosto/chronos/internal/persistence"
)

// ActivityCompleteRequest carries one activity completion by
// task token (I6; first terminal outcome wins, DECISIONS §69).
type ActivityCompleteRequest struct {
	Token  []byte
	Result []byte
}

// ActivityFailRequest carries one activity failure by task
// token: the failure payload plus an optional explicit type
// (the payload's own type wins when the field is empty).
type ActivityFailRequest struct {
	Token       []byte
	Failure     []byte
	FailureType string
}

// ActivityCompleteByIDRequest carries one completion addressed
// by workflow/activity ID with an optional run ID (section
// 7.4 async completion, A04).
type ActivityCompleteByIDRequest struct {
	NamespaceID uuid.UUID
	WorkflowID  string
	ActivityID  string
	RunID       uuid.UUID
	Result      []byte
}

// ActivityFailByIDRequest carries one failure addressed by
// workflow/activity ID with an optional run ID.
type ActivityFailByIDRequest struct {
	NamespaceID uuid.UUID
	WorkflowID  string
	ActivityID  string
	RunID       uuid.UUID
	Failure     []byte
	FailureType string
}

// CompleteActivity records ActivityCompleted for the token's
// attempt and delivers it (buffered behind an outstanding
// workflow task, or appended with a fresh workflow task).
func (s *Service) CompleteActivity(ctx context.Context, in ActivityCompleteRequest) error {
	if ctx == nil {
		return persistence.ErrNilContext
	}
	decoded, err := DecodeActivityTaskToken(in.Token)
	if err != nil {
		return err
	}
	return s.persistence.Transact(ctx, func(ctx context.Context, tx Tx) error {
		row, act, mutable, key, err := s.LockedActivity(ctx, tx, decoded)
		if err != nil {
			return err
		}
		result := in.Result
		if len(result) == 0 {
			result = []byte("null")
		}
		return s.AppendActivityTerminal(ctx, tx, row, mutable, act, key, EventActivityCompleted, json.RawMessage(result), "", "")
	})
}

// FailActivity resolves one activity failure through the
// retry policy (A01): retryable failures requeue silently,
// terminal failures append the final event.
func (s *Service) FailActivity(ctx context.Context, in ActivityFailRequest) error {
	if ctx == nil {
		return persistence.ErrNilContext
	}
	decoded, err := DecodeActivityTaskToken(in.Token)
	if err != nil {
		return err
	}
	return s.persistence.Transact(ctx, func(ctx context.Context, tx Tx) error {
		row, act, mutable, key, err := s.LockedActivity(ctx, tx, decoded)
		if err != nil {
			return err
		}
		failureType := in.FailureType
		if failureType == "" && len(in.Failure) > 0 {
			var attrs struct {
				Type string `json:"type"`
			}
			if jsonErr := json.Unmarshal(in.Failure, &attrs); jsonErr == nil {
				failureType = attrs.Type
			}
		}
		if failureType == "" {
			failureType = "ApplicationError"
		}
		failure := in.Failure
		if len(failure) == 0 {
			failure = []byte("null")
		}
		_, resolveErr := s.ResolveActivityFailure(ctx, tx, row, mutable, act, key, json.RawMessage(failure), failureType, "")
		return resolveErr
	})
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
	tx Tx,
	row Execution,
	mutable MutableState,
	act *ActivityState,
	key string,
	failure json.RawMessage,
	failureType string,
	timeoutKind string,
) (bool, error) {
	terminalType := EventActivityFailed
	if timeoutKind != "" {
		terminalType = EventActivityTimedOut
	}
	if !act.HasRetryPolicy() {
		err := s.AppendActivityTerminal(ctx, tx, row, mutable, act, key, terminalType, failure, failureType, RetryStatePolicyNotSet)
		return err == nil, err
	}
	policy := act.RetryPolicy
	var failureAttrs struct {
		NonRetryable     bool  `json:"non_retryable"`
		NextRetryDelayNs int64 `json:"next_retry_delay_ns"`
	}
	decodeOK := json.Unmarshal(failure, &failureAttrs) == nil
	nonRetryable := decodeOK && failureAttrs.NonRetryable
	for _, listed := range policy.NonRetryableErrorTypes {
		if listed == failureType {
			nonRetryable = true
		}
	}
	exhausted := policy.MaximumAttempts > 0 && act.Attempt >= policy.MaximumAttempts
	if nonRetryable || exhausted {
		retryState := RetryStateMaximumAttempts
		if nonRetryable {
			retryState = RetryStateNonRetryableFailure
		} else if timeoutKind != "" {
			retryState = RetryStateTimeout
		}
		err := s.AppendActivityTerminal(ctx, tx, row, mutable, act, key, terminalType, failure, failureType, retryState)
		return err == nil, err
	}
	delay := policy.NextInterval(act.Attempt)
	if decodeOK && failureAttrs.NextRetryDelayNs > 0 {
		delay = time.Duration(failureAttrs.NextRetryDelayNs)
	}
	now := tx.Now()
	act.Attempt++
	act.Status = ActivityStatusScheduled
	act.LastFailure = failure
	act.LastFailureType = failureType
	act.LastFailureRetryState = RetryStateInProgress
	if err := tx.DeleteActivityQueueTaskByScheduled(ctx, Key{
		NamespaceID: row.NamespaceID, WorkflowID: row.WorkflowID, RunID: row.RunID,
	}, act.ScheduledEventID); err != nil {
		return false, fmt.Errorf("execution: delete activity queue row: %w", err)
	}
	// Per-attempt timers died with the attempt; the overall
	// schedule-to-close row stays armed across retries.
	for _, kind := range []string{TimerActivityStartToClose, TimerActivityHeartbeat} {
		if err := tx.DeleteActivityTimerByKind(ctx, Key{
			NamespaceID: row.NamespaceID, WorkflowID: row.WorkflowID, RunID: row.RunID,
		}, act.ScheduledEventID, kind); err != nil {
			return false, fmt.Errorf("execution: delete attempt timer: %w", err)
		}
	}
	if err := tx.InsertQueueTask(ctx, QueueTask{
		NamespaceID: row.NamespaceID, Queue: act.TaskQueue, Kind: KindActivity,
		WorkflowID: row.WorkflowID, RunID: row.RunID,
		ScheduledEventID: act.ScheduledEventID, Attempt: act.Attempt,
		Priority: 6 - act.Priority, FairnessWeight: 1, Vtime: 0,
		VisibleAt: now.Add(delay),
	}); err != nil {
		return false, err
	}
	if err := tx.RecordQueueEvent(ctx, QueueEvent{
		NamespaceID: row.NamespaceID, Queue: act.TaskQueue, Kind: KindActivity,
		Event: "add", At: now,
	}); err != nil {
		return false, err
	}
	encoded, err := mutable.Encode()
	if err != nil {
		return false, err
	}
	previousVersion := row.DbVersion
	row.DbVersion++
	row.MutableState = encoded
	if err := tx.UpdateExecution(ctx, Write{Row: row, ExpectedDbVersion: previousVersion}); err != nil {
		return false, err
	}
	if err := tx.NotifyTasks(ctx, act.TaskQueue); err != nil {
		return false, err
	}
	return false, nil
}

// CompleteActivityByID completes one open activity addressed
// by workflow/activity ID (optional run ID narrows to one run;
// empty resolves the current run, section 7.4). Any later
// completion is rejected (first terminal outcome wins, §69).
func (s *Service) CompleteActivityByID(ctx context.Context, in ActivityCompleteByIDRequest) error {
	if ctx == nil {
		return persistence.ErrNilContext
	}
	return s.persistence.Transact(ctx, func(ctx context.Context, tx Tx) error {
		row, act, mutable, actKey, err := s.LockedActivityByID(ctx, tx, in.NamespaceID, in.WorkflowID, in.ActivityID, in.RunID)
		if err != nil {
			return err
		}
		result := in.Result
		if len(result) == 0 {
			result = []byte("null")
		}
		return s.AppendActivityTerminal(ctx, tx, row, mutable, act, actKey, EventActivityCompleted, json.RawMessage(result), "", "")
	})
}

// FailActivityByID fails one open activity addressed by
// workflow/activity ID through the retry policy (A01).
func (s *Service) FailActivityByID(ctx context.Context, in ActivityFailByIDRequest) error {
	if ctx == nil {
		return persistence.ErrNilContext
	}
	return s.persistence.Transact(ctx, func(ctx context.Context, tx Tx) error {
		row, act, mutable, actKey, err := s.LockedActivityByID(ctx, tx, in.NamespaceID, in.WorkflowID, in.ActivityID, in.RunID)
		if err != nil {
			return err
		}
		failureType := in.FailureType
		if failureType == "" && len(in.Failure) > 0 {
			var attrs struct {
				Type string `json:"type"`
			}
			if jsonErr := json.Unmarshal(in.Failure, &attrs); jsonErr == nil {
				failureType = attrs.Type
			}
		}
		if failureType == "" {
			failureType = "ApplicationError"
		}
		failure := in.Failure
		if len(failure) == 0 {
			failure = []byte("null")
		}
		_, resolveErr := s.ResolveActivityFailure(ctx, tx, row, mutable, act, actKey, json.RawMessage(failure), failureType, "")
		return resolveErr
	})
}

// LockedActivityByID locks the execution for one by-ID
// completion and validates the activity is open and running
// in the resolved run (§7.4; closed workflows reject late
// completions the same way). Unknown activity is
// ErrStaleActivityToken (first-terminal-wins, §69).
func (s *Service) LockedActivityByID(
	ctx context.Context,
	tx Tx,
	namespaceID uuid.UUID,
	workflowID string,
	activityID string,
	runID uuid.UUID,
) (Execution, *ActivityState, MutableState, string, error) {
	if runID == (uuid.UUID{}) {
		current, err := tx.CurrentRun(ctx, CurrentKey{
			NamespaceID: namespaceID, WorkflowID: workflowID,
		})
		if err != nil {
			if errors.Is(err, persistence.ErrNoRows) {
				return Execution{}, nil, MutableState{}, "", ErrStaleActivityToken
			}
			return Execution{}, nil, MutableState{}, "", fmt.Errorf("execution: current run: %w", err)
		}
		runID = current.RunID
	}
	row, err := tx.LockExecution(ctx, Key{
		NamespaceID: namespaceID, WorkflowID: workflowID, RunID: runID,
	})
	if err != nil {
		if errors.Is(err, persistence.ErrNoRows) {
			return Execution{}, nil, MutableState{}, "", ErrStaleActivityToken
		}
		return Execution{}, nil, MutableState{}, "", fmt.Errorf("execution: lock execution: %w", err)
	}
	if row.State == StateClosed {
		return Execution{}, nil, MutableState{}, "", ErrStaleActivityToken
	}
	mutable, err := DecodeMutableState(row.MutableState)
	if err != nil {
		return Execution{}, nil, MutableState{}, "", err
	}
	act, open := mutable.Activities[activityID]
	if !open || act.Status != ActivityStatusRunning {
		return Execution{}, nil, MutableState{}, "", ErrStaleActivityToken
	}
	return row, act, mutable, activityID, nil
}

// LockedActivity locks the execution for one activity token and
// validates attempt + running status (I6). Any mismatch —
// unknown activity, superseded attempt, already-terminal — is
// ErrStaleActivityToken; a closed workflow rejects late
// completions the same way (§69 first-terminal-wins).
func (s *Service) LockedActivity(ctx context.Context, tx Tx, decoded ActivityTaskToken) (Execution, *ActivityState, MutableState, string, error) {
	row, err := tx.LockExecution(ctx, Key{
		NamespaceID: decoded.NamespaceID,
		WorkflowID:  decoded.WorkflowID,
		RunID:       decoded.RunID,
	})
	if err != nil {
		if errors.Is(err, persistence.ErrNoRows) {
			return Execution{}, nil, MutableState{}, "", ErrStaleActivityToken
		}
		return Execution{}, nil, MutableState{}, "", fmt.Errorf("execution: lock execution: %w", err)
	}
	if row.State == StateClosed {
		return Execution{}, nil, MutableState{}, "", ErrStaleActivityToken
	}
	mutable, err := DecodeMutableState(row.MutableState)
	if err != nil {
		return Execution{}, nil, MutableState{}, "", err
	}
	act, key, found := mutable.ActivityByScheduled(decoded.ScheduledEventID)
	if !found || act.Attempt != decoded.Attempt || act.Status != ActivityStatusRunning {
		return Execution{}, nil, MutableState{}, "", ErrStaleActivityToken
	}
	return row, act, mutable, key, nil
}

// AppendActivityTerminal closes one open activity in the
// caller's transaction: it records the deferred ActivityStarted
// (retry-policy presence) plus the terminal event, removes the
// activity and its lease row, and delivers the events —
// buffered behind an outstanding workflow task (§7.2.5) or
// appended directly followed by a fresh workflow task. The
// caller holds the execution lock and validated the outcome.
func (s *Service) AppendActivityTerminal(
	ctx context.Context,
	tx Tx,
	row Execution,
	mutable MutableState,
	act *ActivityState,
	key string,
	terminalType string,
	payload json.RawMessage,
	failureType string,
	retryState string,
) error {
	now := tx.Now()
	nextID := row.NextEventID
	var events []persistence.Event
	if act.HasRetryPolicy() && act.StartedEventID == 0 {
		startedData, err := json.Marshal(map[string]any{
			"scheduled_event_id": act.ScheduledEventID,
			"identity":           act.Identity,
			"attempt":            act.Attempt,
			"last_failure":       act.LastFailure,
		})
		if err != nil {
			return fmt.Errorf("execution: started data: %w", err)
		}
		events = append(events, persistence.Event{
			NamespaceID: row.NamespaceID, WorkflowID: row.WorkflowID, RunID: row.RunID,
			EventID: nextID, Type: EventActivityStarted, Timestamp: now, Data: startedData,
		})
		act.StartedEventID = nextID
		nextID++
	}
	terminalData, err := act.TerminalData(terminalType, payload, failureType, retryState)
	if err != nil {
		return err
	}
	events = append(events, persistence.Event{
		NamespaceID: row.NamespaceID, WorkflowID: row.WorkflowID, RunID: row.RunID,
		EventID: nextID, Type: terminalType, Timestamp: now, Data: terminalData,
	})
	nextID++
	delete(mutable.Activities, key)
	if err := tx.DeleteActivityQueueTaskByScheduled(ctx, Key{
		NamespaceID: row.NamespaceID, WorkflowID: row.WorkflowID, RunID: row.RunID,
	}, act.ScheduledEventID); err != nil {
		return fmt.Errorf("execution: delete activity queue row: %w", err)
	}
	if err := tx.DeleteActivityTimers(ctx, Key{
		NamespaceID: row.NamespaceID, WorkflowID: row.WorkflowID, RunID: row.RunID,
	}, act.ScheduledEventID); err != nil {
		return fmt.Errorf("execution: delete activity timers: %w", err)
	}
	previousVersion := row.DbVersion
	row.DbVersion++
	if mutable.WorkflowTask != nil {
		for _, event := range events {
			mutable.BufferedEvents = append(mutable.BufferedEvents, BufferedEvent{
				Type: event.Type, Data: event.Data,
			})
		}
		mutable.WorkflowTask.DbVersion = row.DbVersion
		encoded, err := mutable.Encode()
		if err != nil {
			return err
		}
		row.MutableState = encoded
		return tx.UpdateExecution(ctx, Write{Row: row, ExpectedDbVersion: previousVersion})
	}
	if err := tx.AppendEvents(ctx, events); err != nil {
		return err
	}
	for _, event := range events {
		mutable.AppendEventRef(event.EventID, event.Type)
		row.HistoryLength++
		row.HistoryBytes += int64(len(event.Data))
	}
	workflowScheduledID := nextID
	if err := tx.AppendEvents(ctx, []persistence.Event{{
		NamespaceID: row.NamespaceID, WorkflowID: row.WorkflowID, RunID: row.RunID,
		EventID: workflowScheduledID, Type: EventWorkflowTaskScheduled,
		Timestamp: now, Data: []byte("{}"),
	}}); err != nil {
		return err
	}
	mutable.AppendEventRef(workflowScheduledID, EventWorkflowTaskScheduled)
	row.HistoryLength++
	row.HistoryBytes += 2
	nextID++
	if err := tx.InsertQueueTask(ctx, QueueTask{
		NamespaceID: row.NamespaceID, Queue: row.TaskQueue, Kind: KindWorkflow,
		WorkflowID: row.WorkflowID, RunID: row.RunID,
		ScheduledEventID: workflowScheduledID, Attempt: 1,
		Priority: 3, FairnessWeight: 1, Vtime: 0, VisibleAt: now,
	}); err != nil {
		return err
	}
	if err := tx.RecordQueueEvent(ctx, QueueEvent{
		NamespaceID: row.NamespaceID, Queue: row.TaskQueue, Kind: KindWorkflow,
		Event: "add", At: now,
	}); err != nil {
		return err
	}
	encoded, err := mutable.Encode()
	if err != nil {
		return err
	}
	row.NextEventID = nextID
	row.MutableState = encoded
	if err := tx.UpdateExecution(ctx, Write{Row: row, ExpectedDbVersion: previousVersion}); err != nil {
		return err
	}
	if err := s.SyncCatalog(ctx, tx, CatalogKey{
		NamespaceID: row.NamespaceID, RunID: row.RunID,
	}, row.HistoryLength, row.HistoryBytes, "", nil); err != nil {
		return err
	}
	return tx.NotifyTasks(ctx, row.TaskQueue)
}

// TerminalData builds one terminal activity event's attributes
// (Appendix C shapes per terminal kind).
func (a *ActivityState) TerminalData(
	terminalType string,
	payload json.RawMessage,
	failureType string,
	retryState string,
) ([]byte, error) {
	var data []byte
	var err error
	switch terminalType {
	case EventActivityCompleted:
		data, err = json.Marshal(map[string]any{
			"result":             payload,
			"scheduled_event_id": a.ScheduledEventID,
			"started_event_id":   a.StartedEventID,
			"identity":           a.Identity,
		})
	case EventActivityCanceled:
		data, err = json.Marshal(map[string]any{
			"details":                          payload,
			"latest_cancel_requested_event_id": a.LatestCancelRequestedID,
			"scheduled_event_id":               a.ScheduledEventID,
			"started_event_id":                 a.StartedEventID,
			"identity":                         a.Identity,
		})
	default:
		attrs := map[string]any{
			"failure":            payload,
			"scheduled_event_id": a.ScheduledEventID,
			"started_event_id":   a.StartedEventID,
			"retry_state":        retryState,
		}
		if failureType != "" {
			attrs["failure_type"] = failureType
		}
		if terminalType == EventActivityFailed {
			attrs["identity"] = a.Identity
		}
		data, err = json.Marshal(attrs)
	}
	if err != nil {
		return nil, fmt.Errorf("execution: terminal data: %w", err)
	}
	return data, nil
}
