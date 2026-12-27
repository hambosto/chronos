package execution

import (
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"time"
	"uuid"

	"github.com/ccoveille/go-safecast/v2"
)

// InsertChildExecution writes the child execution row, current
// pointer, seed history, workflow-task queue row, timeout
// timers and catalog row (the StartInTransaction insert set,
// section 7.1) with the parent linkage (section 6), then folds
// ChildWorkflowStarted into the parent.
func (s *Service) InsertChildExecution(ctx context.Context, txn *Transaction, parentRow *Execution, parentMutable *MutableState, payload *ChildStartPayload, child *ChildState, childRunID uuid.UUID, now time.Time) error {
	execSeconds := payload.ExecutionTimeoutNs / NanosecondsPerSecond
	runSeconds := payload.RunTimeoutNs / NanosecondsPerSecond
	if runSeconds == 0 && execSeconds > 0 {
		runSeconds = execSeconds
	}
	taskSeconds := payload.TaskTimeoutNs / NanosecondsPerSecond
	if taskSeconds == 0 {
		taskSeconds = DefaultWorkflowTaskTimeoutS
	}
	var expiration *time.Time
	if execSeconds > 0 {
		deadline := now.Add(time.Duration(execSeconds) * time.Second)
		expiration = &deadline
	}
	parentBlob, err := json.Marshal(ParentRef{
		WorkflowID:       payload.ParentWorkflowID,
		RunID:            payload.ParentRunID,
		InitiatedEventID: payload.InitiatedEventID,
	}, json.Deterministic(true))
	if err != nil {
		return fmt.Errorf("execution: parent blob: %w", err)
	}
	annotationsJSON, err := json.Marshal(payload.Annotations, json.Deterministic(true))
	if err != nil {
		return fmt.Errorf("execution: child annotations: %w", err)
	}
	indexedJSON, err := json.Marshal(payload.IndexedAttributes, json.Deterministic(true))
	if err != nil {
		return fmt.Errorf("execution: child indexed attributes: %w", err)
	}
	var retryPolicyJSON []byte
	if payload.RetryPolicy != nil {
		retryPolicyJSON, err = json.Marshal(payload.RetryPolicy, json.Deterministic(true))
		if err != nil {
			return fmt.Errorf("execution: child retry policy: %w", err)
		}
	}
	startedData, err := json.Marshal(struct {
		Headers                map[string]string `json:"headers"`
		Annotations            map[string]string `json:"annotations"`
		IndexedAttributes      map[string]string `json:"indexed_attributes"`
		WorkflowType           string            `json:"workflow_type"`
		TaskQueue              string            `json:"task_queue"`
		ParentWorkflowID       string            `json:"parent_workflow_id"`
		ParentRunID            string            `json:"parent_run_id"`
		OriginalExecutionRunID string            `json:"original_execution_run_id"`
		Input                  jsontext.Value    `json:"input"`
	}{
		WorkflowType:           payload.WorkflowType,
		TaskQueue:              payload.TaskQueue,
		Input:                  payload.Input,
		Headers:                payload.Headers,
		Annotations:            payload.Annotations,
		IndexedAttributes:      payload.IndexedAttributes,
		ParentWorkflowID:       payload.ParentWorkflowID,
		ParentRunID:            payload.ParentRunID,
		OriginalExecutionRunID: childRunID.String(),
	}, json.Deterministic(true))
	if err != nil {
		return fmt.Errorf("execution: child started data: %w", err)
	}
	// A cancel requested between initiation and start lands
	// in the child's history immediately after its seed
	// events (section 7.7/7.8: the request is recorded once,
	// DECISIONS §92(12)); the child workflow observes it on
	// its first task. Folded into the seed before insert so
	// row, history and mutable state agree in one write.
	cancelRequested := child.CancelRequested
	seedMutable := MutableState{
		Input:       payload.Input,
		Headers:     payload.Headers,
		Annotations: payload.Annotations,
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
	var cancelData []byte
	if cancelRequested {
		var cerr error
		cancelData, cerr = json.Marshal(map[string]any{CauseKey: "parent requested"}, json.Deterministic(true))
		if cerr != nil {
			return fmt.Errorf("execution: child pre-start cancel data: %w", cerr)
		}
		seedMutable.AppendEventRef(NextEventID, EventExecutionCancelRequested)
	}
	mutableJSON, err := seedMutable.Encode()
	if err != nil {
		return err
	}
	var execTimeoutPtr, runTimeoutPtr *int32
	if execSeconds > 0 {
		value, convErr := safecast.Convert[int32](execSeconds)
		if convErr != nil {
			return fmt.Errorf("execution: child execution timeout: %w", convErr)
		}
		execTimeoutPtr = &value
	}
	if runSeconds > 0 {
		value, convErr := safecast.Convert[int32](runSeconds)
		if convErr != nil {
			return fmt.Errorf("execution: child run timeout: %w", convErr)
		}
		runTimeoutPtr = &value
	}
	taskTimeout, convErr := safecast.Convert[int32](taskSeconds)
	if convErr != nil {
		return fmt.Errorf("execution: child task timeout: %w", convErr)
	}
	historyBytes := int64(len(startedData)) + int64(len("{}"))
	seedLength := int64(ScheduledHistoryLength)
	nextEventID := int64(NextEventID)
	if cancelRequested {
		historyBytes += int64(len(cancelData))
		seedLength++
		nextEventID++
	}
	if err := txn.Rows.InsertExecution(ctx, &Execution{
		NamespaceID:         payload.NamespaceID,
		WorkflowID:          payload.WorkflowID,
		RunID:               childRunID,
		Kind:                KindWorkflow,
		WorkflowType:        payload.WorkflowType,
		TaskQueue:           payload.TaskQueue,
		State:               StateRunning,
		Status:              StatusRunning,
		NextEventID:         nextEventID,
		DBVersion:           InitialDBVersion,
		ExecutionTimeoutS:   execTimeoutPtr,
		RunTimeoutS:         runTimeoutPtr,
		TaskTimeoutS:        taskTimeout,
		Attempt:             1,
		FirstRunID:          childRunID,
		Parent:              parentBlob,
		RetryPolicy:         retryPolicyJSON,
		Annotations:         annotationsJSON,
		IndexedAttributes:   indexedJSON,
		PriorityKey:         payload.Priority,
		MutableState:        mutableJSON,
		HistoryLength:       seedLength,
		HistoryBytes:        historyBytes,
		StartTime:           now,
		ExecutionExpiration: expiration,
	}); err != nil {
		return fmt.Errorf("child start insert: %w", err)
	}
	if err := txn.Current.UpsertCurrent(ctx, &Current{
		NamespaceID: payload.NamespaceID,
		WorkflowID:  payload.WorkflowID,
		RunID:       childRunID,
		State:       StateRunning,
		Status:      StatusRunning,
	}); err != nil {
		return fmt.Errorf("child start current: %w", err)
	}
	seedEvents := []Event{
		{
			NamespaceID: payload.NamespaceID,
			WorkflowID:  payload.WorkflowID,
			RunID:       childRunID,
			EventID:     StartedEventID,
			Type:        EventExecutionStarted,
			Timestamp:   now,
			Data:        startedData,
		},
		{
			NamespaceID: payload.NamespaceID,
			WorkflowID:  payload.WorkflowID,
			RunID:       childRunID,
			EventID:     ScheduledEventID,
			Type:        EventWorkflowTaskScheduled,
			Timestamp:   now,
			Data:        []byte("{}"),
		},
	}
	if cancelRequested {
		seedEvents = append(seedEvents, Event{
			NamespaceID: payload.NamespaceID,
			WorkflowID:  payload.WorkflowID,
			RunID:       childRunID,
			EventID:     NextEventID,
			Type:        EventExecutionCancelRequested,
			Timestamp:   now,
			Data:        cancelData,
		})
	}
	if err := txn.History.AppendEvents(ctx, seedEvents); err != nil {
		return fmt.Errorf("child start history: %w", err)
	}
	if err := txn.WorkflowTasks.InsertQueueTask(ctx, &QueueTask{
		NamespaceID:      payload.NamespaceID,
		Queue:            payload.TaskQueue,
		Kind:             KindWorkflow,
		WorkflowID:       payload.WorkflowID,
		RunID:            childRunID,
		ScheduledEventID: ScheduledEventID,
		Attempt:          1,
		Priority:         MaxTaskPriority - payload.Priority,
		FairnessWeight:   1,
		VisibleAt:        now,
	}); err != nil {
		return fmt.Errorf("child start queue: %w", err)
	}
	if err := txn.Observer.RecordQueueEvent(ctx, &QueueEvent{
		NamespaceID: payload.NamespaceID,
		Queue:       payload.TaskQueue,
		Kind:        KindWorkflow,
		Event:       QueueEventAdd,
		At:          now,
	}); err != nil {
		return fmt.Errorf("child start observer: %w", err)
	}
	if execSeconds > 0 {
		if err := txn.Timers.InsertTimer(ctx, &Timer{
			NamespaceID: payload.NamespaceID,
			WorkflowID:  payload.WorkflowID,
			RunID:       childRunID,
			Kind:        TimerExecutionTimeout,
			FireAt:      *expiration,
		}); err != nil {
			return fmt.Errorf("child start timer: %w", err)
		}
	}
	if runSeconds > 0 {
		if err := txn.Timers.InsertTimer(ctx, &Timer{
			NamespaceID: payload.NamespaceID,
			WorkflowID:  payload.WorkflowID,
			RunID:       childRunID,
			Kind:        TimerRunTimeout,
			FireAt:      now.Add(time.Duration(runSeconds) * time.Second),
		}); err != nil {
			return fmt.Errorf("child start timer: %w", err)
		}
	}
	historyLength := seedLength
	historySize := historyBytes
	transitions := int64(1)
	parentWorkflow := payload.ParentWorkflowID
	parentRun := payload.ParentRunID
	if err := txn.Catalog.InsertCatalog(ctx, &Catalog{
		NamespaceID:          payload.NamespaceID,
		WorkflowID:           payload.WorkflowID,
		RunID:                childRunID,
		Kind:                 KindWorkflow,
		WorkflowType:         payload.WorkflowType,
		Status:               StatusRunning,
		TaskQueue:            payload.TaskQueue,
		StartTime:            now,
		Annotations:          annotationsJSON,
		IndexedAttributes:    indexedJSON,
		ParentWorkflowID:     &parentWorkflow,
		ParentRunID:          &parentRun,
		HistoryLength:        &historyLength,
		HistorySizeBytes:     &historySize,
		StateTransitionCount: &transitions,
	}); err != nil {
		return fmt.Errorf("child start catalog: %w", err)
	}
	if err := txn.History.NotifyTasks(ctx, payload.TaskQueue); err != nil {
		return fmt.Errorf("child start notify: %w", err)
	}
	return s.FoldChildStarted(ctx, txn, parentRow, parentMutable, payload, child, childRunID, now)
}
