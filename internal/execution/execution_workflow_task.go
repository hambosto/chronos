package execution

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"uuid"

	"github.com/ccoveille/go-safecast/v2"
	"github.com/hambosto/chronos/internal/persistence"
)

// ErrTaskNotAvailable reports a claim attempt that found no due,
// valid workflow task (the dispatcher long-poll keeps waiting).
var ErrTaskNotAvailable = errors.New("execution: no workflow task available")

// ErrStaleToken reports a workflow task token whose identity or
// db_version no longer matches the locked in-flight task: the task
// completed, failed, timed out, or was superseded (section 7.2).
var ErrStaleToken = errors.New("execution: stale workflow task token")

// ClaimRequest selects one workflow task queue claim (section 7.2).
type ClaimRequest struct {
	NamespaceID uuid.UUID
	Queue       string
}

// ClaimedTask is one claimed workflow task ready for delivery: the
// opaque token, the event identity, and the dense history through
// the just-appended WorkflowTaskStarted (full history; affinity
// partial delivery is Q03, Tier 2).
type ClaimedTask struct {
	Token              []byte
	NamespaceID        uuid.UUID
	WorkflowID         string
	RunID              uuid.UUID
	ScheduledEventID   int64
	StartedEventID     int64
	Attempt            int32
	TaskTimeoutSeconds int32
	History            []persistence.Event
}

