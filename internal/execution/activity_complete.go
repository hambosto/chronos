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

// CompleteActivity records ActivityCompleted for the token's
// attempt and delivers it (buffered behind an outstanding
// workflow task, or appended with a fresh workflow task).
func (s *Service) CompleteActivity(ctx context.Context, req ActivityCompleteRequest) error {
	if ctx == nil {
		return persistence.ErrNilContext
	}
	limits := settings.Defaults()
	if verdict := limits.CheckPayload(int64(len(req.Result))); verdict.Level == settings.LevelError {
		return fmt.Errorf("execution: %s: %w", verdict.Cause, ErrLimitExceeded)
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
	nextID := row.NextEventID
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
			EventID:     nextID,
			Type:        EventActivityStarted,
			Timestamp:   now,
			Data:        startedData,
		})
		act.StartedEventID = nextID
		nextID++
	}
	terminalData, err := act.TerminalData(terminalType, payload, failureType, retryState)
	if err != nil {
		return err
	}
	events = append(events, Event{
		NamespaceID: row.NamespaceID,
		WorkflowID:  row.WorkflowID,
		RunID:       row.RunID,
		EventID:     nextID,
		Type:        terminalType,
		Timestamp:   now,
		Data:        terminalData,
	})
	nextID++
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
	previousVersion := row.DBVersion
	row.DBVersion++
	if mutable.WorkflowTask != nil {
		for i := range events {
			mutable.BufferedEvents = append(mutable.BufferedEvents, BufferedEvent{
				Type: events[i].Type,
				Data: events[i].Data,
			})
		}
		mutable.WorkflowTask.DBVersion = row.DBVersion
		encoded, err := mutable.Encode()
		if err != nil {
			return err
		}
		row.MutableState = encoded
		if err := txn.Rows.UpdateExecution(ctx, &Write{
			Row:               row,
			ExpectedDBVersion: previousVersion,
		}); err != nil {
			return fmt.Errorf("append activity terminal: %w", err)
		}
		return nil
	}
	if err := txn.History.AppendEvents(ctx, events); err != nil {
		return fmt.Errorf("append activity terminal: %w", err)
	}
	for i := range events {
		mutable.AppendEventRef(events[i].EventID, events[i].Type)
		row.HistoryLength++
		row.HistoryBytes += int64(len(events[i].Data))
	}
	workflowScheduledID := nextID
	if err := txn.History.AppendEvents(ctx, []Event{{
		NamespaceID: row.NamespaceID,
		WorkflowID:  row.WorkflowID,
		RunID:       row.RunID,
		EventID:     workflowScheduledID,
		Type:        EventWorkflowTaskScheduled,
		Timestamp:   now,
		Data:        []byte("{}"),
	}}); err != nil {
		return fmt.Errorf("append activity terminal: %w", err)
	}
	mutable.AppendEventRef(workflowScheduledID, EventWorkflowTaskScheduled)
	row.HistoryLength++
	row.HistoryBytes += 2
	nextID++
	if err := txn.WorkflowTasks.InsertQueueTask(ctx, &QueueTask{
		NamespaceID:      row.NamespaceID,
		Queue:            row.TaskQueue,
		Kind:             KindWorkflow,
		WorkflowID:       row.WorkflowID,
		RunID:            row.RunID,
		ScheduledEventID: workflowScheduledID,
		Attempt:          1,
		Priority:         DefaultTaskPriority,
		FairnessWeight:   1,
		Vtime:            0,
		VisibleAt:        now,
	}); err != nil {
		return fmt.Errorf("append activity terminal: %w", err)
	}
	if err := txn.Observer.RecordQueueEvent(ctx, &QueueEvent{
		NamespaceID: row.NamespaceID,
		Queue:       row.TaskQueue,
		Kind:        KindWorkflow,
		Event:       QueueEventAdd,
		At:          now,
	}); err != nil {
		return fmt.Errorf("append activity terminal: %w", err)
	}
	encoded, err := mutable.Encode()
	if err != nil {
		return err
	}
	row.NextEventID = nextID
	row.MutableState = encoded
	if err := txn.Rows.UpdateExecution(ctx, &Write{
		Row:               row,
		ExpectedDBVersion: previousVersion,
	}); err != nil {
		return fmt.Errorf("append activity terminal: %w", err)
	}
	if err := s.SyncCatalog(ctx, txn.Catalog, CatalogKey{
		NamespaceID: row.NamespaceID,
		RunID:       row.RunID,
	}, row.HistoryLength, row.HistoryBytes, "", nil); err != nil {
		return err
	}
	if err := txn.History.NotifyTasks(ctx, row.TaskQueue); err != nil {
		return fmt.Errorf("execution: notify tasks: %w", err)
	}
	return nil
}
