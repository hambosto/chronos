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
	Headers                  map[string]string
	WorkflowID               string
	Name                     string
	Identity                 string
	RequestID                string
	Input                    []byte
	NamespaceID              uuid.UUID
	RunID                    uuid.UUID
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
func (s *Service) SignalWorkflow(ctx context.Context, in SignalRequest) error {
	if ctx == nil {
		return persistence.ErrNilContext
	}
	if err := s.ValidateSignal(in); err != nil {
		return err
	}
	return s.persistence.Transact(ctx, func(ctx context.Context, tx Tx) error {
		row, err := s.SignalTarget(ctx, tx, in)
		if err != nil {
			return err
		}
		_, err = s.SignalInTx(ctx, tx, row, in)
		return err
	})
}

// SignalOrStartWorkflow signals the current run when one is
// usable, else starts a new run and signals it — atomically in
// one transaction (section 7.6; DECISIONS section 73(3)). The
// start conflict policy decides reuse of a running execution
// (use_existing signals it; fail rejects; terminate replaces).
func (s *Service) SignalOrStartWorkflow(ctx context.Context, in SignalOrStartRequest) (uuid.UUID, error) {
	if ctx == nil {
		return uuid.UUID{}, persistence.ErrNilContext
	}
	if err := s.ValidateSignal(in.Signal); err != nil {
		return uuid.UUID{}, err
	}
	if in.Start.RunID == (uuid.UUID{}) {
		return uuid.UUID{}, ErrRunIDRequired
	}
	var result uuid.UUID
	err := s.persistence.Transact(ctx, func(ctx context.Context, tx Tx) error {
		runID, err := s.StartInTx(ctx, tx, in.Start)
		if err != nil {
			return err
		}
		result = runID
		row, err := tx.LockExecution(ctx, Key{
			NamespaceID: in.Signal.NamespaceID, WorkflowID: in.Signal.WorkflowID, RunID: runID,
		})
		if err != nil {
			if errors.Is(err, persistence.ErrNoRows) {
				return ErrExecutionNotFound
			}
			return fmt.Errorf("execution: lock signal target: %w", err)
		}
		_, err = s.SignalInTx(ctx, tx, row, in.Signal)
		return err
	})
	if err != nil {
		return uuid.UUID{}, err
	}
	return result, nil
}

// ValidateSignal checks one signal request's name and payload
// limits (section 7.6; Appendix A identifier/payload limits).
func (s *Service) ValidateSignal(in SignalRequest) error {
	if in.Name == "" {
		return ErrInvalidSignal
	}
	for _, text := range []string{in.Name, in.WorkflowID, in.RequestID} {
		if verdict := settings.Defaults().CheckIdentifier(len(text)); verdict.Level == settings.LevelError {
			return fmt.Errorf("execution: %s: %w", verdict.Cause, ErrLimitExceeded)
		}
	}
	if verdict := settings.Defaults().CheckPayload(int64(len(in.Input))); verdict.Level == settings.LevelError {
		return fmt.Errorf("execution: %s: %w", verdict.Cause, ErrLimitExceeded)
	}
	return nil
}

// SignalTarget resolves and locks the execution a signal
// addresses inside the caller's transaction: the named run, or
// the current pointer's run when RunID is zero.
func (s *Service) SignalTarget(ctx context.Context, tx Tx, in SignalRequest) (Execution, error) {
	var runID uuid.UUID
	if in.RunID != (uuid.UUID{}) {
		runID = in.RunID
	} else {
		current, err := tx.LockCurrent(ctx, CurrentKey{
			NamespaceID: in.NamespaceID, WorkflowID: in.WorkflowID,
		})
		if err != nil {
			if errors.Is(err, persistence.ErrNoRows) {
				return Execution{}, ErrExecutionNotFound
			}
			return Execution{}, fmt.Errorf("execution: lock current: %w", err)
		}
		runID = current.RunID
	}
	row, err := tx.LockExecution(ctx, Key{
		NamespaceID: in.NamespaceID, WorkflowID: in.WorkflowID, RunID: runID,
	})
	if err != nil {
		if errors.Is(err, persistence.ErrNoRows) {
			return Execution{}, ErrExecutionNotFound
		}
		return Execution{}, fmt.Errorf("execution: lock execution: %w", err)
	}
	return row, nil
}

