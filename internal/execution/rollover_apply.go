package execution

import (
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"maps"
	"time"
	"uuid"

	"github.com/ccoveille/go-safecast/v2"
)

// ApplyRollover closes the current run and creates its
// successor in one transaction (section 7.9): pending
// activities/timers close as aborted state in the OLD run
// history (§93(6)), open children close per their stored
// parent-close policies synchronously (§92/§93(5)), the old
// run closes with ExecutionRolledOver, and the new run
// starts with carried annotations/indexed attributes/input
// (plus last completion result in its ExecutionStarted §93(12)).
// one transaction — the caller holds the old run lock and
// already appended WorkflowTaskCompleted + this batch prefix.
// Returns the extended batch and counters; newRunID is
// recorded on the ExecutionRolledOver event.
func (s *Service) ApplyRollover(ctx context.Context, txn *Transaction, row *Execution, mutable *MutableState, attrs *RolloverAttributes, batch []Event, nextID, historyLen, historyBytes int64, now time.Time) (outBatch []Event, outNextID, outHistoryLen, outHistoryBytes int64, err error) {
	// Pending activities/timers abort in the old run (§93(6)):
	// ActivityCanceled/TimerCanceled with aborted details,
	// mutable state drops them; their queue/timer rows delete.
	for activityID, act := range mutable.Activities {
		data, err := json.Marshal(map[string]any{
			DetailsKey:                 jsontext.Value([]byte(`"` + AbortedByRolloverDetails + `"`)),
			LatestCancelRequestedIDKey: act.LatestCancelRequestedID,
			ScheduledEventIDKey:        act.ScheduledEventID,
			StartedEventIDKey:          act.StartedEventID,
			IdentityKey:                act.Identity,
		}, json.Deterministic(true))
		if err != nil {
			return nil, 0, 0, 0, fmt.Errorf("execution: aborted activity data: %w", err)
		}
		batch = append(batch, Event{
			NamespaceID: row.NamespaceID,
			WorkflowID:  row.WorkflowID,
			RunID:       row.RunID,
			EventID:     nextID,
			Type:        EventActivityCanceled,
			Timestamp:   now,
			Data:        data,
		})
		mutable.AppendEventRef(nextID, EventActivityCanceled)
		nextID++
		historyLen++
		historyBytes += int64(len(data))
		if err := txn.ActivityTasks.DeleteActivityQueueTaskByScheduled(ctx, Key{
			NamespaceID: row.NamespaceID,
			WorkflowID:  row.WorkflowID,
			RunID:       row.RunID,
		}, act.ScheduledEventID); err != nil {
			return nil, 0, 0, 0, fmt.Errorf("apply rollover: %w", err)
		}
		if err := txn.Timers.DeleteActivityTimers(ctx, Key{
			NamespaceID: row.NamespaceID,
			WorkflowID:  row.WorkflowID,
			RunID:       row.RunID,
		}, act.ScheduledEventID); err != nil {
			return nil, 0, 0, 0, fmt.Errorf("apply rollover: %w", err)
		}
		delete(mutable.Activities, activityID)
	}
	for timerID, timer := range mutable.Timers {
		data, err := json.Marshal(map[string]any{
			TimerIDKey:                      timerID,
			StartedEventIDKey:               timer.ScheduledEventID,
			WorkflowTaskCompletedEventIDKey: int64(0),
			DetailsKey:                      AbortedByRolloverDetails,
		}, json.Deterministic(true))
		if err != nil {
			return nil, 0, 0, 0, fmt.Errorf("execution: aborted timer data: %w", err)
		}
		batch = append(batch, Event{
			NamespaceID: row.NamespaceID,
			WorkflowID:  row.WorkflowID,
			RunID:       row.RunID,
			EventID:     nextID,
			Type:        EventTimerCanceled,
			Timestamp:   now,
			Data:        data,
		})
		mutable.AppendEventRef(nextID, EventTimerCanceled)
		nextID++
		historyLen++
		historyBytes += int64(len(data))
		if err := txn.Timers.DeleteTimerByScheduledKind(ctx, Key{
			NamespaceID: row.NamespaceID,
			WorkflowID:  row.WorkflowID,
			RunID:       row.RunID,
		}, timer.ScheduledEventID, TimerUser); err != nil {
			return nil, 0, 0, 0, fmt.Errorf("apply rollover: %w", err)
		}
		delete(mutable.Timers, timerID)
	}
	// Open children close per their stored policies (§92(9)).
	if err := s.ApplyParentClose(ctx, txn, row, mutable); err != nil {
		return nil, 0, 0, 0, err
	}
	// Rollover strands no update waiter (§7.6): pending
	// updates resolve not-found; the successor starts clean.
	for _, pending := range mutable.PendingUpdates {
		s.WakeUpdate(pending.UpdateID, &UpdateOutcome{
			Stage:        UpdateStageRejected,
			RejectReason: fmt.Sprintf("execution: %s", ErrUpdateNotFound),
		})
	}
	mutable.PendingUpdates = nil
	// Successor run ID minted at the edge of this transaction
	// (section 18.6: UUIDv7 minted in-process, carried on the
	// row — server transactions mint at initiation points).
	newRunID := uuid.NewV7()
	workflowType := attrs.WorkflowType
	if workflowType == "" {
		workflowType = row.WorkflowType
	}
	taskQueue := attrs.TaskQueue
	if taskQueue == "" {
		taskQueue = row.TaskQueue
	}
	annotations := maps.Clone(mutable.Annotations)
	if annotations == nil {
		annotations = map[string]string{}
	}
	maps.Copy(annotations, attrs.Annotations)
	indexed := mutable.IndexedAttributes
	if indexed == nil {
		indexed = map[string]any{}
	}
	for key, value := range attrs.IndexedAttributes {
		indexed[key] = value
	}
	// ExecutionRolledOver closes the old run (Appendix C).
	rolledData, err := json.Marshal(struct {
		Header                 map[string]string `json:"header,omitempty"`
		Annotations            map[string]string `json:"annotations"`
		IndexedAttributes      map[string]any    `json:"indexed_attributes"`
		RetryPolicy            *RetryPolicyState `json:"retry_policy"`
		NewRunID               string            `json:"new_run_id"`
		WorkflowType           string            `json:"workflow_type"`
		TaskQueue              string            `json:"task_queue"`
		Initiator              string            `json:"initiator"`
		Input                  jsontext.Value    `json:"input"`
		Failure                jsontext.Value    `json:"failure"`
		LastCompletionResult   jsontext.Value    `json:"last_completion_result"`
		BackoffStartIntervalNs int64             `json:"backoff_start_interval_ns"`
	}{
		NewRunID:               newRunID.String(),
		WorkflowType:           workflowType,
		TaskQueue:              taskQueue,
		Input:                  attrs.Input,
		BackoffStartIntervalNs: attrs.BackoffStartIntervalNs,
		Initiator:              attrs.Initiator,
		Failure:                attrs.Failure,
		LastCompletionResult:   attrs.LastCompletionResult,
		Header:                 attrs.Headers,
		Annotations:            annotations,
		IndexedAttributes:      indexed,
		RetryPolicy:            attrs.RetryPolicy,
	}, json.Deterministic(true))
	if err != nil {
		return nil, 0, 0, 0, fmt.Errorf("execution: rolled over data: %w", err)
	}
	batch = append(batch, Event{
		NamespaceID: row.NamespaceID,
		WorkflowID:  row.WorkflowID,
		RunID:       row.RunID,
		EventID:     nextID,
		Type:        EventExecutionRolledOver,
		Timestamp:   now,
		Data:        rolledData,
	})
	mutable.AppendEventRef(nextID, EventExecutionRolledOver)
	nextID++
	historyLen++
	historyBytes += int64(len(rolledData))
	// Insert the successor run (StartInTransaction insert set,
	// section 7.1) with rolled_from + first_run linkage and the
	// chain-head original run ID in Started attrs (§93(2)).
	if err := s.InsertRolloverSuccessor(ctx, txn, row, attrs, newRunID, workflowType, taskQueue, annotations, indexed, now); err != nil {
		return nil, 0, 0, 0, err
	}
	return batch, nextID, historyLen, historyBytes, nil //nolint:revive // named returns thread the completion batch (§18a.6)
}

