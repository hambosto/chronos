package execution

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/hambosto/chronos/internal/persistence"
)

// FailRequest carries one workflow-task failure (section 7.2.6).
type FailRequest struct {
	Token []byte
	Cause string
}

// TimeoutRequest carries one workflow-task timeout (section 7.2.6).
type TimeoutRequest struct {
	Token []byte
}

// WorkflowTaskState is the decoded in-flight task record in mutable
// state (claim writes it; complete/fail/timeout consume it).
type WorkflowTaskState struct {
	ScheduledEventID int64   `json:"scheduled_event_id"`
	StartedEventID   int64   `json:"started_event_id"`
	Attempt          int32   `json:"attempt"`
	DbVersion        int64   `json:"db_version"`
	TimeoutSeconds   float64 `json:"timeout_seconds"`
}

// FailWorkflowTask records WorkflowTaskFailed and reschedules
// immediately (section 7.2.6). On attempt > 1 a cause other than
// UnhandledCommand is dropped with ErrWorkflowTaskAttemptDropped
// and nothing is recorded; UnhandledCommand (signal-while-closing)
// always records and reschedules.
func (s *Service) FailWorkflowTask(ctx context.Context, in FailRequest) error {
	if ctx == nil {
		return persistence.ErrNilContext
	}
	decoded, err := DecodeWorkflowTaskToken(in.Token)
	if err != nil {
		return err
	}
	return s.persistence.Transact(ctx, func(ctx context.Context, tx Tx) error {
		row, err := tx.LockExecution(ctx, Key{
			NamespaceID: decoded.NamespaceID,
			WorkflowID:  decoded.WorkflowID,
			RunID:       decoded.RunID,
		})
		if err != nil {
			if errors.Is(err, persistence.ErrNoRows) {
				return ErrStaleToken
			}
			return fmt.Errorf("execution: lock execution: %w", err)
		}
		state, err := s.LockedWorkflowTask(row)
		if err != nil {
			return err
		}
		if state.ScheduledEventID != decoded.ScheduledEventID ||
			state.Attempt != decoded.Attempt || row.DbVersion != state.DbVersion {
			return ErrStaleToken
		}
		if state.Attempt > 1 && in.Cause != "UnhandledCommand" {
			return ErrWorkflowTaskAttemptDropped
		}
		return s.RescheduleWorkflowTask(ctx, tx, row, state, "WorkflowTaskFailed", in.Cause)
	})
}

// TimeoutWorkflowTask records WorkflowTaskTimedOut and reschedules
// immediately at the next attempt (section 7.2.6).
func (s *Service) TimeoutWorkflowTask(ctx context.Context, in TimeoutRequest) error {
	if ctx == nil {
		return persistence.ErrNilContext
	}
	decoded, err := DecodeWorkflowTaskToken(in.Token)
	if err != nil {
		return err
	}
	return s.persistence.Transact(ctx, func(ctx context.Context, tx Tx) error {
		row, err := tx.LockExecution(ctx, Key{
			NamespaceID: decoded.NamespaceID,
			WorkflowID:  decoded.WorkflowID,
			RunID:       decoded.RunID,
		})
		if err != nil {
			if errors.Is(err, persistence.ErrNoRows) {
				return ErrStaleToken
			}
			return fmt.Errorf("execution: lock execution: %w", err)
		}
		state, err := s.LockedWorkflowTask(row)
		if err != nil {
			return err
		}
		if state.ScheduledEventID != decoded.ScheduledEventID ||
			state.Attempt != decoded.Attempt || row.State != "running" {
			return ErrStaleToken
		}
		return s.RescheduleWorkflowTask(ctx, tx, row, state, "WorkflowTaskTimedOut", "")
	})
}

// LockedWorkflowTask decodes the in-flight record from a locked
// execution row's mutable state. Missing record is ErrStaleToken:
// no outstanding task means no token can be valid (I3/I6).
func (s *Service) LockedWorkflowTask(row Execution) (WorkflowTaskState, error) {
	var mutable map[string]any
	if err := json.Unmarshal(row.MutableState, &mutable); err != nil {
		return WorkflowTaskState{}, fmt.Errorf("execution: decode mutable state: %w", err)
	}
	raw, ok := mutable["workflow_task"]
	if !ok {
		return WorkflowTaskState{}, ErrStaleToken
	}
	data, err := json.Marshal(raw)
	if err != nil {
		return WorkflowTaskState{}, fmt.Errorf("execution: workflow task state: %w", err)
	}
	var state WorkflowTaskState
	if err := json.Unmarshal(data, &state); err != nil {
		return WorkflowTaskState{}, fmt.Errorf("execution: workflow task state: %w", err)
	}
	return state, nil
}

