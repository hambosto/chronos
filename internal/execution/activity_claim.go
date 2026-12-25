package execution

import (
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"time"
	"uuid"

	"github.com/ccoveille/go-safecast/v2"

	"github.com/hambosto/chronos/internal/persistence"
)

// ClaimedActivity is one dispatched activity attempt (section
// 7.4): the opaque token, identity fields, and resume state
// (heartbeat details and last failure ride along for the
// executing worker).
type ClaimedActivity struct {
	ActivityID         string
	TaskQueue          string
	WorkflowID         string
	ActivityType       string
	LastFailure        jsontext.Value
	Input              jsontext.Value
	HeartbeatDetails   jsontext.Value
	Token              []byte
	ScheduledEventID   int64
	StartedEventID     int64
	StartToCloseNs     int64
	ScheduleToCloseNs  int64
	HeartbeatTimeoutNs int64
	Attempt            int32
	RunID              uuid.UUID
	NamespaceID        uuid.UUID
}

// ClaimActivityTask runs claim attempts until one valid
// activity is dispatched or the queue drains (section 7.4).
// Each attempt is its own transaction (ClaimActivityTaskOnce)
// so a resolved crashed attempt commits before the next claim
// probes the queue — returning ErrTaskNotAvailable from the
// same transaction would roll the resolution back.
func (s *Service) ClaimActivityTask(ctx context.Context, in persistence.ClaimRequest) (ClaimedActivity, error) {
	if ctx == nil {
		return ClaimedActivity{}, persistence.ErrNilContext
	}
	for {
		claimed, dispatched, err := s.ClaimActivityTaskOnce(ctx, in)
		if err != nil {
			return ClaimedActivity{}, err
		}
		if dispatched {
			return claimed, nil
		}
	}
}

