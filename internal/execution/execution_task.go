package execution

import (
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"uuid"

	"github.com/ccoveille/go-safecast/v2"

	"github.com/hambosto/chronos/internal/persistence"
	"github.com/hambosto/chronos/internal/settings"
)

// ErrTaskNotAvailable reports a claim attempt that found no due,
// valid task (the dispatcher long-poll keeps waiting).
var ErrTaskNotAvailable = errors.New("execution: no task available")

// ErrStaleToken reports a workflow task token whose identity or
// db_version no longer matches the locked in-flight task: the task
// completed, failed, timed out, or was superseded (section 7.2).
var ErrStaleToken = errors.New("execution: stale workflow task token")

// ClaimedTask is one claimed workflow task ready for delivery
// (section 7.2 step 1): the opaque token, the event identity,
// and the dense history through the just-appended
// WorkflowTaskStarted (full history; affinity partial delivery
// is Q03, Tier 2).
type ClaimedTask struct {
	QueryID             string
	WorkflowID          string
	QueryType           string
	Updates             []UpdateDelivery
	QueryInput          []byte
	Token               []byte
	History             []Event
	ScheduledEventID    int64
	StartedEventID      int64
	Attempt             int32
	TaskTimeoutSeconds  int32
	RunID               uuid.UUID
	NamespaceID         uuid.UUID
	IsRolloverSuggested bool
	QueryOnly           bool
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
func (s *Service) ClaimWorkflowTask(ctx context.Context, req persistence.ClaimRequest) (ClaimedTask, error) {
	if ctx == nil {
		return ClaimedTask{}, persistence.ErrNilContext
	}
	var out ClaimedTask
	err := s.persistence.Transact(ctx, func(ctx context.Context, txn Transaction) error {
		for {
			claimed, err := txn.WorkflowTasks.ClaimWorkflowTask(ctx, persistence.ClaimRequest{
				NamespaceID: req.NamespaceID,
				Queue:       req.Queue,
				Limit:       1,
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
			row, err := txn.Rows.LockExecution(ctx, key)
			if err != nil {
				if errors.Is(err, persistence.ErrNoRows) {
					if err := txn.WorkflowTasks.DeleteQueueTask(ctx, claimed.ID); err != nil {
						return fmt.Errorf("execution: drop stale task: %w", err)
					}
					continue
				}
				return fmt.Errorf("execution: lock claimed execution: %w", err)
			}
			mutable, err := DecodeMutableState(row.MutableState)
			if err != nil {
				return err
			}
			// Speculative closed-workflow query delivery
			// (section 7.6): no WorkflowTaskStarted appends
			// to a closed history; the queue row is consumed
			// and the buffered query rides the delivery.
			if row.State == StateClosed && mutable.BufferedQuery != nil {
				attempt, err := safecast.Convert[int32](claimed.Attempt)
				if err != nil {
					return fmt.Errorf("execution: attempt overflow: %w", err)
				}
				now := txn.Clock.Now()
				if err := txn.WorkflowTasks.DeleteQueueTask(ctx, claimed.ID); err != nil {
					return fmt.Errorf("execution: delete query task: %w", err)
				}
				if err := txn.Observer.RecordQueueEvent(ctx, &QueueEvent{
					NamespaceID: claimed.NamespaceID,
					Queue:       req.Queue,
					Kind:        KindWorkflow,
					Event:       QueueEventDispatch,
					At:          now,
				}); err != nil {
					return fmt.Errorf("claim workflow task: %w", err)
				}
				history, err := s.LoadHistory(ctx, txn.History, key)
				if err != nil {
					return err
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
					StartedEventID:     0,
					Attempt:            attempt,
					TaskTimeoutSeconds: row.TaskTimeoutS,
					History:            history,
					QueryID:            mutable.BufferedQuery.QueryID,
					QueryType:          mutable.BufferedQuery.Type,
					QueryInput:         mutable.BufferedQuery.Input,
					QueryOnly:          true,
				}
				return nil
			}
			inFlight := mutable.WorkflowTask != nil
			stale := row.State != StateRunning || inFlight
			if !stale {
				scheduled, err := txn.History.HistoryEvents(ctx, HistoryQuery{
					NamespaceID: claimed.NamespaceID,
					WorkflowID:  claimed.WorkflowID,
					RunID:       claimed.RunID,
					FromEventID: claimed.ScheduledEventID,
					Limit:       1,
				})
				if err != nil {
					return fmt.Errorf("execution: scheduled event: %w", err)
				}
				stale = len(scheduled) == 0 || scheduled[0].Type != "WorkflowTaskScheduled"
			}
			if stale {
				if err := txn.WorkflowTasks.DeleteQueueTask(ctx, claimed.ID); err != nil {
					return fmt.Errorf("execution: drop stale task: %w", err)
				}
				continue
			}
			attempt, err := safecast.Convert[int32](claimed.Attempt)
			if err != nil {
				return fmt.Errorf("execution: attempt overflow: %w", err)
			}
			now := txn.Clock.Now()
			startedID := row.NextEventID
			// Suggest stamp (§93(7)(a)): evaluated at claim
			// delivery against stored counters; the checkpoint
			// closes before delivery is handled by the growth
			// path (§93(7)(b)) — a claimed run already past the
			// checkpoint closes here instead of delivering.
			limits := settings.Defaults()
			suggested := limits.RolloverSuggested(row.HistoryLength, row.HistoryBytes)
			if limits.HistoryErrorCheckpoint(row.HistoryLength, row.HistoryBytes) {
				failedData, merr := json.Marshal(map[string]any{
					FailureKey:    jsontext.Value([]byte(`{"type":"HistoryError","message":"history limit exceeded"}`)),
					RetryStateKey: HistoryErrorRetryState,
					NewRunIDKey:   nil,
				}, json.Deterministic(true))
				if merr != nil {
					return fmt.Errorf("execution: history error data: %w", merr)
				}
				if err := txn.History.AppendEvents(ctx, []Event{{
					NamespaceID: claimed.NamespaceID,
					WorkflowID:  claimed.WorkflowID,
					RunID:       claimed.RunID,
					EventID:     startedID,
					Type:        EventExecutionFailed,
					Timestamp:   now,
					Data:        failedData,
				}}); err != nil {
					return fmt.Errorf("claim workflow task: %w", err)
				}
				row.State = StateClosed
				row.Status = StatusFailed
				row.CloseTime = &now
				row.NextEventID++
				row.HistoryLength++
				row.HistoryBytes += int64(len(failedData))
				row.DBVersion++
				encoded, merr := mutable.Encode()
				if merr != nil {
					return merr
				}
				row.MutableState = encoded
				if err := txn.Rows.UpdateExecution(ctx, &Write{
					Row:               &row,
					ExpectedDBVersion: row.DBVersion - 1,
				}); err != nil {
					return fmt.Errorf("claim workflow task: %w", err)
				}
				if err := txn.WorkflowTasks.DeleteQueueTask(ctx, claimed.ID); err != nil {
					return fmt.Errorf("execution: delete claimed task: %w", err)
				}
				if err := s.SyncCatalog(ctx, txn.Catalog, CatalogKey{
					NamespaceID: claimed.NamespaceID,
					RunID:       claimed.RunID,
				}, row.HistoryLength, row.HistoryBytes, StatusFailed, &now); err != nil {
					return err
				}
				continue
			}
			startedData, err := json.Marshal(map[string]any{
				ScheduledEventIDKey: claimed.ScheduledEventID,
				AttemptKey:          attempt,
				"suggest_rollover":  suggested,
			}, json.Deterministic(true))
			if err != nil {
				return fmt.Errorf("execution: started data: %w", err)
			}
			if err := txn.History.AppendEvents(ctx, []Event{{
				NamespaceID: claimed.NamespaceID,
				WorkflowID:  claimed.WorkflowID,
				RunID:       claimed.RunID,
				EventID:     startedID,
				Type:        EventWorkflowTaskStarted,
				Timestamp:   now,
				Data:        startedData,
			}}); err != nil {
				return fmt.Errorf("claim workflow task: %w", err)
			}
			if err := txn.WorkflowTasks.DeleteQueueTask(ctx, claimed.ID); err != nil {
				return fmt.Errorf("execution: delete claimed task: %w", err)
			}
			// Server-side start-to-close timer (upstream
			// WorkflowTaskTimeoutTask armed at StartedTime +
			// WorkflowTaskTimeout): a worker that never completes
			// is timed out by the timer processor, not only by
			// cooperative SDK self-report.
			if err := txn.Timers.InsertTimer(ctx, &Timer{
				NamespaceID: claimed.NamespaceID,
				WorkflowID:  claimed.WorkflowID,
				RunID:       claimed.RunID,
				Kind:        TimerWorkflowTaskTimeout,
				FireAt:      now.Add(StartedTimeout(&ClaimedTask{Attempt: attempt, TaskTimeoutSeconds: row.TaskTimeoutS})),
				EventID:     &claimed.ScheduledEventID,
				Attempt:     &attempt,
				Version:     0,
			}); err != nil {
				return fmt.Errorf("execution: workflow task timeout timer: %w", err)
			}
			if err := txn.Observer.RecordQueueEvent(ctx, &QueueEvent{
				NamespaceID: claimed.NamespaceID,
				Queue:       req.Queue,
				Kind:        KindWorkflow,
				Event:       QueueEventDispatch,
				At:          now,
			}); err != nil {
				return fmt.Errorf("claim workflow task: %w", err)
			}
			previousVersion := row.DBVersion
			row.NextEventID++
			row.HistoryLength++
			row.HistoryBytes += int64(len(startedData))
			row.DBVersion++
			mutable.AppendEventRef(startedID, EventWorkflowTaskStarted)
			mutable.WorkflowTask = &WorkflowTaskState{
				ScheduledEventID: claimed.ScheduledEventID,
				StartedEventID:   startedID,
				Attempt:          attempt,
				DBVersion:        row.DBVersion,
				TimeoutSeconds: func() float64 {
					ct := ClaimedTask{
						Attempt:            attempt,
						TaskTimeoutSeconds: row.TaskTimeoutS,
					}
					return StartedTimeout(&ct).Seconds()
				}(),
			}
			encoded, err := mutable.Encode()
			if err != nil {
				return err
			}
			row.MutableState = encoded
			if err := txn.Rows.UpdateExecution(ctx, &Write{
				Row:               &row,
				ExpectedDBVersion: previousVersion,
			}); err != nil {
				return fmt.Errorf("claim workflow task: %w", err)
			}
			if err := s.SyncCatalog(ctx, txn.Catalog, CatalogKey{
				NamespaceID: claimed.NamespaceID,
				RunID:       claimed.RunID,
			}, row.HistoryLength, row.HistoryBytes, "", nil); err != nil {
				return err
			}
			// Delivery snapshot: dense history through the started
			// event, read in the same transaction (section 7.2).
			history, err := s.LoadHistory(ctx, txn.History, key)
			if err != nil {
				return err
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
				Token:               token,
				NamespaceID:         claimed.NamespaceID,
				WorkflowID:          claimed.WorkflowID,
				RunID:               claimed.RunID,
				ScheduledEventID:    claimed.ScheduledEventID,
				StartedEventID:      startedID,
				Attempt:             attempt,
				TaskTimeoutSeconds:  row.TaskTimeoutS,
				History:             history,
				IsRolloverSuggested: suggested,
			}
			if mutable.BufferedQuery != nil {
				out.QueryID = mutable.BufferedQuery.QueryID
				out.QueryType = mutable.BufferedQuery.Type
				out.QueryInput = mutable.BufferedQuery.Input
			}
			for _, pending := range mutable.PendingUpdates {
				out.Updates = append(out.Updates, UpdateDelivery{
					UpdateID: pending.UpdateID,
					Name:     pending.Name,
					Input:    pending.Input,
				})
			}
			return nil
		}
	})
	if err != nil {
		return ClaimedTask{}, fmt.Errorf("claim workflow task: %w", err)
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
		mutable, err := DecodeMutableState(row.MutableState)
		if err != nil {
			return err
		}
		if mutable.WorkflowTask == nil {
			return ErrStaleToken
		}
		task := mutable.WorkflowTask
		if task.DBVersion != row.DBVersion ||
			task.ScheduledEventID != decoded.ScheduledEventID ||
			task.Attempt != decoded.Attempt {
			return ErrStaleToken
		}
		return nil
	}); err != nil {
		return fmt.Errorf("validate workflow task token: %w", err)
	}
	return nil
}
