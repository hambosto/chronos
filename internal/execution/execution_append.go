package execution

import (
	"bytes"
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"maps"
	"time"
	"uuid"

	"github.com/ccoveille/go-safecast/v2"

	"github.com/hambosto/chronos/internal/persistence"
	"github.com/hambosto/chronos/internal/settings"
)

// AppendEvent is one event to append (dense id assigned by caller).
type AppendEvent struct {
	Type      string
	Data      []byte
	Principal []byte
	EventID   int64
	Version   int64
}

// AppendRequest carries one dense history append (I1).
type AppendRequest struct {
	WorkflowID  string
	Events      []AppendEvent
	NamespaceID uuid.UUID
	RunID       uuid.UUID
}

// AppendEvents appends dense events under the execution lock: every
// event_id must equal the persisted next id in order (I1), closed
// executions reject appends (I7), and the persisted mutable state is
// folded in the same transaction with a db_version CAS (I2). History
// count/size and transaction-byte limits reject over-limit batches.
func (s *Service) AppendEvents(ctx context.Context, req AppendRequest) error {
	if ctx == nil {
		return persistence.ErrNilContext
	}
	limits := settings.Defaults()
	var batchBytes int64
	for _, event := range req.Events {
		batchBytes += int64(len(event.Data))
	}
	if verdict := limits.CheckTransaction(batchBytes); verdict.Level == settings.LevelError {
		return fmt.Errorf("execution: %s: %w", verdict.Cause, ErrLimitExceeded)
	}
	err := s.persistence.Transact(ctx, func(ctx context.Context, txn Transaction) error {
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
		if row.State == StateClosed {
			return ErrExecutionClosed
		}
		nextID := row.NextEventID
		historyLen := row.HistoryLength
		historyBytes := row.HistoryBytes
		now := txn.Clock.Now() // transaction-constant (section 18.6): fetch once
		batch := make([]Event, 0, len(req.Events))
		for _, event := range req.Events {
			if event.EventID != nextID {
				return ErrHistoryGap
			}
			batch = append(batch, Event{
				NamespaceID: req.NamespaceID,
				WorkflowID:  req.WorkflowID,
				RunID:       req.RunID,
				EventID:     event.EventID,
				Type:        event.Type,
				Timestamp:   now,
				Version:     event.Version,
				Data:        event.Data,
				Principal:   event.Principal,
			})
			nextID++
			historyLen++
			historyBytes += int64(len(event.Data))
		}
		// Checkpoint semantics: a growth path that crosses the
		// checkpoint closes the run in this transaction
		// (ExecutionFailed{retry_state=history_error}, §7.9) —
		// never a silent reject. AppendEvents callers are
		// internal growth paths (claim/complete-close); the
		// close itself rides this transaction's batch.
		if limits.HistoryErrorCheckpoint(historyLen, historyBytes) {
			failedData, merr := json.Marshal(map[string]any{
				FailureKey:    jsontext.Value([]byte(`{"type":"HistoryError","message":"history limit exceeded"}`)),
				RetryStateKey: HistoryErrorRetryState,
				NewRunIDKey:   nil,
			}, json.Deterministic(true))
			if merr != nil {
				return fmt.Errorf("execution: history error data: %w", merr)
			}
			batch = append(batch, Event{
				NamespaceID: req.NamespaceID,
				WorkflowID:  req.WorkflowID,
				RunID:       req.RunID,
				EventID:     nextID,
				Type:        EventExecutionFailed,
				Timestamp:   now,
				Data:        failedData,
			})
			nextID++
			historyLen++
			historyBytes += int64(len(failedData))
		}
		if err := txn.History.AppendEvents(ctx, batch); err != nil {
			return fmt.Errorf("execution: append events: %w", err)
		}
		// Fold the appended events into persisted mutable state in the
		// same transaction (never append events without state).
		mutable, err := DecodeMutableState(row.MutableState)
		if err != nil {
			return err
		}
		for _, event := range req.Events {
			mutable.AppendEventRef(event.EventID, event.Type)
		}
		closeStatus := ""
		var closeTimePtr *time.Time
		if limits.HistoryErrorCheckpoint(historyLen, historyBytes) {
			mutable.AppendEventRef(nextID-1, EventExecutionFailed)
			closeStatus = StatusFailed
			closeTimePtr = &now
			row.State = StateClosed
			row.Status = StatusFailed
			row.CloseTime = &now
		}
		encoded, err := mutable.Encode()
		if err != nil {
			return err
		}
		row.NextEventID = nextID
		row.DBVersion++
		row.MutableState = encoded
		row.HistoryLength = historyLen
		row.HistoryBytes = historyBytes
		if err := txn.Rows.UpdateExecution(ctx, &Write{
			Row:               &row,
			ExpectedDBVersion: row.DBVersion - 1,
		}); err != nil {
			return fmt.Errorf("execution: update execution: %w", err)
		}
		return s.SyncCatalog(ctx, txn.Catalog, CatalogKey{
			NamespaceID: req.NamespaceID,
			RunID:       req.RunID,
		}, historyLen, historyBytes, closeStatus, closeTimePtr)
	})
	if err != nil {
		return fmt.Errorf("execution: append events: %w", err)
	}
	return nil
}

