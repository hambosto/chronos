package execution

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"uuid"

	"github.com/hambosto/chronos/internal/persistence"
	"github.com/hambosto/chronos/internal/settings"
)

// AppendEvent is one event to append (dense id assigned by caller).
type AppendEvent struct {
	EventID   int64
	Type      string
	Data      []byte
	Version   int64
	Principal []byte
}

// AppendRequest carries one dense history append (I1).
type AppendRequest struct {
	NamespaceID uuid.UUID
	WorkflowID  string
	RunID       uuid.UUID
	Events      []AppendEvent
}

// AppendEvents appends dense events under the execution lock: every
// event_id must equal the persisted next id in order (I1), closed
// executions reject appends (I7), and the persisted mutable state is
// folded in the same transaction with a db_version CAS (I2). History
// count/size and transaction-byte limits reject over-limit batches.
func (s *Service) AppendEvents(ctx context.Context, in AppendRequest) error {
	if ctx == nil {
		return persistence.ErrNilContext
	}
	limits := settings.Defaults()
	var batchBytes int64
	for _, event := range in.Events {
		batchBytes += int64(len(event.Data))
	}
	if verdict := limits.CheckTransaction(batchBytes); verdict.Level == settings.LevelError {
		return fmt.Errorf("execution: %s: %w", verdict.Cause, ErrLimitExceeded)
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
		if row.State == "closed" {
			return ErrExecutionClosed
		}
		nextID := row.NextEventID
		historyLen := row.HistoryLength
		historyBytes := row.HistoryBytes
		batch := make([]persistence.Event, 0, len(in.Events))
		for _, event := range in.Events {
			if event.EventID != nextID {
				return ErrHistoryGap
			}
			batch = append(batch, persistence.Event{
				NamespaceID: in.NamespaceID, WorkflowID: in.WorkflowID, RunID: in.RunID,
				EventID: event.EventID, Type: event.Type, Timestamp: tx.Now(),
				Version: event.Version, Data: event.Data, Principal: event.Principal,
			})
			nextID++
			historyLen++
			historyBytes += int64(len(event.Data))
		}
		if verdict := limits.CheckHistoryCount(historyLen); verdict.Level == settings.LevelError {
			return fmt.Errorf("execution: %s: %w", verdict.Cause, ErrLimitExceeded)
		}
		if verdict := limits.CheckHistorySize(historyBytes); verdict.Level == settings.LevelError {
			return fmt.Errorf("execution: %s: %w", verdict.Cause, ErrLimitExceeded)
		}
		if err := tx.AppendEvents(ctx, batch); err != nil {
			return err
		}
		// Fold the appended events into persisted mutable state in the
		// same transaction (never append events without state).
		var mutable map[string]any
		if err := json.Unmarshal(row.MutableState, &mutable); err != nil {
			return fmt.Errorf("execution: decode mutable state: %w", err)
		}
		folded, foldedOK := mutable["events"].([]any)
		if !foldedOK {
			folded = []any{}
		}
		for _, event := range in.Events {
			folded = append(folded, map[string]any{"id": event.EventID, "type": event.Type})
		}
		mutable["events"] = folded
		encoded, err := json.Marshal(mutable)
		if err != nil {
			return fmt.Errorf("execution: marshal mutable state: %w", err)
		}
		row.NextEventID = nextID
		row.DbVersion++
		row.MutableState = encoded
		row.HistoryLength = historyLen
		row.HistoryBytes = historyBytes
		if err := tx.UpdateExecution(ctx, Write{Row: row, ExpectedDbVersion: row.DbVersion - 1}); err != nil {
			return err
		}
		catalog, err := tx.LockCatalog(ctx, CatalogKey{NamespaceID: in.NamespaceID, RunID: in.RunID})
		if err != nil {
			return fmt.Errorf("execution: lock catalog: %w", err)
		}
		catalog.HistoryLength = &historyLen
		catalog.HistorySizeBytes = &historyBytes
		return tx.UpdateCatalog(ctx, catalog)
	})
}

