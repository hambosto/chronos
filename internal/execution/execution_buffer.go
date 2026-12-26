package execution

import (
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"uuid"

	"github.com/hambosto/chronos/internal/persistence"
)

// DeliverEvents lands delivered events in the caller's
// transaction (section 7.2.5): buffered behind an outstanding
// workflow task (flushed in arrival order on completion), or
// appended directly followed by a fresh workflow task with
// catalog sync and poller notify. Event IDs are stamped
// sequentially from row.NextEventID (callers pass type+data).
// The caller holds the execution lock and already folded
// effects into mutable state. Shared invariant for fire and
// terminal delivery (§18.2: two callers, one non-trivial
// invariant — the buffered/append split with db_version
// tracking).
func (s *Service) DeliverEvents(
	ctx context.Context,
	txn *Transaction,
	row *Execution,
	mutable *MutableState,
	events []Event,
) error {
	previousVersion := row.DBVersion
	row.DBVersion++
	if mutable.WorkflowTask != nil {
		for i := range events {
			mutable.BufferedEvents = append(mutable.BufferedEvents, BufferedEvent{
				Type: events[i].Type,
				Data: events[i].Data,
			})
		}
		mutable.WorkflowTask.DBVersion = row.DBVersion
		if err := s.PersistExecution(ctx, txn, row, mutable, previousVersion); err != nil {
			return err
		}
		return nil
	}
	now := txn.Clock.Now()
	for i := range events {
		events[i].EventID = row.NextEventID + int64(i)
	}
	if err := txn.History.AppendEvents(ctx, events); err != nil {
		return fmt.Errorf("execution: append delivered events: %w", err)
	}
	nextID := row.NextEventID
	for i := range events {
		mutable.AppendEventRef(events[i].EventID, events[i].Type)
		row.HistoryLength++
		row.HistoryBytes += int64(len(events[i].Data))
		nextID++
	}
	workflowScheduledID := nextID
	if err := txn.History.AppendEvents(ctx, []Event{{
		NamespaceID: row.NamespaceID,
		WorkflowID:  row.WorkflowID,
		RunID:       row.RunID,
		EventID:     workflowScheduledID,
		Type:        EventWorkflowTaskScheduled,
		Timestamp:   now,
		Data:        []byte("{}"),
	}}); err != nil {
		return fmt.Errorf("execution: append scheduled event: %w", err)
	}
	mutable.AppendEventRef(workflowScheduledID, EventWorkflowTaskScheduled)
	row.HistoryLength++
	row.HistoryBytes += EmptyEventBytes
	nextID++
	if err := txn.WorkflowTasks.InsertQueueTask(ctx, &QueueTask{
		NamespaceID:      row.NamespaceID,
		Queue:            row.TaskQueue,
		Kind:             KindWorkflow,
		WorkflowID:       row.WorkflowID,
		RunID:            row.RunID,
		ScheduledEventID: workflowScheduledID,
		Attempt:          1,
		Priority:         DefaultTaskPriority,
		FairnessWeight:   1,
		Vtime:            0,
		VisibleAt:        now,
	}); err != nil {
		return fmt.Errorf("execution: insert queue task: %w", err)
	}
	if err := txn.Observer.RecordQueueEvent(ctx, &QueueEvent{
		NamespaceID: row.NamespaceID,
		Queue:       row.TaskQueue,
		Kind:        KindWorkflow,
		Event:       QueueEventAdd,
		At:          now,
	}); err != nil {
		return fmt.Errorf("execution: record queue event: %w", err)
	}
	row.NextEventID = nextID
	if err := s.PersistExecution(ctx, txn, row, mutable, previousVersion); err != nil {
		return err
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

// PersistExecution encodes mutable state and CAS-writes the
// execution row (one spelling of the encode+update pair).
func (s *Service) PersistExecution(ctx context.Context, txn *Transaction, row *Execution, mutable *MutableState, previousVersion int64) error {
	encoded, err := mutable.Encode()
	if err != nil {
		return err
	}
	row.MutableState = encoded
	if err := txn.Rows.UpdateExecution(ctx, &Write{
		Row:               row,
		ExpectedDBVersion: previousVersion,
	}); err != nil {
		return fmt.Errorf("execution: update execution: %w", err)
	}
	return nil
}

// BufferRequest carries one event arriving during an outstanding
// workflow task (the M2.2 mechanism; signal producers land M5).
type BufferRequest struct {
	WorkflowID  string
	EventType   string
	Data        []byte
	NamespaceID uuid.UUID
	RunID       uuid.UUID
}

// BufferWorkflowTaskEvent holds one event arriving during an
// outstanding workflow task in mutable_state.buffered_events
// (section 7.2.5; DECISIONS section 65). Completion flushes the
// buffer in arrival order after WorkflowTaskCompleted. With no
// outstanding task there is nothing to buffer into.
func (s *Service) BufferWorkflowTaskEvent(ctx context.Context, req *BufferRequest) error {
	if ctx == nil {
		return persistence.ErrNilContext
	}
	if err := s.persistence.Transact(ctx, func(ctx context.Context, txn Transaction) error {
		row, err := txn.Rows.LockExecution(ctx, Key{
			NamespaceID: req.NamespaceID,
			WorkflowID:  req.WorkflowID,
			RunID:       req.RunID,
		})
		if err != nil {
			if errors.Is(err, persistence.ErrNoRows) {
				return ErrExecutionNotFound
			}
			return fmt.Errorf("execution: lock execution: %w", err)
		}
		if _, err := s.LockedWorkflowTask(&row); err != nil {
			return ErrNoWorkflowTask
		}
		mutable, err := DecodeMutableState(row.MutableState)
		if err != nil {
			return err
		}
		// Validate the payload is JSON (buffering must not store
		// corrupt data that completion would later flush).
		var compacted jsontext.Value
		if err := json.Unmarshal(req.Data, &compacted); err != nil {
			return fmt.Errorf("execution: buffer data: %w", err)
		}
		mutable.BufferedEvents = append(mutable.BufferedEvents, BufferedEvent{
			Type: req.EventType,
			Data: compacted,
		})
		// The in-flight record's db_version must track the CAS
		// version or the outstanding token goes stale on the
		// first buffered event (completion checks both).
		previousVersion := row.DBVersion
		row.DBVersion++
		if mutable.WorkflowTask != nil {
			mutable.WorkflowTask.DBVersion = row.DBVersion
		}
		encoded, err := mutable.Encode()
		if err != nil {
			return err
		}
		row.MutableState = encoded
		return txn.Rows.UpdateExecution(ctx, &Write{
			Row:               &row,
			ExpectedDBVersion: previousVersion,
		})
	}); err != nil {
		return fmt.Errorf("buffer workflow task event: %w", err)
	}
	return nil
}
