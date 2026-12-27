package execution

import (
	"cmp"
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"

	"github.com/hambosto/chronos/internal/persistence"
	"github.com/hambosto/chronos/internal/settings"
)

// ActivityCompleteRequest carries one activity completion by
// task token (I6; first terminal outcome wins, DECISIONS §69).
type ActivityCompleteRequest struct {
	Token  []byte
	Result []byte
}

// ActivityFailRequest carries one activity failure by task
// token: the failure payload plus an optional explicit type
// (the payload's own type wins when the field is empty).
type ActivityFailRequest struct {
	FailureType string
	Token       []byte
	Failure     []byte
}

// ServerFailurePayload builds one recorded server-failure
// payload (upstream failure.NewServerFailure(reason, nonRetryable)):
// reason names the conversion (CompleteResultExceedsLimit /
// FailureExceedsLimit / HeartbeatExceedsLimit). The failure
// type for retry classification is "ServerError".
func ServerFailurePayload(reason string) []byte {
	return []byte(fmt.Sprintf(`{"type":"ServerError","message":%q,"non_retryable":true}`, reason))
}

// CompleteActivity records ActivityCompleted for the token's
// attempt and delivers it (buffered behind an outstanding
// workflow task, or appended with a fresh workflow task).
// An oversize result converts to a server-failure activity
// failure and the call still succeeds (upstream
// CompleteResultExceedsLimit conversion,
// workflow_handler.go:1742-1766).
func (s *Service) CompleteActivity(ctx context.Context, req ActivityCompleteRequest) error {
	if ctx == nil {
		return persistence.ErrNilContext
	}
	decoded, err := DecodeActivityTaskToken(req.Token)
	if err != nil {
		return err
	}
	limits := settings.Defaults()
	oversize := limits.CheckPayload(int64(len(req.Result))).Level == settings.LevelError
	if err := s.persistence.Transact(ctx, func(ctx context.Context, txn Transaction) error {
		row, act, mutable, key, err := s.LockedActivity(ctx, txn.Rows, decoded)
		if err != nil {
			return err
		}
		if oversize {
			failure := ServerFailurePayload("CompleteResultExceedsLimit")
			_, resolveErr := s.ResolveActivityFailure(ctx, &txn, &row, &mutable, act, key, jsontext.Value(failure), ServerErrorFailureType, "")
			return resolveErr
		}
		result := req.Result
		if len(result) == 0 {
			result = []byte("null")
		}
		return s.AppendActivityTerminal(ctx, &txn, &row, &mutable, act, key, EventActivityCompleted, jsontext.Value(result), "", "")
	}); err != nil {
		return fmt.Errorf("complete activity: %w", err)
	}
	return nil
}

// FailActivity resolves one activity failure through the
// retry policy (A01): retryable failures requeue silently,
// terminal failures append the final event.
func (s *Service) FailActivity(ctx context.Context, req ActivityFailRequest) error {
	if ctx == nil {
		return persistence.ErrNilContext
	}
	decoded, err := DecodeActivityTaskToken(req.Token)
	if err != nil {
		return err
	}
	if err := s.persistence.Transact(ctx, func(ctx context.Context, txn Transaction) error {
		row, act, mutable, key, err := s.LockedActivity(ctx, txn.Rows, decoded)
		if err != nil {
			return err
		}
		failureType := req.FailureType
		if failureType == "" && len(req.Failure) > 0 {
			var attrs struct {
				Type string `json:"type"`
			}
			if jsonErr := json.Unmarshal(req.Failure, &attrs); jsonErr == nil {
				failureType = attrs.Type
			}
		}
		failureType = cmp.Or(failureType, "ApplicationError")
		failure := req.Failure
		if len(failure) == 0 {
			failure = []byte("null")
		}
		// Oversize failure truncates to a server failure with
		// the original as cause (upstream FailureExceedsLimit,
		// workflow_handler.go:1977-1983); the call succeeds.
		limits := settings.Defaults()
		if limits.CheckPayload(int64(len(failure))).Level == settings.LevelError {
			failure = ServerFailurePayload("FailureExceedsLimit")
			failureType = ServerErrorFailureType
		}
		_, resolveErr := s.ResolveActivityFailure(ctx, &txn, &row, &mutable, act, key, jsontext.Value(failure), failureType, "")
		return resolveErr
	}); err != nil {
		return fmt.Errorf("fail activity: %w", err)
	}
	return nil
}

