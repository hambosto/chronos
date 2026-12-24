package execution

import (
	"context"
	"encoding/json/v2"
	"fmt"

	"github.com/hambosto/chronos/internal/persistence"
)

// ApplyTimerFired applies one claimed user-timer row's effect
// (section 7.5) inside the caller's transaction: it records
// TimerFired, removes the open timer, and delivers the event —
// buffered behind an outstanding workflow task (section
// 7.2.5) or appended directly followed by a fresh workflow
// task. The caller holds the execution lock, validated the
// timer is open, and already consumed the timer row.
func (s *Service) ApplyTimerFired(
	ctx context.Context,
	tx Tx,
	row Execution,
	mutable MutableState,
	timer *TimerState,
	key string,
) error {
	now := tx.Now()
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
			Type: EventTimerFired, Data: data,
		})
		mutable.WorkflowTask.DBVersion = row.DBVersion
		encoded, encodeErr := mutable.Encode()
		if encodeErr != nil {
			return encodeErr
		}
		row.MutableState = encoded
		return tx.UpdateExecution(ctx, Write{Row: row, ExpectedDBVersion: previousVersion})
	}
	firedID := row.NextEventID
	workflowScheduledID := firedID + 1
	if appendErr := tx.AppendEvents(ctx, []persistence.Event{
		{
			NamespaceID: row.NamespaceID, WorkflowID: row.WorkflowID, RunID: row.RunID,
			EventID: firedID, Type: EventTimerFired, Timestamp: now, Data: data,
		},
		{
			NamespaceID: row.NamespaceID, WorkflowID: row.WorkflowID, RunID: row.RunID,
			EventID: workflowScheduledID, Type: EventWorkflowTaskScheduled,
			Timestamp: now, Data: []byte("{}"),
		},
	}); appendErr != nil {
		return appendErr
	}
	mutable.AppendEventRef(firedID, EventTimerFired)
	mutable.AppendEventRef(workflowScheduledID, EventWorkflowTaskScheduled)
	row.HistoryLength += 2
	row.HistoryBytes += int64(len(data)) + 2
	nextID := workflowScheduledID + 1
	if insertErr := tx.InsertQueueTask(ctx, QueueTask{
		NamespaceID: row.NamespaceID, Queue: row.TaskQueue, Kind: KindWorkflow,
		WorkflowID: row.WorkflowID, RunID: row.RunID,
		ScheduledEventID: workflowScheduledID, Attempt: 1,
		Priority: 3, FairnessWeight: 1, Vtime: 0, VisibleAt: now,
	}); insertErr != nil {
		return insertErr
	}
	if recordErr := tx.RecordQueueEvent(ctx, QueueEvent{
		NamespaceID: row.NamespaceID, Queue: row.TaskQueue, Kind: KindWorkflow,
		Event: "add", At: now,
	}); recordErr != nil {
		return recordErr
	}
	encoded, err := mutable.Encode()
	if err != nil {
		return err
	}
	row.NextEventID = nextID
	row.MutableState = encoded
	if err := tx.UpdateExecution(ctx, Write{Row: row, ExpectedDBVersion: previousVersion}); err != nil {
		return err
	}
	if err := s.SyncCatalog(ctx, tx, CatalogKey{
		NamespaceID: row.NamespaceID, RunID: row.RunID,
	}, row.HistoryLength, row.HistoryBytes, "", nil); err != nil {
		return err
	}
	return tx.NotifyTasks(ctx, row.TaskQueue)
}
