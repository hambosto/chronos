package execution

import (
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"time"
	"uuid"
)

// ChildStartPayload is the outbox_tasks payload for one child
// start (section 7.7): every initiation fact the child-start
// transaction needs, copied verbatim (control is opaque bytes,
// never interpreted by the server; DECISIONS §92(6)).
type ChildStartPayload struct {
	Headers             map[string]string `json:"header,omitempty"`
	RetryPolicy         *RetryPolicyState `json:"retry_policy"`
	Annotations         map[string]string `json:"annotations,omitempty"`
	IndexedAttributes   map[string]string `json:"indexed_attributes,omitempty"`
	IDReusePolicy       string            `json:"id_reuse_policy"`
	ParentWorkflowID    string            `json:"parent_workflow_id"`
	TaskQueue           string            `json:"task_queue"`
	ParentClosePolicy   string            `json:"parent_close_policy"`
	WorkflowID          string            `json:"workflow_id"`
	CronSchedule        string            `json:"cron_schedule"`
	ChildRunID          string            `json:"child_run_id"`
	WorkflowType        string            `json:"workflow_type"`
	ParentRunID         string            `json:"parent_run_id"`
	Control             jsontext.Value    `json:"control"`
	Input               jsontext.Value    `json:"input"`
	RunTimeoutNs        int64             `json:"run_timeout_ns"`
	TaskTimeoutNs       int64             `json:"task_timeout_ns"`
	InitiatedEventID    int64             `json:"initiated_event_id"`
	ExecutionTimeoutNs  int64             `json:"execution_timeout_ns"`
	Priority            int16             `json:"priority"`
	NamespaceID         uuid.UUID         `json:"namespace_id"`
	WaitForCancellation bool              `json:"wait_for_cancellation"`
	InheritBuild        bool              `json:"inherit_build"`
}

// ParentNotifyPayload is the outbox_tasks payload for one
// parent notification (section 7.7): the closing child's
// terminal outcome for the parent's history, with the parent
// linkage so delivery needs no child-row re-read.
type ParentNotifyPayload struct {
	ParentWorkflowID  string         `json:"parent_workflow_id"`
	ParentRunID       string         `json:"parent_run_id"`
	ChildWorkflowID   string         `json:"child_workflow_id"`
	ChildRunID        string         `json:"child_run_id"`
	ChildWorkflowType string         `json:"child_workflow_type"`
	EventType         string         `json:"event_type"`
	Result            jsontext.Value `json:"result"`
	Failure           jsontext.Value `json:"failure"`
	InitiatedEventID  int64          `json:"initiated_event_id"`
	StartedEventID    int64          `json:"started_event_id"`
}

// ApplyStartChild appends the ChildWorkflowStartInitiated
// event data and the child-start outbox row in sequence
// (section 7.7): the event is returned for the batch; the
// outbox row inserts in this transaction. The caller holds
// the execution lock and validated the command.
func (s *Service) ApplyStartChild(ctx context.Context, txn *Transaction, row *Execution, mutable *MutableState, attrs *ChildAttributes, completedEventID, initiatedID int64, now time.Time) (data []byte, initiated int64, err error) {
	taskQueue := attrs.TaskQueue
	if taskQueue == "" {
		taskQueue = row.TaskQueue
	}
	_, _, taskSeconds := attrs.TimeoutSeconds()
	control := attrs.Control
	if len(control) == 0 {
		control = []byte("null")
	}
	initiated = initiatedID
	data, err = json.Marshal(struct {
		RetryPolicy                  *RetryPolicyState `json:"retry_policy"`
		Annotations                  map[string]string `json:"annotations,omitempty"`
		IndexedAttributes            map[string]string `json:"indexed_attributes,omitempty"`
		Headers                      map[string]string `json:"header,omitempty"`
		IDReusePolicy                string            `json:"id_reuse_policy"`
		Namespace                    string            `json:"namespace"`
		WorkflowID                   string            `json:"workflow_id"`
		WorkflowType                 string            `json:"workflow_type"`
		TaskQueue                    string            `json:"task_queue"`
		ParentClosePolicy            string            `json:"parent_close_policy"`
		CronSchedule                 string            `json:"cron_schedule"`
		Input                        jsontext.Value    `json:"input"`
		Control                      jsontext.Value    `json:"control"`
		ExecutionTimeoutNs           int64             `json:"execution_timeout_ns"`
		RunTimeoutNs                 int64             `json:"run_timeout_ns"`
		TaskTimeoutNs                int64             `json:"task_timeout_ns"`
		WorkflowTaskCompletedEventID int64             `json:"workflow_task_completed_event_id"`
		Priority                     int16             `json:"priority"`
		InheritBuild                 bool              `json:"inherit_build"`
		WaitForCancellation          bool              `json:"wait_for_cancellation"`
	}{
		WorkflowID:                   attrs.WorkflowID,
		WorkflowType:                 attrs.WorkflowType,
		TaskQueue:                    taskQueue,
		Namespace:                    attrs.Namespace,
		ParentClosePolicy:            attrs.ParentClosePolicy,
		Control:                      control,
		Input:                        attrs.Input,
		IDReusePolicy:                attrs.IDReusePolicy,
		CronSchedule:                 attrs.CronSchedule,
		ExecutionTimeoutNs:           attrs.ExecutionTimeoutNs,
		RunTimeoutNs:                 attrs.RunTimeoutNs,
		TaskTimeoutNs:                taskSeconds * NanosecondsPerSecond,
		Priority:                     attrs.Priority,
		Headers:                      attrs.Headers,
		RetryPolicy:                  attrs.RetryPolicy,
		Annotations:                  attrs.Annotations,
		IndexedAttributes:            attrs.IndexedAttributes,
		WorkflowTaskCompletedEventID: completedEventID,
		InheritBuild:                 attrs.InheritBuild,
		WaitForCancellation:          attrs.WaitForCancellation,
	}, json.Deterministic(true))
	if err != nil {
		return nil, 0, fmt.Errorf("execution: child initiated data: %w", err)
	}
	childRunID := uuid.NewV7()
	payload, err := json.Marshal(ChildStartPayload{
		WorkflowID:          attrs.WorkflowID,
		WorkflowType:        attrs.WorkflowType,
		TaskQueue:           taskQueue,
		ParentClosePolicy:   attrs.ParentClosePolicy,
		Control:             control,
		Input:               attrs.Input,
		IDReusePolicy:       attrs.IDReusePolicy,
		CronSchedule:        attrs.CronSchedule,
		ExecutionTimeoutNs:  attrs.ExecutionTimeoutNs,
		RunTimeoutNs:        attrs.RunTimeoutNs,
		TaskTimeoutNs:       attrs.TaskTimeoutNs,
		Priority:            attrs.Priority,
		WaitForCancellation: attrs.WaitForCancellation,
		InheritBuild:        attrs.InheritBuild,
		Headers:             attrs.Headers,
		RetryPolicy:         attrs.RetryPolicy,
		Annotations:         attrs.Annotations,
		IndexedAttributes:   attrs.IndexedAttributes,
		ParentWorkflowID:    row.WorkflowID,
		ParentRunID:         row.RunID.String(),
		InitiatedEventID:    initiatedID,
		ChildRunID:          childRunID.String(),
		NamespaceID:         row.NamespaceID,
	}, json.Deterministic(true))
	if err != nil {
		return nil, 0, fmt.Errorf("execution: child start payload: %w", err)
	}
	if err := txn.Outbox.InsertOutboxTask(ctx, &OutboxTask{
		NamespaceID:      row.NamespaceID,
		Kind:             OutboxKindChildStart,
		SourceWorkflowID: &row.WorkflowID,
		SourceRunID:      &row.RunID,
		Payload:          payload,
		VisibleAt:        now,
	}); err != nil {
		return nil, 0, fmt.Errorf("apply child start: %w", err)
	}
	if mutable.Children == nil {
		mutable.Children = map[string]*ChildState{}
	}
	mutable.Children[attrs.WorkflowID] = &ChildState{
		WorkflowID:        attrs.WorkflowID,
		WorkflowType:      attrs.WorkflowType,
		TaskQueue:         taskQueue,
		Status:            ChildStatusInitiated,
		ParentClosePolicy: attrs.ParentClosePolicy,
		InitiatedEventID:  initiatedID,
	}
	return data, initiated, nil
}

