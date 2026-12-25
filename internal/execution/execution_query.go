package execution

import (
	"context"
	"errors"
	"fmt"
	"uuid"

	"github.com/hambosto/chronos/internal/persistence"
	"github.com/hambosto/chronos/internal/settings"
)

// ErrInvalidQuery reports a malformed query request (empty
// query type; section 7.6).
var ErrInvalidQuery = errors.New("execution: invalid query request")

// ErrQueryBufferOverflow reports a second buffered query
// while one is already buffered (engine.maxBufferedQueries=1,
// section 7.6; ResourceExhausted at the wire boundary).
var ErrQueryBufferOverflow = errors.New("execution: query buffer overflow: engine.maxBufferedQueries exceeded")

// ErrQueryRejected reports a query rejected by condition
// (not_open / not_completed_cleanly in the wrapped message,
// section 7.6).
var ErrQueryRejected = errors.New("execution: query rejected")

// ErrQueryFailed reports a query whose handler failed on the
// worker (failure bytes in the wrapped message, section 7.6).
var ErrQueryFailed = errors.New("execution: query failed")

// ErrQueryNotFound reports a query completion for an unknown
// or already-answered query ID.
var ErrQueryNotFound = errors.New("execution: query not found")

// BufferedQueryState is the one server-buffered query held in
// mutable state until a worker claims a task carrying it
// (section 7.6; at most one per workflow).
type BufferedQueryState struct {
	QueryID  string `json:"query_id"`
	Type     string `json:"type"`
	Identity string `json:"identity"`
	Input    []byte `json:"input"`
}

// QueryRequest carries one client query (section 7.6).
// QueryID is minted at the edge (gateway) like run IDs.
type QueryRequest struct {
	WorkflowID string
	Type       string
	//exhaustruct:optional
	Identity    string
	QueryID     string
	Input       []byte
	NamespaceID uuid.UUID
	RunID       uuid.UUID
}

// QueryOutcome is the one-shot result delivered to a waiting
// QueryWorkflow caller (in-memory waiter, section 7.6).
type QueryOutcome struct {
	AnswerData     []byte
	AnswerMetadata map[string]string
	FailureData    []byte
}

// CompleteQueryRequest carries one worker query answer
// (section 7.6): exactly one of Answer/Failure is set.
type CompleteQueryRequest struct {
	Token          []byte
	QueryID        string
	Answer         []byte
	AnswerMetadata map[string]string
	Failure        []byte
}