// SignalInTx appends or buffers one signal for an already
// locked execution inside the caller's transaction (section
// 7.6/7.2.5). Transport retries (same RequestID) append
// nothing. A signal buffered during the closing-retry task is
// rejected BusyWorkflow. The execution must be locked by the
// caller; the returned row carries the updated state.
func (s *Service) SignalInTx(ctx context.Context, tx Tx, row Execution, in SignalRequest) (Execution, error) {
	if row.State != StateRunning {
		return row, ErrExecutionClosed
	}
	mutable, err := DecodeMutableState(row.MutableState)
	if err != nil {
		return row, err
	}
	if in.RequestID != "" && s.SignalDeduped(mutable, in.RequestID) {
		return row, nil
	}
	if mutable.ClosingRetry {
		return row, ErrBusyWorkflow
	}
	input := in.Input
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
		Name: in.Name, Input: jsontext.Value(input), Identity: in.Identity,
		RequestID: in.RequestID, Headers: in.Headers,
		SkipGenerateWorkflowTask: in.SkipGenerateWorkflowTask,
	}, json.Deterministic(true))
	if err != nil {
		return row, fmt.Errorf("execution: signal data: %w", err)
	}
	now := tx.Now()
	if mutable.WorkflowTask != nil {
		// Task started: buffer in arrival order (section
		// 7.2.5); completion flushes after
		// WorkflowTaskCompleted (or fails UnhandledCommand
		// when the task was closing).
		mutable.BufferedEvents = append(mutable.BufferedEvents, BufferedEvent{
			Type: EventSignaled, Data: data,
		})
		previousVersion := row.DBVersion
		row.DBVersion++
		mutable.WorkflowTask.DBVersion = row.DBVersion
		encoded, encodeErr := mutable.Encode()
		if encodeErr != nil {
			return row, encodeErr
		}
		row.MutableState = encoded
		if encodeErr := tx.UpdateExecution(ctx, Write{
			Row: row, ExpectedDBVersion: previousVersion,
		}); encodeErr != nil {
			return row, encodeErr
		}
		return row, nil
	}
	// No started task: append directly. A scheduled-not-started
	// task already covers delivery; otherwise schedule one
	// unless the caller asked to skip generation.
	batch := []persistence.Event{{
		NamespaceID: row.NamespaceID, WorkflowID: row.WorkflowID, RunID: row.RunID,
		EventID: row.NextEventID, Type: EventSignaled, Timestamp: now, Data: data,
	}}
	nextID := row.NextEventID + 1
	historyLen := row.HistoryLength + 1
	historyBytes := row.HistoryBytes + int64(len(data))
	mutable.Signals = append(mutable.Signals, in.Name)
	if in.RequestID != "" {
		mutable.SignalRequestIDs = append(mutable.SignalRequestIDs, in.RequestID)
	}
	mutable.AppendEventRef(row.NextEventID, EventSignaled)
	scheduled := false
	if !in.SkipGenerateWorkflowTask && mutable.PendingScheduledID() == 0 {
		batch = append(batch, persistence.Event{
			NamespaceID: row.NamespaceID, WorkflowID: row.WorkflowID, RunID: row.RunID,
			EventID: nextID, Type: EventWorkflowTaskScheduled, Timestamp: now, Data: []byte(`{}`),
		})
		if insertErr := tx.InsertQueueTask(ctx, QueueTask{
			NamespaceID: row.NamespaceID, Queue: row.TaskQueue, Kind: KindWorkflow,
			WorkflowID: row.WorkflowID, RunID: row.RunID,
			ScheduledEventID: nextID, Attempt: 1,
			Priority: 3, FairnessWeight: 1, Vtime: 0, VisibleAt: now,
		}); insertErr != nil {
			return row, insertErr
		}
		if recordErr := tx.RecordQueueEvent(ctx, QueueEvent{
			NamespaceID: row.NamespaceID, Queue: row.TaskQueue, Kind: KindWorkflow,
			Event: "add", At: now,
		}); recordErr != nil {
			return row, recordErr
		}
		mutable.AppendEventRef(nextID, EventWorkflowTaskScheduled)
		nextID++
		historyLen++
		historyBytes += 2
		scheduled = true
	}
	if appendErr := tx.AppendEvents(ctx, batch); appendErr != nil {
		return row, appendErr
	}
	previousVersion := row.DBVersion
	row.DBVersion++
	row.NextEventID = nextID
	row.HistoryLength = historyLen
	row.HistoryBytes = historyBytes
	encoded, err := mutable.Encode()
	if err != nil {
		return row, err
	}
	row.MutableState = encoded
	if err := tx.UpdateExecution(ctx, Write{
		Row: row, ExpectedDBVersion: previousVersion,
	}); err != nil {
		return row, err
	}
	if err := s.SyncCatalog(ctx, tx, CatalogKey{
		NamespaceID: row.NamespaceID, RunID: row.RunID,
	}, historyLen, historyBytes, "", nil); err != nil {
		return row, err
	}
	if scheduled {
		if err := tx.NotifyTasks(ctx, row.TaskQueue); err != nil {
			return row, err
		}
	}
	return row, nil
}

// SignalDeduped reports whether a transport request ID was
// already signaled for this run, including signals still
// buffered behind an outstanding workflow task.
func (s *Service) SignalDeduped(mutable MutableState, requestID string) bool {
	if slices.Contains(mutable.SignalRequestIDs, requestID) {
		return true
	}
	return slices.ContainsFunc(mutable.BufferedEvents, func(entry BufferedEvent) bool {
		if entry.Type != EventSignaled {
			return false
		}
		var attrs struct {
			RequestID string `json:"request_id"`
		}
		return json.Unmarshal(entry.Data, &attrs) == nil && attrs.RequestID == requestID
	})
}
