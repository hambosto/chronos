package execution

import (
	"context"
	"encoding/json/jsontext"
	"errors"
	"fmt"
	"time"
	"uuid"

	"github.com/hambosto/chronos/internal/persistence"
	"github.com/hambosto/chronos/internal/settings"
)

// HeartbeatRequest carries one activity heartbeat by token
// (section 7.4): details bytes plus the claim credential.
type HeartbeatRequest struct {
	Token   []byte
	Details []byte
}

// HeartbeatByIDRequest carries one heartbeat addressed by
// workflow and activity ID instead of a task token.
type HeartbeatByIDRequest struct {
	WorkflowID  string
	ActivityID  string
	Details     []byte
	NamespaceID uuid.UUID
}

// HeartbeatResponse reports the flags the executing attempt
// must observe (section 7.4): cancellation requested and
// paused state.
type HeartbeatResponse struct {
	CancelRequested bool
	Paused          bool
}

// RecordHeartbeat txn heartbeat details for the token's
// running attempt, extends the heartbeat timer, and returns
// the cancel/paused flags (section 7.4, A03).
func (s *Service) RecordHeartbeat(ctx context.Context, req HeartbeatRequest) (HeartbeatResponse, error) {
	if ctx == nil {
		return HeartbeatResponse{}, persistence.ErrNilContext
	}
	decoded, err := DecodeActivityTaskToken(req.Token)
	if err != nil {
		return HeartbeatResponse{}, err
	}
	var response HeartbeatResponse
	err = s.persistence.Transact(ctx, func(ctx context.Context, txn Transaction) error {
		row, act, mutable, actKey, err := s.LockedActivity(ctx, txn.Rows, decoded)
		if err != nil {
			return err
		}
		// Oversize heartbeat details fail the activity
		// immediately (upstream HeartbeatExceedsLimit,
		// workflow_handler.go:1658-1672) and the response
		// reports CancelRequested=true with success.
		limits := settings.Defaults()
		if limits.CheckPayload(int64(len(req.Details))).Level == settings.LevelError {
			failure := ServerFailurePayload("HeartbeatExceedsLimit")
			if _, resolveErr := s.ResolveActivityFailure(ctx, &txn, &row, &mutable, act, actKey, jsontext.Value(failure), ServerErrorFailureType, ""); resolveErr != nil {
				return resolveErr
			}
			response = HeartbeatResponse{CancelRequested: true}
			return nil
		}
		response, err = s.ApplyHeartbeat(ctx, &txn, &row, &mutable, act, req.Details)
		return err
	})
	if err != nil {
		return HeartbeatResponse{}, fmt.Errorf("record heartbeat: %w", err)
	}
	return response, nil
}

// RecordHeartbeatByID txn heartbeat details for the open
// activity addressed by workflow/activity ID in the current
// run (section 7.4 async surface beyond the task token).
func (s *Service) RecordHeartbeatByID(ctx context.Context, req HeartbeatByIDRequest) (HeartbeatResponse, error) {
	if ctx == nil {
		return HeartbeatResponse{}, persistence.ErrNilContext
	}
	var response HeartbeatResponse
	err := s.persistence.Transact(ctx, func(ctx context.Context, txn Transaction) error {
		current, err := txn.Current.CurrentRun(ctx, CurrentKey{
			NamespaceID: req.NamespaceID,
			WorkflowID:  req.WorkflowID,
		})
		if err != nil {
			if errors.Is(err, persistence.ErrNoRows) {
				return ErrStaleActivityToken
			}
			return fmt.Errorf("execution: current run: %w", err)
		}
		row, err := txn.Rows.LockExecution(ctx, Key{
			NamespaceID: req.NamespaceID,
			WorkflowID:  req.WorkflowID,
			RunID:       current.RunID,
		})
		if err != nil {
			if errors.Is(err, persistence.ErrNoRows) {
				return ErrStaleActivityToken
			}
			return fmt.Errorf("execution: lock execution: %w", err)
		}
		if row.State == StateClosed {
			return ErrStaleActivityToken
		}
		mutable, err := DecodeMutableState(row.MutableState)
		if err != nil {
			return err
		}
		act, open := mutable.Activities[req.ActivityID]
		if !open || act.Status != ActivityStatusRunning {
			return ErrStaleActivityToken
		}
		limits := settings.Defaults()
		if limits.CheckPayload(int64(len(req.Details))).Level == settings.LevelError {
			failure := ServerFailurePayload("HeartbeatExceedsLimit")
			if _, resolveErr := s.ResolveActivityFailure(ctx, &txn, &row, &mutable, act, req.ActivityID, jsontext.Value(failure), ServerErrorFailureType, ""); resolveErr != nil {
				return resolveErr
			}
			response = HeartbeatResponse{CancelRequested: true}
			return nil
		}
		response, err = s.ApplyHeartbeat(ctx, &txn, &row, &mutable, act, req.Details)
		return err
	})
	if err != nil {
		return HeartbeatResponse{}, fmt.Errorf("record heartbeat by id: %w", err)
	}
	return response, nil
}

// ApplyHeartbeat records one heartbeat in the caller's
// transaction: details and stamp into mutable state under the
// db_version CAS, heartbeat timer deleted and re-armed at the
// next count version (superseded rows no-op in the processor).
func (s *Service) ApplyHeartbeat(
	ctx context.Context,
	txn *Transaction,
	row *Execution,
	mutable *MutableState,
	act *ActivityState,
	details []byte,
) (HeartbeatResponse, error) {
	now := txn.Clock.Now()
	act.HeartbeatDetails = details
	act.LastHeartbeatAtNs = now.UnixNano()
	act.HeartbeatCount++
	key := Key{
		NamespaceID: row.NamespaceID,
		WorkflowID:  row.WorkflowID,
		RunID:       row.RunID,
	}
	if act.HeartbeatTimeoutNs > 0 {
		if err := txn.Timers.DeleteActivityTimerByKind(ctx, key, act.ScheduledEventID, TimerActivityHeartbeat); err != nil {
			return HeartbeatResponse{}, fmt.Errorf("execution: delete heartbeat timer: %w", err)
		}
		if err := txn.Timers.InsertTimer(ctx, &Timer{
			NamespaceID: row.NamespaceID,
			WorkflowID:  row.WorkflowID,
			RunID:       row.RunID,
			Kind:        TimerActivityHeartbeat,
			FireAt:      now.Add(time.Duration(act.HeartbeatTimeoutNs)),
			EventID:     &act.ScheduledEventID,
			Attempt:     &act.Attempt,
			Version:     act.HeartbeatCount,
			Payload:     act.TimerPayload(),
		}); err != nil {
			return HeartbeatResponse{}, fmt.Errorf("apply heartbeat: %w", err)
		}
	}
	encoded, err := mutable.Encode()
	if err != nil {
		return HeartbeatResponse{}, err
	}
	previousVersion := row.DBVersion
	row.DBVersion++
	row.MutableState = encoded
	if err := txn.Rows.UpdateExecution(ctx, &Write{
		Row:               row,
		ExpectedDBVersion: previousVersion,
	}); err != nil {
		return HeartbeatResponse{}, fmt.Errorf("apply heartbeat: %w", err)
	}
	return HeartbeatResponse{
		CancelRequested: act.CancelRequested,
		Paused:          act.Paused,
	}, nil
}