// QueryWorkflow runs one query (section 7.6): it dispatches
// directly when the workflow completed a task and no task is
// pending or started (or the workflow is closed cleanly),
// otherwise it buffers the single allowed query until the
// next claimed task carries it. Queries never append query
// events and carry no principal.
func (s *Service) QueryWorkflow(ctx context.Context, req *QueryRequest) (QueryOutcome, error) {
	if ctx == nil {
		return QueryOutcome{}, persistence.ErrNilContext
	}
	if req.Type == "" || req.QueryID == "" {
		return QueryOutcome{}, ErrInvalidQuery
	}
	limits := settings.Defaults()
	for _, text := range []string{
		req.Type,
		req.WorkflowID,
	} {
		if verdict := limits.CheckIdentifier(len(text)); verdict.Level == settings.LevelError {
			return QueryOutcome{}, fmt.Errorf("execution: %s: %w", verdict.Cause, ErrLimitExceeded)
		}
	}
	if verdict := limits.CheckPayload(int64(len(req.Input))); verdict.Level == settings.LevelError {
		return QueryOutcome{}, fmt.Errorf("execution: %s: %w", verdict.Cause, ErrLimitExceeded)
	}
	waiter, err := s.RegisterQueryWaiter(req.QueryID)
	if err != nil {
		return QueryOutcome{}, err
	}
	defer s.UnregisterQueryWaiter(req.QueryID)
	var direct *QueryOutcome
	err = s.persistence.Transact(ctx, func(ctx context.Context, txn Transaction) error {
		row, err := s.SignalTarget(ctx, &txn, &SignalRequest{
			NamespaceID: req.NamespaceID,
			WorkflowID:  req.WorkflowID,
			RunID:       req.RunID,
		})
		if err != nil {
			return err
		}
		mutable, err := DecodeMutableState(row.MutableState)
		if err != nil {
			return err
		}
		if req.Type == "__chronos_metadata" {
			answer := row.UserMetadata
			if len(answer) == 0 {
				answer = []byte(`{}`)
			}
			direct = &QueryOutcome{AnswerData: answer}
			return nil
		}
		if mutable.BufferedQuery != nil {
			return ErrQueryBufferOverflow
		}
		now := txn.Clock.Now()
		buffered := &BufferedQueryState{
			QueryID:  req.QueryID,
			Type:     req.Type,
			Input:    req.Input,
			Identity: req.Identity,
		}
		if row.State != StateRunning {
			if req.Type == "__stack_trace" {
				return fmt.Errorf("execution: query rejected: not_open: %w", ErrQueryRejected)
			}
			if !mutable.HasCompletedTask || !mutable.CompletedCleanly {
				return fmt.Errorf("execution: query rejected: not_completed_cleanly: %w", ErrQueryRejected)
			}
			// Closed clean workflow: speculative delivery
			// through a phantom queue row (no lifecycle
			// events append, section 7.6).
			mutable.BufferedQuery = buffered
			if err := txn.WorkflowTasks.InsertQueueTask(ctx, &QueueTask{
				NamespaceID:      row.NamespaceID,
				Queue:            row.TaskQueue,
				Kind:             KindWorkflow,
				WorkflowID:       row.WorkflowID,
				RunID:            row.RunID,
				ScheduledEventID: row.NextEventID,
				Attempt:          1,
				Priority:         DefaultTaskPriority,
				FairnessWeight:   1,
				Vtime:            0,
				VisibleAt:        now,
			}); err != nil {
				return fmt.Errorf("query workflow: %w", err)
			}
			if err := txn.Observer.RecordQueueEvent(ctx, &QueueEvent{
				NamespaceID: row.NamespaceID,
				Queue:       row.TaskQueue,
				Kind:        KindWorkflow,
				Event:       QueueEventAdd,
				At:          now,
			}); err != nil {
				return fmt.Errorf("query workflow: %w", err)
			}
			if err := s.PersistQueryBuffer(ctx, &txn, &row, &mutable); err != nil {
				return err
			}
			return txn.History.NotifyTasks(ctx, row.TaskQueue)
		}
		if mutable.FailedAttempt >= MaxFailedAttempts {
			return fmt.Errorf("execution: query rejected: not_completed_cleanly: %w", ErrQueryRejected)
		}
		mutable.BufferedQuery = buffered
		pending := mutable.PendingScheduledID()
		started := mutable.WorkflowTask != nil
		directDispatch := mutable.HasCompletedTask && pending == 0 && !started
		var scheduledEvent *persistence.Event
		if directDispatch {
			event := persistence.Event{
				NamespaceID: row.NamespaceID,
				WorkflowID:  row.WorkflowID,
				RunID:       row.RunID,
				EventID:     row.NextEventID,
				Type:        EventWorkflowTaskScheduled,
				Timestamp:   now,
				Data:        []byte(`{}`),
			}
			scheduledEvent = &event
			mutable.AppendEventRef(row.NextEventID, EventWorkflowTaskScheduled)
			if err := txn.WorkflowTasks.InsertQueueTask(ctx, &QueueTask{
				NamespaceID:      row.NamespaceID,
				Queue:            row.TaskQueue,
				Kind:             KindWorkflow,
				WorkflowID:       row.WorkflowID,
				RunID:            row.RunID,
				ScheduledEventID: row.NextEventID,
				Attempt:          1,
				Priority:         DefaultTaskPriority,
				FairnessWeight:   1,
				Vtime:            0,
				VisibleAt:        now,
			}); err != nil {
				return fmt.Errorf("query workflow: %w", err)
			}
			if err := txn.Observer.RecordQueueEvent(ctx, &QueueEvent{
				NamespaceID: row.NamespaceID,
				Queue:       row.TaskQueue,
				Kind:        KindWorkflow,
				Event:       QueueEventAdd,
				At:          now,
			}); err != nil {
				return fmt.Errorf("query workflow: %w", err)
			}
		}
		if scheduledEvent != nil {
			if err := txn.History.AppendEvents(ctx, []persistence.Event{*scheduledEvent}); err != nil {
				return fmt.Errorf("query workflow: %w", err)
			}
			row.NextEventID++
			row.HistoryLength++
			row.HistoryBytes += 2
		}
		if err := s.PersistQueryBuffer(ctx, &txn, &row, &mutable); err != nil {
			return err
		}
		if scheduledEvent != nil {
			if err := s.SyncCatalog(ctx, txn.Catalog, CatalogKey{
				NamespaceID: row.NamespaceID,
				RunID:       row.RunID,
			}, row.HistoryLength, row.HistoryBytes, "", nil); err != nil {
				return err
			}
			return txn.History.NotifyTasks(ctx, row.TaskQueue)
		}
		return nil
	})
	if err != nil {
		return QueryOutcome{}, fmt.Errorf("query workflow: %w", err)
	}
	if direct != nil {
		return *direct, nil
	}
	select {
	case outcome := <-waiter:
		if len(outcome.FailureData) > 0 {
			return QueryOutcome{}, fmt.Errorf("execution: query failed: %s: %w", outcome.FailureData, ErrQueryFailed)
		}
		return outcome, nil
	case <-ctx.Done():
		// Caller gave up: drop the buffered query so a
		// later query is not stuck behind it. Cleanup is
		// best-effort; the caller sees its own ctx error.
		if cleanupErr := s.persistence.Transact(context.WithoutCancel(ctx), func(ctx context.Context, txn Transaction) error {
			row, err := s.SignalTarget(ctx, &txn, &SignalRequest{
				NamespaceID: req.NamespaceID,
				WorkflowID:  req.WorkflowID,
				RunID:       req.RunID,
			})
			if err != nil {
				return err
			}
			mutable, err := DecodeMutableState(row.MutableState)
			if err != nil {
				return err
			}
			if mutable.BufferedQuery == nil || mutable.BufferedQuery.QueryID != req.QueryID {
				return nil
			}
			mutable.BufferedQuery = nil
			return s.PersistQueryBuffer(ctx, &txn, &row, &mutable)
		}); cleanupErr != nil {
			return QueryOutcome{}, fmt.Errorf("query workflow: %w", ctx.Err())
		}
		return QueryOutcome{}, fmt.Errorf("query workflow: %w", ctx.Err())
	}
}

