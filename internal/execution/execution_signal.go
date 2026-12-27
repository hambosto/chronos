package execution

import (
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"slices"
	"uuid"

	"github.com/hambosto/chronos/internal/persistence"
	"github.com/hambosto/chronos/internal/settings"
)

// ErrBusyWorkflow reports a signal arriving while a closing
// workflow task is being retried after UnhandledCommand
// (section 7.2.6/7.6; ResourceExhausted at the wire boundary).
var ErrBusyWorkflow = errors.New("execution: busy workflow")

// ErrInvalidSignal reports a malformed signal request (empty
// signal name; section 7.6).
var ErrInvalidSignal = errors.New("execution: invalid signal request")

// SignalRequest carries one client signal (section 7.6). RunID
// zero resolves the current run. RequestID is the transport
// dedupe key: retries with the same ID append nothing; there
// is no application-key dedupe.
type SignalRequest struct {
	//exhaustruct:optional
	Headers    map[string]string
	WorkflowID string
	//exhaustruct:optional
	Name string
	//exhaustruct:optional
	Identity string
	//exhaustruct:optional
	RequestID string
	//exhaustruct:optional
	Input       []byte
	NamespaceID uuid.UUID
	//exhaustruct:optional
	RunID uuid.UUID
	//exhaustruct:optional
	SkipGenerateWorkflowTask bool
}

// SignalOrStartRequest carries one atomic signal-or-start
// (section 7.6): Start runs when no usable current run exists,
// then the signal appends in the same transaction.
type SignalOrStartRequest struct {
	Signal SignalRequest
	Start  StartRequest
}

// SignalWorkflow appends one signal to the current (or named)
// run in one transaction (section 7.6): buffered while a
// workflow task is started, appended directly otherwise, and
// scheduling a workflow task unless one is already pending or
// skip_generate_workflow_task is set.
func (s *Service) SignalWorkflow(ctx context.Context, req *SignalRequest) error {
	if ctx == nil {
		return persistence.ErrNilContext
	}
	if err := s.ValidateSignal(req); err != nil {
		return err
	}
	if err := s.persistence.Transact(ctx, func(ctx context.Context, txn Transaction) error {
		row, err := s.SignalTarget(ctx, &txn, req)
		if err != nil {
			return err
		}
		_, err = s.SignalInTransaction(ctx, &txn, &row, req)
		return err
	}); err != nil {
		return fmt.Errorf("signal workflow: %w", err)
	}
	return nil
}

// SignalOrStartWorkflow signals the current run when one is
// usable, else starts a new run and signals it — atomically in
// one transaction (section 7.6; DECISIONS section 73(3)). The
// start conflict policy decides reuse of a running execution
// (use_existing signals it; fail rejects; terminate replaces).
func (s *Service) SignalOrStartWorkflow(ctx context.Context, req *SignalOrStartRequest) (StartOutcome, error) {
	if ctx == nil {
		return StartOutcome{}, persistence.ErrNilContext
	}
	if err := s.ValidateSignal(&req.Signal); err != nil {
		return StartOutcome{}, err
	}
	if req.Start.RunID == (uuid.UUID{}) {
		return StartOutcome{}, ErrRunIDRequired
	}
	var result StartOutcome
	err := s.persistence.Transact(ctx, func(ctx context.Context, txn Transaction) error {
		outcome, err := s.StartInTransaction(ctx, &txn, &req.Start)
		if err != nil {
			return err
		}
		result = outcome
		row, err := txn.Rows.LockExecution(ctx, Key{
			NamespaceID: req.Signal.NamespaceID,
			WorkflowID:  req.Signal.WorkflowID,
			RunID:       outcome.RunID,
		})
		if err != nil {
			if errors.Is(err, persistence.ErrNoRows) {
				return ErrExecutionNotFound
			}
			return fmt.Errorf("execution: lock signal target: %w", err)
		}
		_, err = s.SignalInTransaction(ctx, &txn, &row, &req.Signal)
		return err
	})
	if err != nil {
		return StartOutcome{}, fmt.Errorf("signal or start workflow: %w", err)
	}
	return result, nil
}

