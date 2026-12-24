package execution

import (
	"context"
	"errors"
	"fmt"
	"time"
	"uuid"

	"github.com/hambosto/chronos/internal/persistence"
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

// RecordHeartbeat stores heartbeat details for the token's
// running attempt, extends the heartbeat timer, and returns
// the cancel/paused flags (section 7.4, A03).
func (s *Service) RecordHeartbeat(ctx context.Context, in HeartbeatRequest) (HeartbeatResponse, error) {
	if ctx == nil {
		return HeartbeatResponse{}, persistence.ErrNilContext
	}
	decoded, err := DecodeActivityTaskToken(in.Token)
	if err != nil {
		return HeartbeatResponse{}, err
	}
	var response HeartbeatResponse
	err = s.persistence.Transact(ctx, func(ctx context.Context, tx Tx) error {
		row, act, mutable, _, lockErr := s.LockedActivity(ctx, tx, decoded)
		if lockErr != nil {
			return lockErr
		}
		response, lockErr = s.ApplyHeartbeat(ctx, tx, row, mutable, act, in.Details)
		return lockErr
	})
	if err != nil {
		return HeartbeatResponse{}, err
	}
	return response, nil
}

// RecordHeartbeatByID stores heartbeat details for the open
// activity addressed by workflow/activity ID in the current
// run (section 7.4 async surface beyond the task token).
func (s *Service) RecordHeartbeatByID(ctx context.Context, in HeartbeatByIDRequest) (HeartbeatResponse, error) {
	if ctx == nil {
		return HeartbeatResponse{}, persistence.ErrNilContext
	}
	var response HeartbeatResponse
	err := s.persistence.Transact(ctx, func(ctx context.Context, tx Tx) error {
		current, err := tx.CurrentRun(ctx, CurrentKey{
			NamespaceID: in.NamespaceID, WorkflowID: in.WorkflowID,
		})
		if err != nil {
			if errors.Is(err, persistence.ErrNoRows) {
				return ErrStaleActivityToken
			}
			return fmt.Errorf("execution: current run: %w", err)
		}
		row, err := tx.LockExecution(ctx, Key{
			NamespaceID: in.NamespaceID, WorkflowID: in.WorkflowID, RunID: current.RunID,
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
		act, open := mutable.Activities[in.ActivityID]
		if !open || act.Status != ActivityStatusRunning {
			return ErrStaleActivityToken
		}
		response, err = s.ApplyHeartbeat(ctx, tx, row, mutable, act, in.Details)
		return err
	})
	if err != nil {
		return HeartbeatResponse{}, err
	}
	return response, nil
}

// ApplyHeartbeat records one heartbeat in the caller's
// transaction: details and stamp into mutable state under the
// db_version CAS, heartbeat timer deleted and re-armed at the
// next count version (superseded rows no-op in the processor).
func (s *Service) ApplyHeartbeat(
	ctx context.Context,
	tx Tx,
	row Execution,
	mutable MutableState,
	act *ActivityState,
	details []byte,
) (HeartbeatResponse, error) {
	now := tx.Now()
	act.HeartbeatDetails = details
	act.LastHeartbeatAtNs = now.UnixNano()
	act.HeartbeatCount++
	key := Key{
		NamespaceID: row.NamespaceID, WorkflowID: row.WorkflowID, RunID: row.RunID,
	}
	if act.HeartbeatTimeoutNs > 0 {
		if err := tx.DeleteActivityTimerByKind(ctx, key, act.ScheduledEventID, TimerActivityHeartbeat); err != nil {
			return HeartbeatResponse{}, fmt.Errorf("execution: delete heartbeat timer: %w", err)
		}
		if err := tx.InsertTimer(ctx, Timer{
			NamespaceID: row.NamespaceID, WorkflowID: row.WorkflowID, RunID: row.RunID,
			Kind:    TimerActivityHeartbeat,
			FireAt:  now.Add(time.Duration(act.HeartbeatTimeoutNs)),
			EventID: &act.ScheduledEventID, Attempt: &act.Attempt, Version: act.HeartbeatCount,
			Payload: act.TimerPayload(),
		}); err != nil {
			return HeartbeatResponse{}, err
		}
	}
	encoded, err := mutable.Encode()
	if err != nil {
		return HeartbeatResponse{}, err
	}
	previousVersion := row.DBVersion
	row.DBVersion++
	row.MutableState = encoded
	if err := tx.UpdateExecution(ctx, Write{Row: row, ExpectedDBVersion: previousVersion}); err != nil {
		return HeartbeatResponse{}, err
	}
	return HeartbeatResponse{
		CancelRequested: act.CancelRequested,
		Paused:          act.Paused,
	}, nil
}