// ClaimActivityTaskOnce makes one claim attempt in one
// transaction: claim a due activity row FOR UPDATE SKIP LOCKED,
// validate the open activity and attempt against mutable
// state, and dispatch (recording ActivityStarted immediately
// when no retry policy is present — deferred to the terminal
// append otherwise — and leasing the row until start-to-close
// so a crashed attempt becomes due for redelivery). Stale rows
// are deleted and crashed attempts resolved in the same
// transaction; dispatched=false tells the caller to attempt
// again (progress was committed), ErrTaskNotAvailable means
// the queue has no due row.
func (s *Service) ClaimActivityTaskOnce(ctx context.Context, req persistence.ClaimRequest) (ClaimedActivity, bool, error) {
	if ctx == nil {
		return ClaimedActivity{}, false, persistence.ErrNilContext
	}
	var out ClaimedActivity
	dispatched := false
	err := s.persistence.Transact(ctx, func(ctx context.Context, txn Transaction) error {
		{
			claimed, err := txn.ActivityTasks.ClaimActivityTask(ctx, persistence.ClaimRequest{
				NamespaceID: req.NamespaceID,
				Queue:       req.Queue,
				Limit:       1,
			})
			if err != nil {
				if errors.Is(err, persistence.ErrNoRows) {
					return ErrTaskNotAvailable
				}
				return fmt.Errorf("execution: claim activity task: %w", err)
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
						return fmt.Errorf("execution: drop stale activity task: %w", err)
					}
					return nil
				}
				return fmt.Errorf("execution: lock claimed execution: %w", err)
			}
			mutable, err := DecodeMutableState(row.MutableState)
			if err != nil {
				return err
			}
			act, actID, found := mutable.ActivityByScheduled(claimed.ScheduledEventID)
			claimedAttempt, cerr := safecast.Convert[int32](claimed.Attempt)
			if cerr != nil {
				return fmt.Errorf("execution: attempt overflow: %w", cerr)
			}
			stale := !found || row.State != StateRunning ||
				act.Attempt != claimedAttempt ||
				(act.Status != ActivityStatusScheduled && act.Status != ActivityStatusRunning)
			if stale {
				if err := txn.WorkflowTasks.DeleteQueueTask(ctx, claimed.ID); err != nil {
					return fmt.Errorf("execution: drop stale activity task: %w", err)
				}
				return nil
			}
			now := txn.Clock.Now()
			if act.Status == ActivityStatusRunning {
				// Lease lapse: the previous attempt was abandoned
				// (worker crash before completion, section 7.4
				// at-least-once). Resolve it as a start-to-close
				// timeout through the retry policy (requeue or
				// terminal), then claim the next due row.
				failure := jsontext.Value(`{"type":"TimeoutError","kind":"START_TO_CLOSE","message":"start-to-close timeout"}`)
				if _, err := s.ResolveActivityFailure(ctx, &txn, &row, &mutable, act, actID, failure, "TimeoutError", TimeoutKindStartToClose); err != nil {
					return fmt.Errorf("execution: resolve crashed attempt: %w", err)
				}
				return nil
			}
			act.Status = ActivityStatusRunning
			act.Identity = req.Identity
			if !act.HasRetryPolicy() {
				startedID := row.NextEventID
				startedData, err := json.Marshal(map[string]any{
					ScheduledEventIDKey: act.ScheduledEventID,
					IdentityKey:         act.Identity,
					AttemptKey:          act.Attempt,
					LastFailureKey:      act.LastFailure,
				}, json.Deterministic(true))
				if err != nil {
					return fmt.Errorf("execution: started data: %w", err)
				}
				if err := txn.History.AppendEvents(ctx, []Event{{
					NamespaceID: claimed.NamespaceID,
					WorkflowID:  claimed.WorkflowID,
					RunID:       claimed.RunID,
					EventID:     startedID,
					Type:        EventActivityStarted,
					Timestamp:   now,
					Data:        startedData,
				}}); err != nil {
					return fmt.Errorf("claim activity task once: %w", err)
				}
				act.StartedEventID = startedID
				row.NextEventID++
				row.HistoryLength++
				row.HistoryBytes += int64(len(startedData))
				mutable.AppendEventRef(startedID, EventActivityStarted)
			}
			if err := txn.ActivityTasks.LeaseActivityTask(ctx, claimed.ID, act.Attempt, now.Add(act.Lease())); err != nil {
				return fmt.Errorf("execution: lease activity task: %w", err)
			}
			timerKey := Key{
				NamespaceID: claimed.NamespaceID,
				WorkflowID:  claimed.WorkflowID,
				RunID:       claimed.RunID,
			}
			if err := txn.Timers.DeleteActivityTimerByKind(ctx, timerKey, act.ScheduledEventID, TimerActivityScheduleToStart); err != nil {
				return fmt.Errorf("execution: delete schedule-to-start timer: %w", err)
			}
			if act.StartToCloseNs > 0 {
				if err := txn.Timers.InsertTimer(ctx, &Timer{
					NamespaceID: claimed.NamespaceID,
					WorkflowID:  claimed.WorkflowID,
					RunID:       claimed.RunID,
					Kind:        TimerActivityStartToClose,
					FireAt:      now.Add(time.Duration(act.StartToCloseNs)),
					EventID:     &act.ScheduledEventID,
					Attempt:     &act.Attempt,
					Version:     0,
					Payload:     act.TimerPayload(),
				}); err != nil {
					return fmt.Errorf("claim activity task once: %w", err)
				}
			}
			if act.HeartbeatTimeoutNs > 0 {
				if err := txn.Timers.InsertTimer(ctx, &Timer{
					NamespaceID: claimed.NamespaceID,
					WorkflowID:  claimed.WorkflowID,
					RunID:       claimed.RunID,
					Kind:        TimerActivityHeartbeat,
					FireAt:      now.Add(time.Duration(act.HeartbeatTimeoutNs)),
					EventID:     &act.ScheduledEventID,
					Attempt:     &act.Attempt,
					Version:     act.HeartbeatCount,
					Payload:     act.TimerPayload(),
				}); err != nil {
					return fmt.Errorf("claim activity task once: %w", err)
				}
			}
			if err := txn.Observer.RecordQueueEvent(ctx, &QueueEvent{
				NamespaceID: claimed.NamespaceID,
				Queue:       req.Queue,
				Kind:        KindActivity,
				Event:       QueueEventDispatch,
				At:          now,
			}); err != nil {
				return fmt.Errorf("claim activity task once: %w", err)
			}
			previousVersion := row.DBVersion
			row.DBVersion++
			encoded, err := mutable.Encode()
			if err != nil {
				return err
			}
			row.MutableState = encoded
			if err := txn.Rows.UpdateExecution(ctx, &Write{
				Row:               &row,
				ExpectedDBVersion: previousVersion,
			}); err != nil {
				return fmt.Errorf("claim activity task once: %w", err)
			}
			if err := s.SyncCatalog(ctx, txn.Catalog, CatalogKey{
				NamespaceID: claimed.NamespaceID,
				RunID:       claimed.RunID,
			}, row.HistoryLength, row.HistoryBytes, "", nil); err != nil {
				return err
			}
			token, err := ActivityTaskToken{
				NamespaceID:      claimed.NamespaceID,
				WorkflowID:       claimed.WorkflowID,
				RunID:            claimed.RunID,
				ScheduledEventID: act.ScheduledEventID,
				StartedEventID:   act.StartedEventID,
				Attempt:          act.Attempt,
			}.Encode()
			if err != nil {
				return err
			}
			out = ClaimedActivity{
				Token:              token,
				NamespaceID:        claimed.NamespaceID,
				WorkflowID:         claimed.WorkflowID,
				RunID:              claimed.RunID,
				ActivityID:         act.ID,
				ActivityType:       act.Type,
				TaskQueue:          act.TaskQueue,
				ScheduledEventID:   act.ScheduledEventID,
				StartedEventID:     act.StartedEventID,
				Attempt:            act.Attempt,
				Input:              act.Input,
				HeartbeatDetails:   act.HeartbeatDetails,
				LastFailure:        act.LastFailure,
				StartToCloseNs:     act.StartToCloseNs,
				ScheduleToCloseNs:  act.ScheduleToCloseNs,
				HeartbeatTimeoutNs: act.HeartbeatTimeoutNs,
			}
			dispatched = true
			return nil
		}
	})
	if err != nil {
		return ClaimedActivity{}, false, fmt.Errorf("claim activity task once: %w", err)
	}
	return out, dispatched, nil
}