// ClaimWorkflowTask runs claim attempts until one valid task is
// claimed or the queue drains (section 7.2 step 1): inside one
// transaction it claims a queue row FOR UPDATE SKIP LOCKED,
// validates the execution is running and the scheduled event is
// still unanswered, appends WorkflowTaskStarted, folds the
// in-flight task into mutable state under the db_version CAS,
// updates the catalog, and deletes the queue row. Stale rows
// (unknown/closed/paused execution, already in-flight task, missing
// scheduled event) are deleted and the loop continues in the same
// transaction; an empty queue is ErrTaskNotAvailable.
func (s *Service) ClaimWorkflowTask(ctx context.Context, in ClaimRequest) (ClaimedTask, error) {
	if ctx == nil {
		return ClaimedTask{}, persistence.ErrNilContext
	}
	var out ClaimedTask
	err := s.persistence.Transact(ctx, func(ctx context.Context, tx Tx) error {
		for {
			claimed, err := tx.ClaimWorkflowTask(ctx, persistence.ClaimRequest{
				NamespaceID: in.NamespaceID, Queue: in.Queue, Limit: 1,
			})
			if err != nil {
				if errors.Is(err, persistence.ErrNoRows) {
					return ErrTaskNotAvailable
				}
				return fmt.Errorf("execution: claim task: %w", err)
			}
			key := Key{
				NamespaceID: claimed.NamespaceID,
				WorkflowID:  claimed.WorkflowID,
				RunID:       claimed.RunID,
			}
			row, err := tx.LockExecution(ctx, key)
			if err != nil {
				if errors.Is(err, persistence.ErrNoRows) {
					if err := tx.DeleteQueueTask(ctx, claimed.ID); err != nil {
						return fmt.Errorf("execution: drop stale task: %w", err)
					}
					continue
				}
				return fmt.Errorf("execution: lock claimed execution: %w", err)
			}
			var mutable map[string]any
			if err := json.Unmarshal(row.MutableState, &mutable); err != nil {
				return fmt.Errorf("execution: decode mutable state: %w", err)
			}
			_, inFlight := mutable["workflow_task"]
			stale := row.State != "running" || row.Paused || inFlight
			if !stale {
				scheduled, err := tx.HistoryEvents(ctx, HistoryQuery{
					NamespaceID: claimed.NamespaceID, WorkflowID: claimed.WorkflowID,
					RunID: claimed.RunID, FromEventID: claimed.ScheduledEventID, Limit: 1,
				})
				if err != nil {
					return fmt.Errorf("execution: scheduled event: %w", err)
				}
				stale = len(scheduled) == 0 || scheduled[0].Type != "WorkflowTaskScheduled"
			}
			if stale {
				if err := tx.DeleteQueueTask(ctx, claimed.ID); err != nil {
					return fmt.Errorf("execution: drop stale task: %w", err)
				}
				continue
			}
			attempt, err := safecast.Convert[int32](claimed.Attempt)
			if err != nil {
				return fmt.Errorf("execution: attempt overflow: %w", err)
			}
			now := tx.Now()
			startedID := row.NextEventID
			startedData, err := json.Marshal(map[string]any{
				"scheduled_event_id": claimed.ScheduledEventID,
				"attempt":            attempt,
			})
			if err != nil {
				return fmt.Errorf("execution: started data: %w", err)
			}
			if err := tx.AppendEvents(ctx, []persistence.Event{{
				NamespaceID: claimed.NamespaceID, WorkflowID: claimed.WorkflowID,
				RunID: claimed.RunID, EventID: startedID, Type: "WorkflowTaskStarted",
				Timestamp: now, Data: startedData,
			}}); err != nil {
				return err
			}
			if err := tx.DeleteQueueTask(ctx, claimed.ID); err != nil {
				return fmt.Errorf("execution: delete claimed task: %w", err)
			}
			if err := tx.RecordQueueEvent(ctx, QueueEvent{
				NamespaceID: claimed.NamespaceID, Queue: in.Queue, Kind: "workflow",
				Event: "dispatch", At: now,
			}); err != nil {
				return err
			}
			previousVersion := row.DbVersion
			row.NextEventID++
			row.HistoryLength++
			row.HistoryBytes += int64(len(startedData))
			row.DbVersion++
			folded, foldedOK := mutable["events"].([]any)
			if !foldedOK {
				folded = []any{}
			}
			mutable["events"] = append(folded, map[string]any{
				"id": startedID, "type": "WorkflowTaskStarted",
			})
			mutable["workflow_task"] = map[string]any{
				"scheduled_event_id": claimed.ScheduledEventID,
				"started_event_id":   startedID,
				"attempt":            attempt,
				"db_version":         row.DbVersion,
				"timeout_seconds": ClaimedTask{
					Attempt: attempt, TaskTimeoutSeconds: row.TaskTimeoutS,
				}.StartedTimeout().Seconds(),
			}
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
				NamespaceID: claimed.NamespaceID, RunID: claimed.RunID,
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
			// Delivery snapshot: dense history through the started
			// event, read in the same transaction (section 7.2).
			history := []persistence.Event{}
			from := int64(1)
			for {
				page, err := tx.HistoryEvents(ctx, HistoryQuery{
					NamespaceID: claimed.NamespaceID, WorkflowID: claimed.WorkflowID,
					RunID: claimed.RunID, FromEventID: from, Limit: 1000,
				})
				if err != nil {
					return fmt.Errorf("execution: delivery history: %w", err)
				}
				history = append(history, page...)
				if len(page) < 1000 {
					break
				}
				from = page[len(page)-1].EventID + 1
			}
			token, err := WorkflowTaskToken{
				NamespaceID:      claimed.NamespaceID,
				WorkflowID:       claimed.WorkflowID,
				RunID:            claimed.RunID,
				ScheduledEventID: claimed.ScheduledEventID,
				Attempt:          attempt,
			}.Encode()
			if err != nil {
				return err
			}
			out = ClaimedTask{
				Token:              token,
				NamespaceID:        claimed.NamespaceID,
				WorkflowID:         claimed.WorkflowID,
				RunID:              claimed.RunID,
				ScheduledEventID:   claimed.ScheduledEventID,
				StartedEventID:     startedID,
				Attempt:            attempt,
				TaskTimeoutSeconds: row.TaskTimeoutS,
				History:            history,
			}
			return nil
		}
	})
	if err != nil {
		return ClaimedTask{}, err
	}
	return out, nil
}

// ValidateWorkflowTaskToken checks a delivered token against the
// locked in-flight workflow task (identity + db_version, section
// 7.2 step 4 precondition). Completion re-checks under its own
// lock; this read validates poll-side staleness for callers that
// hold a token across a crash or redeploy. Malformed bytes are
// ErrInvalidToken; mismatch is ErrStaleToken (FailedPrecondition at
// the wire boundary, section 8).
func (s *Service) ValidateWorkflowTaskToken(ctx context.Context, token []byte) error {
	if ctx == nil {
		return persistence.ErrNilContext
	}
	decoded, err := DecodeWorkflowTaskToken(token)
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
		var mutable map[string]any
		if err := json.Unmarshal(row.MutableState, &mutable); err != nil {
			return fmt.Errorf("execution: decode mutable state: %w", err)
		}
		task, taskOK := mutable["workflow_task"].(map[string]any)
		if !taskOK {
			return ErrStaleToken
		}
		version, versionOK := task["db_version"].(float64)
		if !versionOK || version != float64(row.DbVersion) ||
			task["scheduled_event_id"] != float64(decoded.ScheduledEventID) ||
			task["attempt"] != float64(decoded.Attempt) {
			return ErrStaleToken
		}
		return nil
	})
}