// VerifyRequest identifies one execution for VerifyMutableState.
type VerifyRequest struct {
	WorkflowID  string
	NamespaceID uuid.UUID
	RunID       uuid.UUID
}

// VerifyMutableState rebuilds mutable state from history and compares
// it to the persisted column inside one transaction (I2): mismatch is
// ErrStateMismatch. The rebuild folds ExecutionStarted attributes
// (request_id, input, identity, headers) and every event id/type;
// full transition folding lands with the workflow-task engine (M2.2).
func (s *Service) VerifyMutableState(ctx context.Context, req VerifyRequest) error {
	if ctx == nil {
		return persistence.ErrNilContext
	}
	err := s.persistence.Transact(ctx, func(ctx context.Context, txn Transaction) error {
		row, err := txn.Rows.LockExecution(ctx, Key(req))
		if err != nil {
			if errors.Is(err, persistence.ErrNoRows) {
				return ErrExecutionNotFound
			}
			return fmt.Errorf("execution: lock execution: %w", err)
		}
		// Stream the fold page-by-page (1000 events): the whole
		// history is never materialized, so verify cost stays
		// O(page) beyond the rebuilt index itself.
		rebuilt := MutableState{Events: []MutableEventRef{}}
		from := int64(1)
		for {
			page, pageErr := txn.History.HistoryEvents(ctx, HistoryQuery{
				NamespaceID: req.NamespaceID,
				WorkflowID:  req.WorkflowID,
				RunID:       req.RunID,
				FromEventID: from,
				Limit:       HistoryPageSize,
			})
			if pageErr != nil {
				return fmt.Errorf("execution: history: %w", pageErr)
			}
			for idx := range page {
				var attrs map[string]any
				if err := json.Unmarshal(page[idx].Data, &attrs); err != nil {
					return fmt.Errorf("execution: decode page[idx] %d: %w", page[idx].EventID, err)
				}
				if page[idx].Type == EventExecutionStarted {
					if v, ok := attrs[IdentityKey].(string); ok {
						rebuilt.Identity = v
					}
					if v, ok := attrs["annotations"].(map[string]any); ok && len(v) > 0 {
						rebuilt.Annotations = map[string]string{}
						for key, raw := range v {
							if text, isText := raw.(string); isText {
								rebuilt.Annotations[key] = text
							}
						}
					}
					if v, ok := attrs["input"]; ok {
						raw, marshalErr := json.Marshal(v, json.Deterministic(true))
						if marshalErr != nil {
							return fmt.Errorf("execution: rebuild input: %w", marshalErr)
						}
						rebuilt.Input = raw
					}
					if v, ok := attrs["request_id"].(string); ok {
						rebuilt.RequestID = v
					}
					if v, ok := attrs["headers"].(map[string]any); ok {
						headers := make(map[string]string, len(v))
						for key, raw := range v {
							if text, isText := raw.(string); isText {
								headers[key] = text
							}
						}
						rebuilt.Headers = headers
					}
				}
				// Buffered signals fold into the signals list in
				// arrival order (section 7.2.5), matching the fold
				// completion persists; verify must reproduce it (I2).
				if page[idx].Type == EventExecutionSignaled {
					if v, ok := attrs["name"].(string); ok {
						rebuilt.Signals = append(rebuilt.Signals, v)
					}
					if v, ok := attrs["request_id"].(string); ok && v != "" {
						rebuilt.SignalRequestIDs = append(rebuilt.SignalRequestIDs, v)
					}
				}
				if page[idx].Type == EventWorkflowTaskFailed && attrs["cause"] == UnhandledCommandCause {
					rebuilt.ClosingRetry = true
				}
				if page[idx].Type == EventWorkflowTaskCompleted {
					rebuilt.ClosingRetry = false
					rebuilt.HasCompletedTask = true
					rebuilt.CompletedCleanly = true
					rebuilt.FailedAttempt = 0
				}
				if page[idx].Type == EventWorkflowTaskFailed || page[idx].Type == EventWorkflowTaskTimedOut {
					rebuilt.CompletedCleanly = false
					if attemptFloat, ok := attrs[AttemptKey].(float64); ok {
						attempt, convErr := safecast.Convert[int32](attemptFloat)
						if convErr != nil {
							return fmt.Errorf("execution: rebuild attempt: %w", convErr)
						}
						rebuilt.FailedAttempt = attempt
					}
				}
				if page[idx].Type == EventExecutionTerminated {
					rebuilt.CompletedCleanly = false
				}
				if page[idx].Type == EventAnnotationsModified {
					if v, ok := attrs["upserted_annotations"].(map[string]any); ok {
						if rebuilt.Annotations == nil {
							rebuilt.Annotations = map[string]string{}
						}
						for key, raw := range v {
							if text, isText := raw.(string); isText {
								if text == "" {
									delete(rebuilt.Annotations, key)
								} else {
									rebuilt.Annotations[key] = text
								}
							}
						}
					}
				}
				if page[idx].Type == EventIndexedAttributesUpserted {
					if v, ok := attrs["indexed_attributes"].(map[string]any); ok {
						if rebuilt.IndexedAttributes == nil {
							rebuilt.IndexedAttributes = map[string]any{}
						}
						maps.Copy(rebuilt.IndexedAttributes, v)
					}
				}
				if page[idx].Type == EventUpdateAccepted {
					if v, updateOK := attrs["update_id"].(string); updateOK {
						if rebuilt.AcceptedUpdates == nil {
							rebuilt.AcceptedUpdates = map[string]int64{}
						}
						rebuilt.AcceptedUpdates[v] = page[idx].EventID
					}
				}
				if page[idx].Type == EventUpdateCompleted {
					if v, updateOK := attrs["update_id"].(string); updateOK {
						delete(rebuilt.AcceptedUpdates, v)
						if rebuilt.CompletedUpdates == nil {
							rebuilt.CompletedUpdates = map[string]bool{}
						}
						rebuilt.CompletedUpdates[v] = true
					}
				}
				rebuilt.AppendEventRef(page[idx].EventID, page[idx].Type)
			}
			if len(page) < HistoryPageSize {
				break
			}
			from = page[len(page)-1].EventID + 1
		}
		persisted, err := DecodeMutableState(row.MutableState)
		if err != nil {
			return fmt.Errorf("execution: persisted state: %w", err)
		}
		// WorkflowTask is transient claim state, not derived by
		// the verify fold (the fold stops at events/signals);
		// clear it on both sides before comparing. Open
		// activities carry attempt/heartbeat progress that
		// history intentionally does not record until terminal
		// outcomes (section 7.4 retry silence), and open timers
		// are live rows of the same kind (section 7.5), so they
		// clear the same way; terminal folds are covered by
		// the event index and conformance assertions.
		rebuilt.WorkflowTask = nil
		persisted.WorkflowTask = nil
		rebuilt.Activities = nil
		persisted.Activities = nil
		rebuilt.Timers = nil
		persisted.Timers = nil
		// Open children are live delivery state like activities
		// (initiated/started progress rides outbox delivery,
		// section 7.7); terminal folds are covered by the
		// event index and conformance assertions.
		rebuilt.Children = nil
		persisted.Children = nil
		// External pending counters/outcome maps are delivery
		// state keyed on outbox rows (section 7.7), cleared the
		// same way; outcome events are covered by the index.
		rebuilt.ExternalSignalOutcomes = nil
		persisted.ExternalSignalOutcomes = nil
		rebuilt.ExternalCancelOutcomes = nil
		persisted.ExternalCancelOutcomes = nil
		rebuilt.PendingExternalSignals = 0
		persisted.PendingExternalSignals = 0
		rebuilt.PendingExternalCancels = 0
		persisted.PendingExternalCancels = 0
		// BufferedQuery is delivery state for an unanswered
		// query (section 7.6), not history-derived state.
		rebuilt.BufferedQuery = nil
		persisted.BufferedQuery = nil
		// PendingUpdates are likewise delivery state; only
		// AcceptedUpdates (from UpdateAccepted events) is
		// history-derived and compared below.
		rebuilt.PendingUpdates = nil
		persisted.PendingUpdates = nil
		// AcceptedUpdates is normalized to nil on both sides
		// by the Encode path (empty maps omit); no-op kept
		// for clarity of the comparison below.
		rebuiltJSON, err := rebuilt.Encode()
		if err != nil {
			return fmt.Errorf("execution: marshal rebuilt: %w", err)
		}
		persistedJSON, err := persisted.Encode()
		if err != nil {
			return fmt.Errorf("execution: marshal persisted: %w", err)
		}
		if !bytes.Equal(persistedJSON, rebuiltJSON) {
			return fmt.Errorf("%w: persisted %s rebuilt %s", ErrStateMismatch, persistedJSON, rebuiltJSON)
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("execution: verify mutable state: %w", err)
	}
	return nil
}