// VerifyRequest identifies one execution for VerifyMutableState.
type VerifyRequest struct {
	NamespaceID uuid.UUID
	WorkflowID  string
	RunID       uuid.UUID
}

// VerifyMutableState rebuilds mutable state from history and compares
// it to the persisted column inside one transaction (I2): mismatch is
// ErrStateMismatch. The rebuild folds ExecutionStarted attributes
// (request_id, input, identity, headers) and every event id/type;
// full transition folding lands with the workflow-task engine (M2.2).
func (s *Service) VerifyMutableState(ctx context.Context, in VerifyRequest) error {
	if ctx == nil {
		return persistence.ErrNilContext
	}
	return s.persistence.Transact(ctx, func(ctx context.Context, tx Tx) error {
		row, err := tx.LockExecution(ctx, Key(in))
		if err != nil {
			if errors.Is(err, persistence.ErrNoRows) {
				return ErrExecutionNotFound
			}
			return fmt.Errorf("execution: lock execution: %w", err)
		}
		// Page through the full history (no fixed cap).
		events := []persistence.Event{}
		from := int64(1)
		for {
			page, err := tx.HistoryEvents(ctx, HistoryQuery{
				NamespaceID: in.NamespaceID, WorkflowID: in.WorkflowID, RunID: in.RunID,
				FromEventID: from, Limit: 1000,
			})
			if err != nil {
				return fmt.Errorf("execution: history: %w", err)
			}
			events = append(events, page...)
			if len(page) < 1000 {
				break
			}
			from = page[len(page)-1].EventID + 1
		}
		folded := make([]any, 0, len(events))
		state := map[string]any{
			"request_id": nil,
			"events":     folded,
		}
		for _, event := range events {
			var attrs map[string]any
			if err := json.Unmarshal(event.Data, &attrs); err != nil {
				return fmt.Errorf("execution: decode event %d: %w", event.EventID, err)
			}
			if event.Type == "ExecutionStarted" {
				if v, ok := attrs["identity"]; ok {
					state["identity"] = v
				}
				if v, ok := attrs["input"]; ok {
					state["input"] = v
				}
				if v, ok := attrs["request_id"]; ok {
					state["request_id"] = v
				}
				if v, ok := attrs["headers"]; ok {
					state["headers"] = v
				}
			}
			// Buffered signals fold into the signals list in
			// arrival order (section 7.2.5), matching the fold
			// completion persists; verify must reproduce it (I2).
			if event.Type == "Signaled" {
				if v, ok := attrs["name"]; ok {
					signals, signalsOK := state["signals"].([]any)
					if !signalsOK {
						signals = []any{}
					}
					state["signals"] = append(signals, v)
				}
			}
			folded = append(folded, map[string]any{"id": event.EventID, "type": event.Type})
		}
		state["events"] = folded
		rebuilt, err := json.Marshal(state)
		if err != nil {
			return fmt.Errorf("execution: marshal rebuilt: %w", err)
		}
		var persistedValue, rebuiltValue any
		if err := json.Unmarshal(row.MutableState, &persistedValue); err != nil {
			return fmt.Errorf("execution: persisted state: %w", err)
		}
		if err := json.Unmarshal(rebuilt, &rebuiltValue); err != nil {
			return fmt.Errorf("execution: rebuilt state: %w", err)
		}
		persistedJSON, err := json.Marshal(persistedValue)
		if err != nil {
			return fmt.Errorf("execution: marshal persisted: %w", err)
		}
		rebuiltJSON, err := json.Marshal(rebuiltValue)
		if err != nil {
			return fmt.Errorf("execution: marshal rebuilt: %w", err)
		}
		if string(persistedJSON) != string(rebuiltJSON) {
			return fmt.Errorf("%w: persisted %s rebuilt %s", ErrStateMismatch, row.MutableState, rebuilt)
		}
		return nil
	})
}
