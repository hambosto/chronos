package execution

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"

	"github.com/hambosto/chronos/internal/persistence"
)

// FailRequest carries one workflow-task failure (section 7.2.6).
type FailRequest struct {
	Cause string
	Token []byte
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
	DBVersion        int64   `json:"db_version"`
	TimeoutSeconds   float64 `json:"timeout_seconds"`
}

// FailWorkflowTask records WorkflowTaskFailed and reschedules
// immediately (section 7.2.6). On attempt > 1 a cause other than
// UnhandledCommand is dropped with ErrWorkflowTaskAttemptDropped
// and nothing is recorded; UnhandledCommand (signal-while-closing)
// always records and reschedules.
func (s *Service) FailWorkflowTask(ctx context.Context, req FailRequest) error {
	if ctx == nil {
		return persistence.ErrNilContext
	}
	decoded, err := DecodeWorkflowTaskToken(req.Token)
	if err != nil {
		return err
	}
	if err := s.persistence.Transact(ctx, func(ctx context.Context, txn Transaction) error {
		row, err := txn.Rows.LockExecution(ctx, Key{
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
		state, err := s.LockedWorkflowTask(&row)
		if err != nil {
			return err
		}
		if state.ScheduledEventID != decoded.ScheduledEventID ||
			state.Attempt != decoded.Attempt || row.DBVersion != state.DBVersion {
			return ErrStaleToken
		}
		if state.Attempt > 1 && req.Cause != UnhandledCommandCause {
			return ErrWorkflowTaskAttemptDropped
		}
		return s.RescheduleWorkflowTask(ctx, &txn, &row, state, "WorkflowTaskFailed", req.Cause)
	}); err != nil {
		return fmt.Errorf("fail workflow task: %w", err)
	}
	return nil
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
	if err := s.persistence.Transact(ctx, func(ctx context.Context, txn Transaction) error {
		row, err := txn.Rows.LockExecution(ctx, Key{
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
		state, err := s.LockedWorkflowTask(&row)
		if err != nil {
			return err
		}
		if state.ScheduledEventID != decoded.ScheduledEventID ||
			state.Attempt != decoded.Attempt || row.State != StateRunning {
			return ErrStaleToken
		}
		return s.RescheduleWorkflowTask(ctx, &txn, &row, state, "WorkflowTaskTimedOut", "")
	}); err != nil {
		return fmt.Errorf("timeout workflow task: %w", err)
	}
	return nil
}

// LockedWorkflowTask decodes the in-flight record from a locked
// execution row's mutable state. Missing record is ErrStaleToken:
// no outstanding task means no token can be valid (I3/I6).
func (s *Service) LockedWorkflowTask(row *Execution) (WorkflowTaskState, error) {
	mutable, err := DecodeMutableState(row.MutableState)
	if err != nil {
		return WorkflowTaskState{}, err
	}
	if mutable.WorkflowTask == nil {
		return WorkflowTaskState{}, ErrStaleToken
	}
	return *mutable.WorkflowTask, nil
}

// RescheduleWorkflowTask appends the failure/timeout event (cause
// recorded when present), schedules the next task at attempt+1,
// clears the in-flight record, and notifies pollers — all inside
// the caller's transaction (section 7.2.6).
func (s *Service) RescheduleWorkflowTask(ctx context.Context, txn *Transaction, row *Execution, state WorkflowTaskState, eventType, cause string) error {
	now := txn.Clock.Now()
	mutable, err := DecodeMutableState(row.MutableState)
	if err != nil {
		return err
	}
	// Appendix C field shapes: both events carry scheduled
	// and started IDs; timed-out adds timeout_type (the
	// task's start-to-close bound), failed adds cause,
	// identity, and the reset-linkage fields (populated by
	// reset, M7 — null until then).
	attrs := map[string]any{
		ScheduledEventIDKey: state.ScheduledEventID,
		StartedEventIDKey:   state.StartedEventID,
	}
	if eventType == EventWorkflowTaskTimedOut {
		attrs["timeout_type"] = TimeoutKindStartToClose
		attrs[AttemptKey] = state.Attempt
	} else {
		attrs[AttemptKey] = state.Attempt
		attrs["cause"] = cause
		attrs["failure"] = nil
		attrs[IdentityKey] = mutable.Identity
		attrs["base_run_id"] = nil
		attrs["new_run_id"] = nil
		attrs["fork_event_version"] = nil
	}
	data, err := json.Marshal(attrs, json.Deterministic(true))
	if err != nil {
		return fmt.Errorf("execution: task outcome data: %w", err)
	}
	failedID := row.NextEventID
	scheduledID := failedID + 1
	batch := []Event{
		{
			NamespaceID: row.NamespaceID,
			WorkflowID:  row.WorkflowID,
			RunID:       row.RunID,
			EventID:     failedID,
			Type:        eventType,
			Timestamp:   now,
			Data:        data,
		},
		{
			NamespaceID: row.NamespaceID,
			WorkflowID:  row.WorkflowID,
			RunID:       row.RunID,
			EventID:     scheduledID,
			Type:        EventWorkflowTaskScheduled,
			Timestamp:   now,
			Data:        []byte(`{}`),
		},
	}
	if err := txn.Timers.DeleteTimerByScheduledKind(ctx, Key{
		NamespaceID: row.NamespaceID,
		WorkflowID:  row.WorkflowID,
		RunID:       row.RunID,
	}, state.ScheduledEventID, TimerWorkflowTaskTimeout); err != nil {
		return fmt.Errorf("reschedule workflow task: %w", err)
	}
	if err := txn.History.AppendEvents(ctx, batch); err != nil {
		return fmt.Errorf("reschedule workflow task: %w", err)
	}
	if err := txn.WorkflowTasks.InsertQueueTask(ctx, &QueueTask{
		NamespaceID:      row.NamespaceID,
		Queue:            row.TaskQueue,
		Kind:             KindWorkflow,
		WorkflowID:       row.WorkflowID,
		RunID:            row.RunID,
		ScheduledEventID: scheduledID,
		Attempt:          state.Attempt + 1,
		Priority:         DefaultTaskPriority,
		FairnessWeight:   1,
		Vtime:            0,
		VisibleAt:        now,
	}); err != nil {
		return fmt.Errorf("reschedule workflow task: %w", err)
	}
	if err := txn.Observer.RecordQueueEvent(ctx, &QueueEvent{
		NamespaceID: row.NamespaceID,
		Queue:       row.TaskQueue,
		Kind:        KindWorkflow,
		Event:       QueueEventAdd,
		At:          now,
	}); err != nil {
		return fmt.Errorf("reschedule workflow task: %w", err)
	}
	previousVersion := row.DBVersion
	row.DBVersion++
	row.NextEventID = scheduledID + 1
	row.HistoryLength += 2
	row.HistoryBytes += int64(len(data)) + EmptyEventBytes
	mutable.WorkflowTask = nil
	if eventType == EventWorkflowTaskFailed && cause == "UnhandledCommand" {
		mutable.ClosingRetry = true
	}
	mutable.CompletedCleanly = false
	mutable.FailedAttempt = state.Attempt
	mutable.AppendEventRef(failedID, eventType)
	mutable.AppendEventRef(scheduledID, EventWorkflowTaskScheduled)
	encoded, err := mutable.Encode()
	if err != nil {
		return err
	}
	row.MutableState = encoded
	if err := txn.Rows.UpdateExecution(ctx, &Write{
		Row:               row,
		ExpectedDBVersion: previousVersion,
	}); err != nil {
		return fmt.Errorf("reschedule workflow task: %w", err)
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