// ApplyChildCancel appends ExecutionCancelRequested to the
// child (section 7.7/7.8 request_cancel path): at most once
// per child (repeat cancel is a no-op success, DECISIONS
// §92(12)). The caller holds the parent lock; the child row
// is locked inside. Returns the child event appended so the
// caller can fold history counters.
func (s *Service) ApplyChildCancel(ctx context.Context, txn *Transaction, parent *Execution, mutable *MutableState, childID, reason string) error {
	child, open := mutable.Children[childID]
	if !open || child.Status == ChildStatusCancelRequested || child.CancelRequested {
		return nil
	}
	childRunID, err := uuid.Parse(child.RunID)
	if err != nil || child.RunID == "" {
		// Initiated but not yet started: the outbox start will
		// create it; cancellation rides the start-cooperative
		// path of the child workflow itself. No event yet.
		child.CancelRequested = true
		child.Status = ChildStatusCancelRequested
		return nil
	}
	key := Key{NamespaceID: parent.NamespaceID, WorkflowID: child.WorkflowID, RunID: childRunID}
	row, err := txn.Rows.LockExecution(ctx, key)
	if err != nil {
		return fmt.Errorf("execution: lock child: %w", err)
	}
	if row.State != StateRunning {
		return nil
	}
	childMutable, err := DecodeMutableState(row.MutableState)
	if err != nil {
		return err
	}
	now := txn.Clock.Now()
	data, err := json.Marshal(map[string]any{CauseKey: reason, ReasonKey: reason}, json.Deterministic(true))
	if err != nil {
		return fmt.Errorf("execution: child cancel data: %w", err)
	}
	firedID := row.NextEventID
	if err := txn.History.AppendEvents(ctx, []Event{{
		NamespaceID: row.NamespaceID,
		WorkflowID:  row.WorkflowID,
		RunID:       row.RunID,
		EventID:     firedID,
		Type:        EventExecutionCancelRequested,
		Timestamp:   now,
		Data:        data,
	}}); err != nil {
		return fmt.Errorf("apply child cancel: %w", err)
	}
	childMutable.AppendEventRef(firedID, EventExecutionCancelRequested)
	previousVersion := row.DBVersion
	row.DBVersion++
	row.NextEventID++
	row.HistoryLength++
	row.HistoryBytes += int64(len(data))
	encoded, err := childMutable.Encode()
	if err != nil {
		return err
	}
	row.MutableState = encoded
	if err := txn.Rows.UpdateExecution(ctx, &Write{Row: &row, ExpectedDBVersion: previousVersion}); err != nil {
		return fmt.Errorf("apply child cancel: %w", err)
	}
	if err := s.SyncCatalog(ctx, txn.Catalog, CatalogKey{NamespaceID: row.NamespaceID, RunID: row.RunID}, row.HistoryLength, row.HistoryBytes, "", nil); err != nil {
		return err
	}
	child.CancelRequested = true
	child.Status = ChildStatusCancelRequested
	return nil
}