// InsertRolloverSuccessor writes the successor execution row,
// seed history, workflow-task queue row, timeout timers and
// catalog row (§7.1 insert set) and repoints current. The
// backoff start interval delays the first task dispatch
// (§7.9 backoff_start_interval).
func (s *Service) InsertRolloverSuccessor(ctx context.Context, txn *Transaction, old *Execution, attrs *RolloverAttributes, newRunID uuid.UUID, workflowType, taskQueue string, annotations map[string]string, indexed map[string]any, now time.Time) error {
	execSeconds, runSeconds, taskSeconds := attrs.TimeoutSeconds()
	annotationsJSON, err := json.Marshal(annotations, json.Deterministic(true))
	if err != nil {
		return fmt.Errorf("execution: rollover annotations: %w", err)
	}
	indexedJSON, err := json.Marshal(indexed, json.Deterministic(true))
	if err != nil {
		return fmt.Errorf("execution: rollover indexed attributes: %w", err)
	}
	var retryPolicyJSON []byte
	if attrs.RetryPolicy != nil {
		retryPolicyJSON, err = json.Marshal(attrs.RetryPolicy, json.Deterministic(true))
		if err != nil {
			return fmt.Errorf("execution: rollover retry policy: %w", err)
		}
	}
	// Original run ID (§93(2)): chain head names itself on the
	// first run; successors copy the predecessor's value. The
	// predecessor's value rides its ExecutionStarted attrs —
	// read from the old row's first_run_id when the old run is
	// the chain head, else the old run's own first_run_id IS
	// the chain head identity carried forward.
	originalRunID := old.FirstRunID.String()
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
		LastCompletionResult   jsontext.Value    `json:"last_completion_result,omitempty"`
	}{
		WorkflowType:           workflowType,
		TaskQueue:              taskQueue,
		Input:                  attrs.Input,
		Headers:                attrs.Headers,
		Annotations:            annotations,
		IndexedAttributes:      indexed,
		Identity:               "",
		LastCompletionResult:   attrs.LastCompletionResult,
		ContinuedFromRunID:     old.RunID.String(),
		OriginalExecutionRunID: originalRunID,
		FirstRunID:             old.FirstRunID.String(),
	}, json.Deterministic(true))
	if err != nil {
		return fmt.Errorf("execution: rollover started data: %w", err)
	}
	seedMutable := MutableState{
		Input:       attrs.Input,
		Headers:     attrs.Headers,
		Annotations: maps.Clone(annotations),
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
	var execTimeoutPtr, runTimeoutPtr *int32
	if execSeconds > 0 {
		value, convErr := safecast.Convert[int32](execSeconds)
		if convErr != nil {
			return fmt.Errorf("execution: rollover execution timeout: %w", convErr)
		}
		execTimeoutPtr = &value
	}
	if runSeconds > 0 {
		value, convErr := safecast.Convert[int32](runSeconds)
		if convErr != nil {
			return fmt.Errorf("execution: rollover run timeout: %w", convErr)
		}
		runTimeoutPtr = &value
	}
	taskTimeoutValue, convErr := safecast.Convert[int32](taskSeconds)
	if convErr != nil {
		return fmt.Errorf("execution: rollover task timeout: %w", convErr)
	}
	// Chain expiration: inherit the predecessor's absolute
	// deadline when present; a rollover-named execution timeout
	// on a fresh chain stamps its own (below).
	expiration := old.ExecutionExpiration
	historyBytes := int64(len(startedData)) + int64(len("{}"))
	rolledFrom := old.RunID
	if err := txn.Rows.InsertExecution(ctx, &Execution{
		NamespaceID:         old.NamespaceID,
		WorkflowID:          old.WorkflowID,
		RunID:               newRunID,
		Kind:                KindWorkflow,
		WorkflowType:        workflowType,
		TaskQueue:           taskQueue,
		State:               StateRunning,
		Status:              StatusRunning,
		NextEventID:         NextEventID,
		DBVersion:           InitialDBVersion,
		ExecutionTimeoutS:   execTimeoutPtr,
		RunTimeoutS:         runTimeoutPtr,
		TaskTimeoutS:        taskTimeoutValue,
		Attempt:             1,
		FirstRunID:          old.FirstRunID,
		RolledFromRunID:     &rolledFrom,
		RetryPolicy:         retryPolicyJSON,
		Annotations:         annotationsJSON,
		IndexedAttributes:   indexedJSON,
		PriorityKey:         old.PriorityKey,
		MutableState:        mutableJSON,
		HistoryLength:       ScheduledHistoryLength,
		HistoryBytes:        historyBytes,
		StartTime:           now,
		ExecutionExpiration: expiration,
	}); err != nil {
		return fmt.Errorf("rollover successor insert: %w", err)
	}
	if err := txn.Current.UpsertCurrent(ctx, &Current{
		NamespaceID: old.NamespaceID,
		WorkflowID:  old.WorkflowID,
		RunID:       newRunID,
		State:       StateRunning,
		Status:      StatusRunning,
	}); err != nil {
		return fmt.Errorf("rollover successor current: %w", err)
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
		return fmt.Errorf("rollover successor history: %w", err)
	}
	visibleAt := now
	if attrs.BackoffStartIntervalNs > 0 {
		visibleAt = now.Add(time.Duration(attrs.BackoffStartIntervalNs))
	}
	if err := txn.WorkflowTasks.InsertQueueTask(ctx, &QueueTask{
		NamespaceID:      old.NamespaceID,
		Queue:            taskQueue,
		Kind:             KindWorkflow,
		WorkflowID:       old.WorkflowID,
		RunID:            newRunID,
		ScheduledEventID: ScheduledEventID,
		Attempt:          1,
		Priority:         MaxTaskPriority - old.PriorityKey,
		FairnessWeight:   1,
		VisibleAt:        visibleAt,
	}); err != nil {
		return fmt.Errorf("rollover successor queue: %w", err)
	}
	if err := txn.Observer.RecordQueueEvent(ctx, &QueueEvent{
		NamespaceID: old.NamespaceID,
		Queue:       taskQueue,
		Kind:        KindWorkflow,
		Event:       QueueEventAdd,
		At:          now,
	}); err != nil {
		return fmt.Errorf("rollover successor observer: %w", err)
	}
	if execSeconds > 0 {
		fireAt := now.Add(time.Duration(execSeconds) * time.Second)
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
			return fmt.Errorf("rollover successor timer: %w", err)
		}
	}
	if runSeconds > 0 {
		if err := txn.Timers.InsertTimer(ctx, &Timer{
			NamespaceID: old.NamespaceID,
			WorkflowID:  old.WorkflowID,
			RunID:       newRunID,
			Kind:        TimerRunTimeout,
			FireAt:      now.Add(time.Duration(runSeconds) * time.Second),
		}); err != nil {
			return fmt.Errorf("rollover successor timer: %w", err)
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
		WorkflowType:         workflowType,
		Status:               StatusRunning,
		TaskQueue:            taskQueue,
		StartTime:            now,
		Annotations:          annotationsJSON,
		IndexedAttributes:    indexedJSON,
		HistoryLength:        &historyLength,
		HistorySizeBytes:     &historySize,
		StateTransitionCount: &transitions,
	}); err != nil {
		return fmt.Errorf("rollover successor catalog: %w", err)
	}
	if err := txn.History.NotifyTasks(ctx, taskQueue); err != nil {
		return fmt.Errorf("execution: notify rollover successor tasks: %w", err)
	}
	return nil
}