// ValidateSignal checks one signal request's name and payload
// limits (section 7.6; Appendix A identifier/payload limits).
func (s *Service) ValidateSignal(req *SignalRequest) error {
	if req.Name == "" {
		return ErrInvalidSignal
	}
	limits := settings.Defaults()
	for _, text := range []string{
		req.Name,
		req.WorkflowID,
		req.RequestID,
	} {
		if verdict := limits.CheckIdentifier(len(text)); verdict.Level == settings.LevelError {
			return fmt.Errorf("execution: %s: %w", verdict.Cause, ErrLimitExceeded)
		}
	}
	if verdict := limits.CheckPayload(int64(len(req.Input))); verdict.Level == settings.LevelError {
		return fmt.Errorf("execution: %s: %w", verdict.Cause, ErrLimitExceeded)
	}
	return nil
}

// SignalTarget resolves and locks the execution a signal
// addresses inside the caller's transaction: the named run, or
// the current pointer's run when RunID is zero.
func (s *Service) SignalTarget(ctx context.Context, txn *Transaction, req *SignalRequest) (Execution, error) {
	var runID uuid.UUID
	if req.RunID != (uuid.UUID{}) {
		runID = req.RunID
	} else {
		current, err := txn.Current.LockCurrent(ctx, CurrentKey{
			NamespaceID: req.NamespaceID,
			WorkflowID:  req.WorkflowID,
		})
		if err != nil {
			if errors.Is(err, persistence.ErrNoRows) {
				return Execution{}, ErrExecutionNotFound
			}
			return Execution{}, fmt.Errorf("execution: lock current: %w", err)
		}
		runID = current.RunID
	}
	row, err := txn.Rows.LockExecution(ctx, Key{
		NamespaceID: req.NamespaceID,
		WorkflowID:  req.WorkflowID,
		RunID:       runID,
	})
	if err != nil {
		if errors.Is(err, persistence.ErrNoRows) {
			return Execution{}, ErrExecutionNotFound
		}
		return Execution{}, fmt.Errorf("execution: lock execution: %w", err)
	}
	return row, nil
}

