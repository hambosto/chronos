package execution

import (
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/hambosto/chronos/internal/persistence"
)

// ErrNoWorkflowTask reports a buffered-event append with no
// outstanding workflow task (section 7.2.5 mechanism precondition).
var ErrNoWorkflowTask = errors.New("execution: no outstanding workflow task")

// ErrWorkflowTaskAttemptDropped reports a workflow-task failure on
// attempt > 1 with a cause other than UnhandledCommand: nothing is
// recorded and the task times out instead (section 7.2.6).
var ErrWorkflowTaskAttemptDropped = errors.New("execution: workflow task failure dropped on later attempt")

// ErrInvalidCommand reports a command kind outside the M2.2 core
// set or with invalid attributes (Appendix D.2 Bad* cause family);
// the whole completion aborts before appending.
var ErrInvalidCommand = errors.New("execution: invalid workflow task command")

// CompleteRequest carries one workflow-task completion: a token
// (section 7.2 step 4 / I6), optional expected db_version CAS, and
// ordered commands returning from the worker.
type CompleteRequest struct {
	Token             []byte
	Commands          []Command
	ExpectedDBVersion int64
}

// Command is one worker command in a completion batch (Appendix
// D.1). Kinds outside the M2.2 core set fail the whole completion
// with their Bad* cause before any event is appended.
type Command struct {
	Kind     string
	UpdateID string
	Outcome  string
	Result   jsontext.Value
	Failure  jsontext.Value
}

// CommandResponse is one validated update response held
// for the apply phase (section 7.6).
type CommandResponse struct {
	Outcome string
	Result  jsontext.Value
	Failure jsontext.Value
}

