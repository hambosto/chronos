package execution

import (
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"slices"
	"time"
	"uuid"
)

// RetryPolicyForRow decodes a run's stored retry policy
// (executions.retry_policy JSONB); nil when unset. Workflows
// have no retry policy unless one is set (Appendix B).
func RetryPolicyForRow(row *Execution) *RetryPolicyState {
	if len(row.RetryPolicy) == 0 {
		return nil
	}
	var policy RetryPolicyState
	if err := json.Unmarshal(row.RetryPolicy, &policy); err != nil {
		return nil
	}
	return &policy
}

// RetryDecision is the outcome of one workflow-retry
// evaluation (Appendix B): continue the chain with a
// successor run, or close terminally with the named state.
type RetryDecision struct {
	RetryState string
	Delay      time.Duration
	Continue   bool
}

// EvaluateWorkflowRetry decides whether a failed/timed-out
// run continues its chain (section 7.9/§93(1)): a policy must
// be set, the failure type must not be non-retryable
// (policy list or failure flag), and attempts must remain
// (maximum_attempts counts the first try, §69(4); 0 =
// unlimited). Cancel/terminate never reach here — the
// caller routes only failure/timeout closes.
func EvaluateWorkflowRetry(policy *RetryPolicyState, attempt int32, failureType string, nonRetryable bool) RetryDecision {
	if policy == nil {
		return RetryDecision{RetryState: RetryStatePolicyNotSet}
	}
	if nonRetryable || (failureType != "" && slices.Contains(policy.NonRetryableErrorTypes, failureType)) {
		return RetryDecision{RetryState: RetryStateNonRetryableFailure}
	}
	if policy.MaximumAttempts > 0 && attempt >= policy.MaximumAttempts {
		return RetryDecision{RetryState: RetryStateMaximumAttempts}
	}
	return RetryDecision{
		Continue:   true,
		RetryState: RetryStateInProgress,
		Delay:      policy.NextInterval(attempt),
	}
}

// ParseFailureType extracts (type, nonRetryable) from a
// failure payload: `{"type":..,"non_retryable":bool}` shapes
// (Appendix B typed failures).
func ParseFailureType(failure []byte) (string, bool) {
	if len(failure) == 0 {
		return "", false
	}
	var attrs struct {
		Type         string `json:"type"`
		NonRetryable bool   `json:"non_retryable"`
	}
	if err := json.Unmarshal(failure, &attrs); err != nil {
		return "", false
	}
	return attrs.Type, attrs.NonRetryable
}

// RetryNextIntervalOverride returns an application error's
// next_retry_delay override in nanoseconds (Appendix B:
// next-retry-delay overrides the computed interval).
func RetryNextIntervalOverride(failure []byte) int64 {
	if len(failure) == 0 {
		return 0
	}
	var attrs struct {
		NextRetryDelayNs int64 `json:"next_retry_delay_ns"`
	}
	if err := json.Unmarshal(failure, &attrs); err != nil {
		return 0
	}
	return attrs.NextRetryDelayNs
}

// MaybeRetrySuccessor creates the retry successor run when
// the decision continues the chain (section 7.9/§93(1)):
// ExecutionFailed/ExecutionTimedOut carrying new_run_id on
// the closing run + successor inserted in the same
// transaction (carried annotations/indexed attributes/input
// from the closing run; first_run lineage; attempt+1 chain
// counting). The caller appends the terminal event itself
// with the returned newRunID (or nil when terminal).
// Returns (newRunID, decision, error).
func (s *Service) MaybeRetrySuccessor(ctx context.Context, txn *Transaction, row *Execution, mutable *MutableState, policy *RetryPolicyState, failureType string, nonRetryable bool, overrideNs int64, now time.Time) (uuid.UUID, RetryDecision, error) {
	decision := EvaluateWorkflowRetry(policy, row.Attempt, failureType, nonRetryable)
	if !decision.Continue {
		return uuid.UUID{}, decision, nil
	}
	// Next-retry-delay override (Appendix B): an application
	// error's override replaces the computed interval, then the
	// maximum-interval cap applies (upstream nextBackoffInterval,
	// workflow/retry.go:99-106).
	if overrideNs > 0 {
		decision.Delay = min(time.Duration(overrideNs), time.Duration(policy.MaximumIntervalNs))
	}
	// Chain expiration guard (upstream nextBackoffInterval
	// expiration check, workflow/retry.go:108-110, ordered AFTER
	// the attempts check inside EvaluateWorkflowRetry): a
	// successor whose first task would land past the chain's
	// absolute execution expiration never starts; the run closes
	// with retry_state=timeout. The expiration is the inherited
	// absolute WorkflowExecutionExpirationTime
	// (mutable_state_impl.go:2962-2965).
	if row.ExecutionExpiration != nil && now.Add(decision.Delay).After(*row.ExecutionExpiration) {
		return uuid.UUID{}, RetryDecision{RetryState: RetryStateTimeout}, nil
	}
	newRunID := uuid.NewV7()
	if err := s.InsertRetrySuccessor(ctx, txn, row, mutable, policy, newRunID, decision.Delay, now); err != nil {
		return uuid.UUID{}, decision, err
	}
	return newRunID, decision, nil
}