// SignalInTransaction appends or buffers one signal for an already
// locked execution inside the caller's transaction (section
// 7.6/7.2.5). Transport retries (same RequestID) append
// nothing. A signal buffered during the closing-retry task is
// rejected BusyWorkflow. The execution must be locked by the
// caller; the returned row carries the updated state.
func (s *Service) SignalInTransaction(ctx context.Context, txn *Transaction, row *Execution, req *SignalRequest) (Execution, error) {
	if row.State != StateRunning {
		return *row, ErrExecutionClosed
	}
	mutable, err := DecodeMutableState(row.MutableState)
	if err != nil {
		return *row, err
	}
	if req.RequestID != "" && s.SignalDeduped(&mutable, req.RequestID) {
		return *row, nil
	}
	// Received-signal cap (§7.9): beyond 10,000 signals the
	// NEW signal is rejected (invalid-argument at the wire);
	// the execution continues — neither terminates.
	if int64(len(mutable.Signals)) >= settings.Defaults().MaxSignalsReceived {
		return *row, fmt.Errorf("execution: %s: %w", "SignalCountLimitExceeded", ErrSignalLimit)
	}
	if mutable.ClosingRetry {
		return *row, ErrBusyWorkflow
	}
	input := req.Input
	if len(input) == 0 {
		input = []byte("null")
	}
	data, err := json.Marshal(struct {
		Headers                  map[string]string `json:"headers"`
		Name                     string            `json:"name"`
		Identity                 string            `json:"identity"`
		RequestID                string            `json:"request_id"`
		Input                    jsontext.Value    `json:"input"`
		SkipGenerateWorkflowTask bool              `json:"skip_generate_workflow_task"`
	}{
		Name:                     req.Name,
		Input:                    jsontext.Value(input),
		Identity:                 req.Identity,
		RequestID:                req.RequestID,
		Headers:                  req.Headers,
		SkipGenerateWorkflowTask: req.SkipGenerateWorkflowTask,
	}, json.Deterministic(true))
	if err != nil {
		return *row, fmt.Errorf("execution: signal data: %w", err)
	}
	now := txn.Clock.Now()
	if mutable.WorkflowTask != nil {
		// Task started: buffer in arrival order (section
		// 7.2.5); completion flushes after
		// WorkflowTaskCompleted (or fails UnhandledCommand
		// when the task was closing).
		mutable.BufferedEvents = append(mutable.BufferedEvents, BufferedEvent{
			Type: EventExecutionSignaled,
			Data: data,
		})
		previousVersion := row.DBVersion
		row.DBVersion++
		mutable.WorkflowTask.DBVersion = row.DBVersion
		encoded, err := mutable.Encode()
		if err != nil {
			return *row, err
		}
		row.MutableState = encoded
		if err := txn.Rows.UpdateExecution(ctx, &Write{
			Row:               row,
			ExpectedDBVersion: previousVersion,
		}); err != nil {
			return *row, fmt.Errorf("signal in tx: %w", err)
		}
		return *row, nil
	}
	// No started task: append directly. A scheduled-not-started
	// task already covers delivery; otherwise schedule one
	// unless the caller asked to skip generation.
	batch := []Event{{
		NamespaceID: row.NamespaceID,
		WorkflowID:  row.WorkflowID,
		RunID:       row.RunID,
		EventID:     row.NextEventID,
		Type:        EventExecutionSignaled,
		Timestamp:   now,
		Data:        data,
	}}
	nextID := row.NextEventID + 1
	historyLen := row.HistoryLength + 1
	historyBytes := row.HistoryBytes + int64(len(data))
	mutable.Signals = append(mutable.Signals, req.Name)
	if req.RequestID != "" {
		mutable.SignalRequestIDs = append(mutable.SignalRequestIDs, req.RequestID)
	}
	mutable.AppendEventRef(row.NextEventID, EventExecutionSignaled)
	scheduled := false
	if !req.SkipGenerateWorkflowTask && mutable.PendingScheduledID() == 0 {
		batch = append(batch, Event{
			NamespaceID: row.NamespaceID,
			WorkflowID:  row.WorkflowID,
			RunID:       row.RunID,
			EventID:     nextID,
			Type:        EventWorkflowTaskScheduled,
			Timestamp:   now,
			Data:        []byte(`{}`),
		})
		if err := txn.WorkflowTasks.InsertQueueTask(ctx, &QueueTask{
			NamespaceID:      row.NamespaceID,
			Queue:            row.TaskQueue,
			Kind:             KindWorkflow,
			WorkflowID:       row.WorkflowID,
			RunID:            row.RunID,
			ScheduledEventID: nextID,
			Attempt:          1,
			Priority:         DefaultTaskPriority,
			FairnessWeight:   1,
			Vtime:            0,
			VisibleAt:        now,
		}); err != nil {
			return *row, fmt.Errorf("signal in tx: %w", err)
		}
		if err := txn.Observer.RecordQueueEvent(ctx, &QueueEvent{
			NamespaceID: row.NamespaceID,
			Queue:       row.TaskQueue,
			Kind:        KindWorkflow,
			Event:       QueueEventAdd,
			At:          now,
		}); err != nil {
			return *row, fmt.Errorf("signal in tx: %w", err)
		}
		mutable.AppendEventRef(nextID, EventWorkflowTaskScheduled)
		nextID++
		historyLen++
		historyBytes += 2
		scheduled = true
	}
	if err := txn.History.AppendEvents(ctx, batch); err != nil {
		return *row, fmt.Errorf("signal in tx: %w", err)
	}
	previousVersion := row.DBVersion
	row.DBVersion++
	row.NextEventID = nextID
	row.HistoryLength = historyLen
	row.HistoryBytes = historyBytes
	encoded, err := mutable.Encode()
	if err != nil {
		return *row, err
	}
	row.MutableState = encoded
	if err := txn.Rows.UpdateExecution(ctx, &Write{
		Row:               row,
		ExpectedDBVersion: previousVersion,
	}); err != nil {
		return *row, fmt.Errorf("signal in tx: %w", err)
	}
	if err := s.SyncCatalog(ctx, txn.Catalog, CatalogKey{
		NamespaceID: row.NamespaceID,
		RunID:       row.RunID,
	}, historyLen, historyBytes, "", nil); err != nil {
		return *row, err
	}
	if scheduled {
		if err := txn.History.NotifyTasks(ctx, row.TaskQueue); err != nil {
			return *row, fmt.Errorf("signal in tx: %w", err)
		}
	}
	return *row, nil
}

// SignalDeduped reports whether a transport request ID was
// already signaled for this run, including signals still
// buffered behind an outstanding workflow task.
func (s *Service) SignalDeduped(mutable *MutableState, requestID string) bool {
	if slices.Contains(mutable.SignalRequestIDs, requestID) {
		return true
	}
	return slices.ContainsFunc(mutable.BufferedEvents, func(entry BufferedEvent) bool {
		if entry.Type != EventExecutionSignaled {
			return false
		}
		var attrs struct {
			RequestID string `json:"request_id"`
		}
		return json.Unmarshal(entry.Data, &attrs) == nil && attrs.RequestID == requestID
	})
}
