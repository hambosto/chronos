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
	Status string
	//exhaustruct:optional
	Reason string
	//exhaustruct:optional
	EventType string
	//exhaustruct:optional
	EventData []byte
	Execution Execution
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
// all txn). Callers: StartWorkflow (policy replacement) and
// CloseExecution.
func (s *Service) Terminate(ctx context.Context, txn *Transaction, req *TerminateRequest) error {
	if req.Execution.State == StateClosed {
		return ErrExecutionClosed
	}
	now := txn.Clock.Now()
	eventType := req.EventType
	eventType = cmp.Or(eventType, EventExecutionTerminated)
	eventData := req.EventData
	if len(eventData) == 0 {
		var err error
		eventData, err = json.Marshal(map[string]any{
			ReasonKey: req.Reason,
			"status":  req.Status,
		}, json.Deterministic(true))
		if err != nil {
			return fmt.Errorf("execution: terminated data: %w", err)
		}
	}
	row := req.Execution
	row.State = StateClosed
	row.Status = req.Status
	row.CloseTime = &now
	row.NextEventID++
	row.HistoryLength++
	row.HistoryBytes += int64(len(eventData))
	row.DBVersion++
	if err := txn.History.AppendEvents(ctx, []Event{{
		NamespaceID: row.NamespaceID,
		WorkflowID:  row.WorkflowID,
		RunID:       row.RunID,
		EventID:     req.Execution.NextEventID,
		Type:        eventType,
		Timestamp:   now,
		Data:        eventData,
	}}); err != nil {
		return fmt.Errorf("terminate: %w", err)
	}
	// Parent close policy + notification (section 7.7): a
	// forceful close (terminate/policy replacement/timeout)
	// applies this run's stored child policies synchronously
	// and notifies its parent through the outbox.
	if mutable, decodeErr := DecodeMutableState(row.MutableState); decodeErr == nil {
		if err := s.ApplyParentClose(ctx, txn, &row, &mutable); err != nil {
			return err
		}
		if parent := ParseParentRef(row.Parent); parent != nil {
			childEvent := ChildTerminalEvent(req.Status)
			if childEvent != "" {
				if err := s.QueueParentNotification(ctx, txn, &row, parent, childEvent, eventData, nil); err != nil {
					return err
				}
			}
		}
	}
	if err := txn.Rows.UpdateExecution(ctx, &Write{
		Row:               &row,
		ExpectedDBVersion: req.Execution.DBVersion,
	}); err != nil {
		return fmt.Errorf("terminate: %w", err)
	}
	key := Key{
		NamespaceID: row.NamespaceID,
		WorkflowID:  row.WorkflowID,
		RunID:       row.RunID,
	}
	if err := txn.WorkflowTasks.DeleteQueueTasksForRun(ctx, key); err != nil {
		return fmt.Errorf("terminate: %w", err)
	}
	if err := txn.Timers.DeleteTimersForRun(ctx, key); err != nil {
		return fmt.Errorf("terminate: %w", err)
	}
	// Fold the terminal event into persisted mutable state.
	if mutable, decodeErr := DecodeMutableState(row.MutableState); decodeErr == nil {
		mutable.CompletedCleanly = false
		mutable.AppendEventRef(req.Execution.NextEventID, eventType)
		encoded, merr := mutable.Encode()
		if merr != nil {
			return fmt.Errorf("execution: marshal mutable state: %w", merr)
		}
		row.MutableState = encoded
		if err := txn.Rows.UpdateExecution(ctx, &Write{
			Row:               &row,
			ExpectedDBVersion: req.Execution.DBVersion + 1,
		}); err != nil {
			return fmt.Errorf("terminate: %w", err)
		}
	}
	catalog, err := txn.Catalog.LockCatalog(ctx, CatalogKey{
		NamespaceID: row.NamespaceID,
		RunID:       row.RunID,
	})
	if err != nil {
		return fmt.Errorf("execution: lock catalog: %w", err)
	}
	catalog.Status = req.Status
	catalog.CloseTime = &now
	historyLen := row.HistoryLength
	historySize := row.HistoryBytes
	catalog.HistoryLength = &historyLen
	catalog.HistorySizeBytes = &historySize
	if err := txn.Catalog.UpdateCatalog(ctx, &catalog); err != nil {
		return fmt.Errorf("terminate: %w", err)
	}
	current, err := txn.Current.LockCurrent(ctx, CurrentKey{
		NamespaceID: row.NamespaceID,
		WorkflowID:  row.WorkflowID,
	})
	if err != nil {
		if errors.Is(err, persistence.ErrNoRows) {
			return nil
		}
		return fmt.Errorf("execution: lock current: %w", err)
	}
	if current.RunID == row.RunID {
		if err := txn.Current.UpsertCurrent(ctx, &Current{
			NamespaceID: row.NamespaceID,
			WorkflowID:  row.WorkflowID,
			RunID:       row.RunID,
			State:       StateClosed,
			Status:      req.Status,
		}); err != nil {
			return fmt.Errorf("terminate: %w", err)
		}
		return nil
	}
	return nil
}

// CloseExecution closes a run req one transaction (I7 immutability):
// terminal event, execution/current/catalog closed together, pending
// tasks and timers deleted.
func (s *Service) CloseExecution(ctx context.Context, req CloseRequest) error {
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
		return s.Terminate(ctx, &txn, &TerminateRequest{
			Execution: row,
			Status:    req.Status,
			Reason:    "closed",
		})
	}); err != nil {
		return fmt.Errorf("close execution: %w", err)
	}
	return nil
}
