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

// ClaimedActivity is one dispatched activity attempt (section
// 7.4): the opaque token, identity fields, and resume state
// (heartbeat details and last failure ride along for the
// executing worker).
type ClaimedActivity struct {
	Token              []byte
	NamespaceID        uuid.UUID
	WorkflowID         string
	RunID              uuid.UUID
	ActivityID         string
	ActivityType       string
	TaskQueue          string
	ScheduledEventID   int64
	StartedEventID     int64
	Attempt            int32
	Input              json.RawMessage
	HeartbeatDetails   json.RawMessage
	LastFailure        json.RawMessage
	StartToCloseNs     int64
	ScheduleToCloseNs  int64
	HeartbeatTimeoutNs int64
}

// ClaimActivityTask runs claim attempts until one valid activity
// is dispatched or the queue drains (section 7.4): inside one
// transaction it claims a due activity row FOR UPDATE SKIP
// LOCKED, validates the open activity and attempt against
// mutable state, records ActivityStarted immediately when no
// retry policy is present (deferred to the terminal append
// otherwise), and leases the row until start-to-close so a
// crashed attempt becomes due for redelivery. Stale rows are
// deleted and the loop continues in the same transaction.
func (s *Service) ClaimActivityTask(ctx context.Context, in ClaimRequest) (ClaimedActivity, error) {
	if ctx == nil {
		return ClaimedActivity{}, persistence.ErrNilContext
	}
	var out ClaimedActivity
	err := s.persistence.Transact(ctx, func(ctx context.Context, tx Tx) error {
		for {
			claimed, err := tx.ClaimActivityTask(ctx, persistence.ClaimRequest{
				NamespaceID: in.NamespaceID, Queue: in.Queue, Limit: 1,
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
			row, err := tx.LockExecution(ctx, key)
			if err != nil {
				if errors.Is(err, persistence.ErrNoRows) {
					if err := tx.DeleteQueueTask(ctx, claimed.ID); err != nil {
						return fmt.Errorf("execution: drop stale activity task: %w", err)
					}
					continue
				}
				return fmt.Errorf("execution: lock claimed execution: %w", err)
			}
			mutable, err := DecodeMutableState(row.MutableState)
			if err != nil {
				return err
			}
			act, _, found := mutable.ActivityByScheduled(claimed.ScheduledEventID)
			claimedAttempt, cerr := safecast.Convert[int32](claimed.Attempt)
			if cerr != nil {
				return fmt.Errorf("execution: attempt overflow: %w", cerr)
			}
			stale := !found || row.State != StateRunning ||
				act.Attempt != claimedAttempt ||
				(act.Status != ActivityStatusScheduled && act.Status != ActivityStatusRunning)
			if stale {
				if err := tx.DeleteQueueTask(ctx, claimed.ID); err != nil {
					return fmt.Errorf("execution: drop stale activity task: %w", err)
				}
				continue
			}
			now := tx.Now()
			if act.Status == ActivityStatusRunning {
				// Lease lapse: the previous attempt was abandoned
				// (worker crash before completion, section 7.4
				// at-least-once). Count it as a start-to-close
				// timeout and redispatch as the next attempt.
				act.Attempt++
				act.LastFailure = json.RawMessage(`{"type":"TimeoutError","kind":"START_TO_CLOSE","message":"start-to-close timeout"}`)
				act.LastFailureType = "TimeoutError"
				act.LastFailureRetryState = RetryStateTimeout
			}
			act.Status = ActivityStatusRunning
			act.Identity = in.Identity
			if !act.HasRetryPolicy() {
				startedID := row.NextEventID
				startedData, err := json.Marshal(map[string]any{
					"scheduled_event_id": act.ScheduledEventID,
					"identity":           act.Identity,
					"attempt":            act.Attempt,
					"last_failure":       act.LastFailure,
				})
				if err != nil {
					return fmt.Errorf("execution: started data: %w", err)
				}
				if err := tx.AppendEvents(ctx, []persistence.Event{{
					NamespaceID: claimed.NamespaceID, WorkflowID: claimed.WorkflowID,
					RunID: claimed.RunID, EventID: startedID, Type: EventActivityStarted,
					Timestamp: now, Data: startedData,
				}}); err != nil {
					return err
				}
				act.StartedEventID = startedID
				row.NextEventID++
				row.HistoryLength++
				row.HistoryBytes += int64(len(startedData))
				mutable.AppendEventRef(startedID, EventActivityStarted)
			}
			if err := tx.LeaseActivityTask(ctx, claimed.ID, act.Attempt, now.Add(act.Lease())); err != nil {
				return fmt.Errorf("execution: lease activity task: %w", err)
			}
			if err := tx.RecordQueueEvent(ctx, QueueEvent{
				NamespaceID: claimed.NamespaceID, Queue: in.Queue, Kind: KindActivity,
				Event: "dispatch", At: now,
			}); err != nil {
				return err
			}
			previousVersion := row.DbVersion
			row.DbVersion++
			encoded, err := mutable.Encode()
			if err != nil {
				return err
			}
			row.MutableState = encoded
			if err := tx.UpdateExecution(ctx, Write{
				Row: row, ExpectedDbVersion: previousVersion,
			}); err != nil {
				return err
			}
			if err := s.SyncCatalog(ctx, tx, CatalogKey{
				NamespaceID: claimed.NamespaceID, RunID: claimed.RunID,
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
				Token: token, NamespaceID: claimed.NamespaceID,
				WorkflowID: claimed.WorkflowID, RunID: claimed.RunID,
				ActivityID: act.ID, ActivityType: act.Type, TaskQueue: act.TaskQueue,
				ScheduledEventID: act.ScheduledEventID, StartedEventID: act.StartedEventID,
				Attempt: act.Attempt, Input: act.Input,
				HeartbeatDetails: act.HeartbeatDetails, LastFailure: act.LastFailure,
				StartToCloseNs: act.StartToCloseNs, ScheduleToCloseNs: act.ScheduleToCloseNs,
				HeartbeatTimeoutNs: act.HeartbeatTimeoutNs,
			}
			return nil
		}
	})
	if err != nil {
		return ClaimedActivity{}, err
	}
	return out, nil
}