// CompleteQueryTask records one worker query answer and wakes
// the waiting caller (section 7.6). It writes no history
// event and attributes no principal.
func (s *Service) CompleteQueryTask(ctx context.Context, req *CompleteQueryRequest) error {
	if ctx == nil {
		return persistence.ErrNilContext
	}
	decoded, err := DecodeWorkflowTaskToken(req.Token)
	if err != nil {
		return err
	}
	err = s.persistence.Transact(ctx, func(ctx context.Context, txn Transaction) error {
		row, err := txn.Rows.LockExecution(ctx, Key{
			NamespaceID: decoded.NamespaceID,
			WorkflowID:  decoded.WorkflowID,
			RunID:       decoded.RunID,
		})
		if err != nil {
			if errors.Is(err, persistence.ErrNoRows) {
				return ErrQueryNotFound
			}
			return fmt.Errorf("execution: lock execution: %w", err)
		}
		mutable, err := DecodeMutableState(row.MutableState)
		if err != nil {
			return err
		}
		if mutable.BufferedQuery == nil || mutable.BufferedQuery.QueryID != req.QueryID {
			return ErrQueryNotFound
		}
		mutable.BufferedQuery = nil
		return s.PersistQueryBuffer(ctx, &txn, &row, &mutable)
	})
	if err != nil {
		return fmt.Errorf("complete query task: %w", err)
	}
	s.WakeQuery(req.QueryID, QueryOutcome{
		AnswerData:     req.Answer,
		AnswerMetadata: req.AnswerMetadata,
		FailureData:    req.Failure,
	})
	return nil
}

// RegisterQueryWaiter installs the one-shot waiter for a
// query ID (duplicate IDs are invalid).
func (s *Service) RegisterQueryWaiter(queryID string) (chan QueryOutcome, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.queryWaiters == nil {
		s.queryWaiters = map[string]chan QueryOutcome{}
	}
	if _, exists := s.queryWaiters[queryID]; exists {
		return nil, ErrInvalidQuery
	}
	waiter := make(chan QueryOutcome, 1)
	s.queryWaiters[queryID] = waiter
	return waiter, nil
}

// UnregisterQueryWaiter drops a query waiter.
func (s *Service) UnregisterQueryWaiter(queryID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.queryWaiters, queryID)
}

// WakeQuery delivers one outcome to the registered waiter.
func (s *Service) WakeQuery(queryID string, outcome QueryOutcome) {
	s.mu.Lock()
	waiter, exists := s.queryWaiters[queryID]
	delete(s.queryWaiters, queryID)
	s.mu.Unlock()
	if !exists {
		return
	}
	select {
	case waiter <- outcome:
	default:
	}
}

// PersistQueryBuffer CAS-writes mutable state after a query
// buffer mutation inside the caller's transaction, tracking
// the in-flight task's db_version like buffered events do.
func (s *Service) PersistQueryBuffer(ctx context.Context, txn *Transaction, row *Execution, mutable *MutableState) error {
	previousVersion := row.DBVersion
	row.DBVersion++
	if mutable.WorkflowTask != nil {
		mutable.WorkflowTask.DBVersion = row.DBVersion
	}
	encoded, err := mutable.Encode()
	if err != nil {
		return err
	}
	row.MutableState = encoded
	if err := txn.Rows.UpdateExecution(ctx, &Write{
		Row:               row,
		ExpectedDBVersion: previousVersion,
	}); err != nil {
		return fmt.Errorf("persist query buffer: %w", err)
	}
	return nil
}
