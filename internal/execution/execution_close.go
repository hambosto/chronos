package execution

import (
	"cmp"
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"uuid"

	"github.com/hambosto/chronos/internal/persistence"
)

// TerminateRequest carries one in-transaction termination. Execution
// must already be locked by the caller in this transaction.
type TerminateRequest struct {
	Execution Execution
	Status    string
	Reason    string
	// EventType overrides the terminal event type (empty
	// keeps ExecutionTerminated); EventData overrides the
	// event data (empty keeps the reason/status shape).
	EventType string
	EventData []byte
}

// CloseRequest identifies one execution closed by CloseExecution.
type CloseRequest struct {
	WorkflowID  string
	Status      string
	NamespaceID uuid.UUID
	RunID       uuid.UUID
}

// Terminate closes one locked execution inside the caller's
// transaction: terminal ExecutionTerminated event, CAS state update,
// pending queue tasks and timers deleted, catalog row closed, and the
// current pointer closed when it still references this run (I7 across
// all stores). Callers: StartWorkflow (policy replacement) and
// CloseExecution.
func (s *Service) Terminate(ctx context.Context, tx Tx, in TerminateRequest) error {
	if in.Execution.State == "closed" {
		return ErrExecutionClosed
	}
	now := tx.Now()
	eventType := in.EventType
	eventType = cmp.Or(eventType, EventExecutionTerminated)
	eventData := in.EventData
	if len(eventData) == 0 {
		var err error
		eventData, err = json.Marshal(map[string]any{"reason": in.Reason, "status": in.Status}, json.Deterministic(true))
		if err != nil {
			return fmt.Errorf("execution: terminated data: %w", err)
		}
	}
	row := in.Execution
	row.State = StateClosed
	row.Status = in.Status
	row.CloseTime = &now
	row.NextEventID++
	row.HistoryLength++
	row.HistoryBytes += int64(len(eventData))
	row.DbVersion++
	if err := tx.AppendEvents(ctx, []persistence.Event{{
		NamespaceID: row.NamespaceID, WorkflowID: row.WorkflowID, RunID: row.RunID,
		EventID: in.Execution.NextEventID, Type: eventType,
		Timestamp: now, Data: eventData,
	}}); err != nil {
		return err
	}
	if err := tx.UpdateExecution(ctx, Write{Row: row, ExpectedDbVersion: in.Execution.DbVersion}); err != nil {
		return err
	}
	key := Key{NamespaceID: row.NamespaceID, WorkflowID: row.WorkflowID, RunID: row.RunID}
	if err := tx.DeleteQueueTasksForRun(ctx, key); err != nil {
		return err
	}
	if err := tx.DeleteTimersForRun(ctx, key); err != nil {
		return err
	}
	// Fold the terminal event into persisted mutable state.
	if mutable, decodeErr := DecodeMutableState(row.MutableState); decodeErr == nil {
		mutable.CompletedCleanly = false
		mutable.AppendEventRef(in.Execution.NextEventID, eventType)
		encoded, merr := mutable.Encode()
		if merr != nil {
			return fmt.Errorf("execution: marshal mutable state: %w", merr)
		}
		row.MutableState = encoded
		if err := tx.UpdateExecution(ctx, Write{Row: row, ExpectedDbVersion: in.Execution.DbVersion + 1}); err != nil {
			return err
		}
	}
	catalog, err := tx.LockCatalog(ctx, CatalogKey{NamespaceID: row.NamespaceID, RunID: row.RunID})
	if err != nil {
		return fmt.Errorf("execution: lock catalog: %w", err)
	}
	catalog.Status = in.Status
	catalog.CloseTime = &now
	historyLen := row.HistoryLength
	historySize := row.HistoryBytes
	catalog.HistoryLength = &historyLen
	catalog.HistorySizeBytes = &historySize
	if err := tx.UpdateCatalog(ctx, catalog); err != nil {
		return err
	}
	current, err := tx.LockCurrent(ctx, CurrentKey{
		NamespaceID: row.NamespaceID, WorkflowID: row.WorkflowID,
	})
	if err != nil {
		if errors.Is(err, persistence.ErrNoRows) {
			return nil
		}
		return fmt.Errorf("execution: lock current: %w", err)
	}
	if current.RunID == row.RunID {
		return tx.UpsertCurrent(ctx, Current{
			NamespaceID: row.NamespaceID, WorkflowID: row.WorkflowID, RunID: row.RunID,
			State: StateClosed, Status: in.Status,
		})
	}
	return nil
}

// CloseExecution closes a run in one transaction (I7 immutability):
// terminal event, execution/current/catalog closed together, pending
// tasks and timers deleted.
func (s *Service) CloseExecution(ctx context.Context, in CloseRequest) error {
	if ctx == nil {
		return persistence.ErrNilContext
	}
	return s.persistence.Transact(ctx, func(ctx context.Context, tx Tx) error {
		row, err := tx.LockExecution(ctx, Key{
			NamespaceID: in.NamespaceID, WorkflowID: in.WorkflowID, RunID: in.RunID,
		})
		if err != nil {
			if errors.Is(err, persistence.ErrNoRows) {
				return ErrExecutionNotFound
			}
			return fmt.Errorf("execution: lock execution: %w", err)
		}
		return s.Terminate(ctx, tx, TerminateRequest{Execution: row, Status: in.Status, Reason: "closed"})
	})
}