// RescheduleWorkflowTask appends the failure/timeout event (cause
// recorded when present), schedules the next task at attempt+1,
// clears the in-flight record, and notifies pollers — all inside
// the caller's transaction (section 7.2.6).
func (s *Service) RescheduleWorkflowTask(ctx context.Context, tx Tx, row Execution, state WorkflowTaskState, eventType, cause string) error {
	now := tx.Now()
	var mutable map[string]any
	if err := json.Unmarshal(row.MutableState, &mutable); err != nil {
		return fmt.Errorf("execution: decode mutable state: %w", err)
	}
	data := []byte(`{}`)
	if cause != "" {
		encodedData, err := json.Marshal(map[string]any{
			"scheduled_event_id": state.ScheduledEventID,
			"attempt":            state.Attempt,
			"cause":              cause,
		})
		if err != nil {
			return fmt.Errorf("execution: failure data: %w", err)
		}
		data = encodedData
	}
	failedID := row.NextEventID
	scheduledID := failedID + 1
	batch := []persistence.Event{
		{
			NamespaceID: row.NamespaceID, WorkflowID: row.WorkflowID, RunID: row.RunID,
			EventID: failedID, Type: eventType, Timestamp: now, Data: data,
		},
		{
			NamespaceID: row.NamespaceID, WorkflowID: row.WorkflowID, RunID: row.RunID,
			EventID: scheduledID, Type: "WorkflowTaskScheduled",
			Timestamp: now, Data: []byte(`{}`),
		},
	}
	if err := tx.AppendEvents(ctx, batch); err != nil {
		return err
	}
	if err := tx.InsertQueueTask(ctx, QueueTask{
		NamespaceID: row.NamespaceID, Queue: row.TaskQueue, Kind: "workflow",
		WorkflowID: row.WorkflowID, RunID: row.RunID,
		ScheduledEventID: scheduledID, Attempt: state.Attempt + 1,
		Priority: 3, FairnessWeight: 1, Vtime: 0, VisibleAt: now,
	}); err != nil {
		return err
	}
	if err := tx.RecordQueueEvent(ctx, QueueEvent{
		NamespaceID: row.NamespaceID, Queue: row.TaskQueue, Kind: "workflow",
		Event: "add", At: now,
	}); err != nil {
		return err
	}
	previousVersion := row.DbVersion
	row.DbVersion++
	row.NextEventID = scheduledID + 1
	row.HistoryLength += 2
	row.HistoryBytes += int64(len(data)) + 2
	delete(mutable, "workflow_task")
	folded, foldedOK := mutable["events"].([]any)
	if !foldedOK {
		folded = []any{}
	}
	mutable["events"] = append(folded,
		map[string]any{"id": failedID, "type": eventType},
		map[string]any{"id": scheduledID, "type": "WorkflowTaskScheduled"},
	)
	encoded, err := json.Marshal(mutable)
	if err != nil {
		return fmt.Errorf("execution: marshal mutable state: %w", err)
	}
	row.MutableState = encoded
	if err := tx.UpdateExecution(ctx, Write{
		Row: row, ExpectedDbVersion: previousVersion,
	}); err != nil {
		return err
	}
	catalog, err := tx.LockCatalog(ctx, CatalogKey{
		NamespaceID: row.NamespaceID, RunID: row.RunID,
	})
	if err != nil {
		return fmt.Errorf("execution: lock catalog: %w", err)
	}
	historyLen := row.HistoryLength
	historySize := row.HistoryBytes
	catalog.HistoryLength = &historyLen
	catalog.HistorySizeBytes = &historySize
	transitions := int64(1)
	if catalog.StateTransitionCount != nil {
		transitions = *catalog.StateTransitionCount + 1
	}
	catalog.StateTransitionCount = &transitions
	if err := tx.UpdateCatalog(ctx, catalog); err != nil {
		return err
	}
	return tx.NotifyTasks(ctx, row.TaskQueue)
}