// LockedActivity locks the execution for one activity token and
// validates attempt + running status (I6). Any mismatch —
// unknown activity, superseded attempt, already-terminal — is
// ErrStaleActivityToken; a closed workflow rejects late
// completions the same way (§69 first-terminal-wins).
func (s *Service) LockedActivity(ctx context.Context, txn RowStore, decoded ActivityTaskToken) (Execution, *ActivityState, MutableState, string, error) {
	row, err := txn.LockExecution(ctx, Key{
		NamespaceID: decoded.NamespaceID,
		WorkflowID:  decoded.WorkflowID,
		RunID:       decoded.RunID,
	})
	if err != nil {
		if errors.Is(err, persistence.ErrNoRows) {
			return Execution{}, nil, MutableState{}, "", ErrStaleActivityToken
		}
		return Execution{}, nil, MutableState{}, "", fmt.Errorf("execution: lock execution: %w", err)
	}
	if row.State == StateClosed {
		return Execution{}, nil, MutableState{}, "", ErrStaleActivityToken
	}
	mutable, err := DecodeMutableState(row.MutableState)
	if err != nil {
		return Execution{}, nil, MutableState{}, "", err
	}
	act, key, found := mutable.ActivityByScheduled(decoded.ScheduledEventID)
	if !found || act.Attempt != decoded.Attempt || act.Status != ActivityStatusRunning {
		return Execution{}, nil, MutableState{}, "", ErrStaleActivityToken
	}
	return row, act, mutable, key, nil
}

// AppendActivityTerminal closes one open activity in the
// caller's transaction: it records the deferred ActivityStarted
// (retry-policy presence) plus the terminal event, removes the
// activity and its lease row, and delivers the events —
// buffered behind an outstanding workflow task (§7.2.5) or
// appended directly followed by a fresh workflow task. The
// caller holds the execution lock and validated the outcome.
func (s *Service) AppendActivityTerminal(
	ctx context.Context,
	txn *Transaction,
	row *Execution,
	mutable *MutableState,
	act *ActivityState,
	key string,
	terminalType string,
	payload jsontext.Value,
	failureType string,
	retryState string,
) error {
	now := txn.Clock.Now()
	var events []Event
	if act.HasRetryPolicy() && act.StartedEventID == 0 {
		startedData, err := json.Marshal(map[string]any{
			ScheduledEventIDKey: act.ScheduledEventID,
			IdentityKey:         act.Identity,
			AttemptKey:          act.Attempt,
			LastFailureKey:      act.LastFailure,
		}, json.Deterministic(true))
		if err != nil {
			return fmt.Errorf("execution: started data: %w", err)
		}
		events = append(events, Event{
			NamespaceID: row.NamespaceID,
			WorkflowID:  row.WorkflowID,
			RunID:       row.RunID,
			Type:        EventActivityStarted,
			Timestamp:   now,
			Data:        startedData,
		})
		// First delivered event: DeliverEvents stamps it at
		// row.NextEventID.
		act.StartedEventID = row.NextEventID
	}
	terminalData, err := act.TerminalData(terminalType, payload, failureType, retryState)
	if err != nil {
		return err
	}
	events = append(events, Event{
		NamespaceID: row.NamespaceID,
		WorkflowID:  row.WorkflowID,
		RunID:       row.RunID,
		Type:        terminalType,
		Timestamp:   now,
		Data:        terminalData,
	})
	delete(mutable.Activities, key)
	if err := txn.ActivityTasks.DeleteActivityQueueTaskByScheduled(ctx, Key{
		NamespaceID: row.NamespaceID,
		WorkflowID:  row.WorkflowID,
		RunID:       row.RunID,
	}, act.ScheduledEventID); err != nil {
		return fmt.Errorf("execution: delete activity queue row: %w", err)
	}
	if err := txn.Timers.DeleteActivityTimers(ctx, Key{
		NamespaceID: row.NamespaceID,
		WorkflowID:  row.WorkflowID,
		RunID:       row.RunID,
	}, act.ScheduledEventID); err != nil {
		return fmt.Errorf("execution: delete activity timers: %w", err)
	}
	return s.DeliverEvents(ctx, txn, row, mutable, events)
}