// InsertRetrySuccessor writes the successor run for one
// workflow retry (§93(1) canonical path): same insert set as
// rollover successor, predecessor linkage via first_run_id,
// attempt incremented, first task delayed by the retry
// backoff. Original run ID copied in Started attrs (§93(2)).
func (s *Service) InsertRetrySuccessor(ctx context.Context, txn *Transaction, old *Execution, mutable *MutableState, _ *RetryPolicyState, newRunID uuid.UUID, delay time.Duration, now time.Time) error {
	var execTimeoutPtr, runTimeoutPtr *int32
	if old.ExecutionTimeoutS != nil {
		execTimeoutPtr = old.ExecutionTimeoutS
	}
	if old.RunTimeoutS != nil {
		runTimeoutPtr = old.RunTimeoutS
	}
	taskTimeout := old.TaskTimeoutS
	// Chain expiration inherits verbatim (upstream
	// WorkflowExecutionExpirationTime, retry.go:306-309).
	expiration := old.ExecutionExpiration
	retryPolicyJSON := old.RetryPolicy
	annotationsJSON := old.Annotations
	indexedJSON := old.IndexedAttributes
	startedData, err := json.Marshal(struct {
		Headers                map[string]string `json:"headers"`
		Annotations            map[string]string `json:"annotations"`
		IndexedAttributes      map[string]any    `json:"indexed_attributes"`
		WorkflowType           string            `json:"workflow_type"`
		TaskQueue              string            `json:"task_queue"`
		Identity               string            `json:"identity"`
		ContinuedFromRunID     string            `json:"continued_from_run_id"`
		OriginalExecutionRunID string            `json:"original_execution_run_id"`
		FirstRunID             string            `json:"first_run_id"`
		Input                  jsontext.Value    `json:"input"`
	}{
		WorkflowType:           old.WorkflowType,
		TaskQueue:              old.TaskQueue,
		Input:                  mutable.Input,
		Headers:                mutable.Headers,
		Annotations:            mutable.Annotations,
		IndexedAttributes:      mutable.IndexedAttributes,
		Identity:               mutable.Identity,
		ContinuedFromRunID:     old.RunID.String(),
		OriginalExecutionRunID: old.FirstRunID.String(),
		FirstRunID:             old.FirstRunID.String(),
	}, json.Deterministic(true))
	if err != nil {
		return fmt.Errorf("execution: retry started data: %w", err)
	}
	seedMutable := MutableState{
		Input:       mutable.Input,
		Headers:     mutable.Headers,
		Annotations: mutable.Annotations,
		Events: []MutableEventRef{
			{
				ID:   StartedEventID,
				Type: EventExecutionStarted,
			},
			{
				ID:   ScheduledEventID,
				Type: EventWorkflowTaskScheduled,
			},
		},
	}
	mutableJSON, err := seedMutable.Encode()
	if err != nil {
		return err
	}
	historyBytes := int64(len(startedData)) + int64(len("{}"))
	nextAttempt := old.Attempt + 1
	if err := txn.Rows.InsertExecution(ctx, &Execution{
		NamespaceID:         old.NamespaceID,
		WorkflowID:          old.WorkflowID,
		RunID:               newRunID,
		Kind:                KindWorkflow,
		WorkflowType:        old.WorkflowType,
		TaskQueue:           old.TaskQueue,
		State:               StateRunning,
		Status:              StatusRunning,
		NextEventID:         NextEventID,
		DBVersion:           InitialDBVersion,
		ExecutionTimeoutS:   execTimeoutPtr,
		RunTimeoutS:         runTimeoutPtr,
		TaskTimeoutS:        taskTimeout,
		RetryPolicy:         retryPolicyJSON,
		Attempt:             nextAttempt,
		FirstRunID:          old.FirstRunID,
		Annotations:         annotationsJSON,
		IndexedAttributes:   indexedJSON,
		PriorityKey:         old.PriorityKey,
		MutableState:        mutableJSON,
		HistoryLength:       ScheduledHistoryLength,
		HistoryBytes:        historyBytes,
		StartTime:           now,
		ExecutionExpiration: expiration,
	}); err != nil {
		return fmt.Errorf("retry successor insert: %w", err)
	}
	if err := txn.Current.UpsertCurrent(ctx, &Current{
		NamespaceID: old.NamespaceID,
		WorkflowID:  old.WorkflowID,
		RunID:       newRunID,
		State:       StateRunning,
		Status:      StatusRunning,
	}); err != nil {
		return fmt.Errorf("retry successor current: %w", err)
	}
	if err := txn.History.AppendEvents(ctx, []Event{
		{
			NamespaceID: old.NamespaceID,
			WorkflowID:  old.WorkflowID,
			RunID:       newRunID,
			EventID:     StartedEventID,
			Type:        EventExecutionStarted,
			Timestamp:   now,
			Data:        startedData,
		},
		{
			NamespaceID: old.NamespaceID,
			WorkflowID:  old.WorkflowID,
			RunID:       newRunID,
			EventID:     ScheduledEventID,
			Type:        EventWorkflowTaskScheduled,
			Timestamp:   now,
			Data:        []byte("{}"),
		},
	}); err != nil {
		return fmt.Errorf("retry successor history: %w", err)
	}
	visibleAt := now.Add(delay)
	if err := txn.WorkflowTasks.InsertQueueTask(ctx, &QueueTask{
		NamespaceID:      old.NamespaceID,
		Queue:            old.TaskQueue,
		Kind:             KindWorkflow,
		WorkflowID:       old.WorkflowID,
		RunID:            newRunID,
		ScheduledEventID: ScheduledEventID,
		Attempt:          1,
		Priority:         MaxTaskPriority - old.PriorityKey,
		FairnessWeight:   1,
		VisibleAt:        visibleAt,
	}); err != nil {
		return fmt.Errorf("retry successor queue: %w", err)
	}
	if err := txn.Observer.RecordQueueEvent(ctx, &QueueEvent{
		NamespaceID: old.NamespaceID,
		Queue:       old.TaskQueue,
		Kind:        KindWorkflow,
		Event:       QueueEventAdd,
		At:          now,
	}); err != nil {
		return fmt.Errorf("retry successor observer: %w", err)
	}
	if execTimeoutPtr != nil {
		fireAt := now.Add(time.Duration(*execTimeoutPtr) * time.Second)
		if expiration != nil {
			fireAt = *expiration
		}
		if err := txn.Timers.InsertTimer(ctx, &Timer{
			NamespaceID: old.NamespaceID,
			WorkflowID:  old.WorkflowID,
			RunID:       newRunID,
			Kind:        TimerExecutionTimeout,
			FireAt:      fireAt,
		}); err != nil {
			return fmt.Errorf("retry successor timer: %w", err)
		}
	}
	if runTimeoutPtr != nil {
		if err := txn.Timers.InsertTimer(ctx, &Timer{
			NamespaceID: old.NamespaceID,
			WorkflowID:  old.WorkflowID,
			RunID:       newRunID,
			Kind:        TimerRunTimeout,
			FireAt:      now.Add(time.Duration(*runTimeoutPtr) * time.Second),
		}); err != nil {
			return fmt.Errorf("retry successor timer: %w", err)
		}
	}
	historyLength := int64(ScheduledHistoryLength)
	historySize := historyBytes
	transitions := int64(1)
	if err := txn.Catalog.InsertCatalog(ctx, &Catalog{
		NamespaceID:          old.NamespaceID,
		WorkflowID:           old.WorkflowID,
		RunID:                newRunID,
		Kind:                 KindWorkflow,
		WorkflowType:         old.WorkflowType,
		Status:               StatusRunning,
		TaskQueue:            old.TaskQueue,
		StartTime:            now,
		Annotations:          annotationsJSON,
		IndexedAttributes:    indexedJSON,
		HistoryLength:        &historyLength,
		HistorySizeBytes:     &historySize,
		StateTransitionCount: &transitions,
	}); err != nil {
		return fmt.Errorf("retry successor catalog: %w", err)
	}
	if err := txn.History.NotifyTasks(ctx, old.TaskQueue); err != nil {
		return fmt.Errorf("execution: notify retry successor tasks: %w", err)
	}
	return nil
}