// CompleteWorkflowTask applies one completion atomically (section
// 7.2 step 4 / I4): under the execution lock it checks the token
// identity and db_version (I6), appends WorkflowTaskCompleted,
// flushes buffered events in arrival order (DECISIONS section 65),
// then applies the commands in order. Terminal commands close the
// execution in this transaction; a non-terminal completion
// schedules the next workflow task immediately (I3). Any invalid
// command aborts the whole transaction before events append. The
// per-concern steps are exported Service methods called in this
// transaction, in this order: validate the batch, fail a closing
// task when a signal buffered (ApplyUnhandledClosing), apply
// commands (ApplyCommands), apply update responses
// (ApplyUpdateResponses), fold terminal cleanup into mutable state
// (ResolveAfterComplete), and schedule the next task when due
// (ScheduleNextTask).
func (s *Service) CompleteWorkflowTask(ctx context.Context, in CompleteRequest) error {
	if ctx == nil {
		return persistence.ErrNilContext
	}
	decoded, err := DecodeWorkflowTaskToken(in.Token)
	if err != nil {
		return err
	}
	// Update wakes fire only after the transaction commits
	// (section 7.6): a rolled-back completion must not deliver
	// outcomes for events that never landed, mirroring
	// CompleteQueryTask.
	var wakeIDs []string
	var wakeOutcomes []UpdateOutcome
	err = s.persistence.Transact(ctx, func(ctx context.Context, tx Tx) error {
		row, lockErr := tx.LockExecution(ctx, Key{
			NamespaceID: decoded.NamespaceID,
			WorkflowID:  decoded.WorkflowID,
			RunID:       decoded.RunID,
		})
		if lockErr != nil {
			if errors.Is(lockErr, persistence.ErrNoRows) {
				return ErrStaleToken
			}
			return fmt.Errorf("execution: lock execution: %w", lockErr)
		}
		state, lockErr := s.LockedWorkflowTask(row)
		if lockErr != nil {
			return lockErr
		}
		if state.ScheduledEventID != decoded.ScheduledEventID ||
			state.Attempt != decoded.Attempt || row.DBVersion != state.DBVersion {
			return ErrStaleToken
		}
		if in.ExpectedDBVersion > 0 && in.ExpectedDBVersion != row.DBVersion {
			return ErrStaleToken
		}
		now := tx.Now()
		mutable, lockErr := DecodeMutableState(row.MutableState)
		if lockErr != nil {
			return lockErr
		}
		// Validate the full command batch before appending any
		// event, so a bad command aborts with no partial history.
		validated, lockErr := s.ValidateCommands(ctx, tx, decoded.NamespaceID, in.Commands, mutable)
		if lockErr != nil {
			return lockErr
		}
		terminal := validated.Terminal
		// Signal-while-closing (section 7.2.6/7.6): a signal
		// buffered during a task that closes the workflow
		// fails the task UnhandledCommand instead of applying
		// its commands. ApplyUnhandledClosing reports handled
		// when it took that path (transaction complete).
		bufferedSignal := slices.ContainsFunc(mutable.BufferedEvents, func(e BufferedEvent) bool {
			return e.Type == EventSignaled
		})
		if terminal != "" && bufferedSignal {
			return s.ApplyUnhandledClosing(ctx, tx, row, &mutable, decoded, state, now)
		}
		completedEventID := row.NextEventID
		completedData, lockErr := json.Marshal(struct {
			ScheduledEventID int64 `json:"scheduled_event_id"`
		}{ScheduledEventID: decoded.ScheduledEventID}, json.Deterministic(true))
		if lockErr != nil {
			return fmt.Errorf("execution: completed data: %w", lockErr)
		}
		batch := []persistence.Event{{
			NamespaceID: decoded.NamespaceID, WorkflowID: decoded.WorkflowID,
			RunID: decoded.RunID, EventID: row.NextEventID, Type: EventWorkflowTaskCompleted,
			Timestamp: now,
			Data:      completedData,
		}}
		nextID := row.NextEventID + 1
		historyLen := row.HistoryLength + 1
		historyBytes := row.HistoryBytes + int64(len(batch[0].Data))
		flushedCount := len(mutable.BufferedEvents)
		for _, entry := range mutable.BufferedEvents {
			eventType := entry.Type
			if eventType == "" {
				return fmt.Errorf("execution: buffered event type: %w", ErrStaleToken)
			}
			data := entry.Data
			if len(data) == 0 {
				data = []byte("null")
			}
			if eventType == EventSignaled {
				var signalData map[string]any
				if jsonErr := json.Unmarshal(data, &signalData); jsonErr == nil {
					if name, nameOK := signalData["name"].(string); nameOK {
						mutable.Signals = append(mutable.Signals, name)
					}
					if reqID, idOK := signalData["request_id"].(string); idOK && reqID != "" {
						mutable.SignalRequestIDs = append(mutable.SignalRequestIDs, reqID)
					}
				}
			}
			batch = append(batch, persistence.Event{
				NamespaceID: decoded.NamespaceID, WorkflowID: decoded.WorkflowID,
				RunID: decoded.RunID, EventID: nextID, Type: eventType,
				Timestamp: now, Data: data,
			})
			nextID++
			historyLen++
			historyBytes += int64(len(data))
		}
		var notifyQueues map[string]bool
		batch, nextID, historyLen, historyBytes, notifyQueues, lockErr = s.ApplyCommands(ctx, tx, row, &mutable, in.Commands, validated, batch, nextID, historyLen, historyBytes, now, completedEventID)
		if lockErr != nil {
			return lockErr
		}
		// UpdateResponse outcomes append after terminal events
		// (section 7.6): accepted appends UpdateAccepted and
		// records acceptance; completed appends UpdateCompleted
		// with its outcome; a rejection writes no event.
		batch, nextID, historyLen, historyBytes, lockErr = s.ApplyUpdateResponses(row, &mutable, validated, batch, nextID, historyLen, historyBytes, now, completedEventID, &wakeIDs, &wakeOutcomes)
		if lockErr != nil {
			return lockErr
		}
		closeStatus := terminal
		batch, nextID, historyLen, historyBytes, lockErr = s.ScheduleNextTask(ctx, tx, row, &mutable, decoded, state, validated, flushedCount, len(in.Commands), now, batch, nextID, historyLen, historyBytes)
		if lockErr != nil {
			return lockErr
		}
		if appendErr := tx.AppendEvents(ctx, batch); appendErr != nil {
			return appendErr
		}
		previousVersion := row.DBVersion
		row.DBVersion++
		row.NextEventID = nextID
		row.HistoryLength = historyLen
		row.HistoryBytes = historyBytes
		var closeTimePtr *time.Time
		if closeStatus != "" {
			row.State = StateClosed
			row.Status = closeStatus
			row.CloseTime = &now
			closeTimePtr = &now
		}
		mutable.BufferedEvents = nil
		mutable.WorkflowTask = nil
		mutable.ClosingRetry = false
		mutable.HasCompletedTask = true
		mutable.CompletedCleanly = true
		mutable.FailedAttempt = 0
		for _, event := range batch {
			mutable.AppendEventRef(event.EventID, event.Type)
		}
		encoded, lockErr := mutable.Encode()
		if lockErr != nil {
			return lockErr
		}
		row.MutableState = encoded
		if lockErr := tx.UpdateExecution(ctx, Write{
			Row: row, ExpectedDBVersion: previousVersion,
		}); lockErr != nil {
			return lockErr
		}
		if lockErr := s.SyncCatalog(ctx, tx, CatalogKey{
			NamespaceID: decoded.NamespaceID, RunID: decoded.RunID,
		}, historyLen, historyBytes, closeStatus, closeTimePtr); lockErr != nil {
			return lockErr
		}
		// Annotations/indexed attributes ride the same
		// transaction (section 7.6): rewrite the catalog
		// columns from mutable state when this batch touched
		// them (X07).
		if lockErr := s.SyncCatalogAttributes(ctx, tx, decoded.NamespaceID, decoded.RunID, &mutable, len(validated.AnnotationMods) > 0, len(validated.IndexedUpserts) > 0); lockErr != nil {
			return lockErr
		}
		if closeStatus != "" {
			// Terminal cleanup queues close outcomes for
			// accepted-but-open and pending updates
			// (section 7.6); wakes fire after commit.
			return s.ResolveAfterComplete(ctx, tx, row, &mutable, decoded, closeStatus, &wakeIDs, &wakeOutcomes)
		}
		if lockErr := tx.NotifyTasks(ctx, row.TaskQueue); lockErr != nil {
			return lockErr
		}
		for queue := range notifyQueues {
			if lockErr := tx.NotifyTasks(ctx, queue); lockErr != nil {
				return lockErr
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	for index, updateID := range wakeIDs {
		s.WakeUpdate(updateID, wakeOutcomes[index])
	}
	return nil
}
