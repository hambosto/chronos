package execution

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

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
	ExpectedDbVersion int64
	Commands          []Command
}

// Command is one worker command in a completion batch (Appendix
// D.1). Kinds outside the M2.2 core set fail the whole completion
// with their Bad* cause before any event is appended.
type Command struct {
	Kind    string
	Result  json.RawMessage
	Failure json.RawMessage
}

// CompleteWorkflowTask applies one completion atomically (section
// 7.2 step 4 / I4): under the execution lock it checks the token
// identity and db_version (I6), appends WorkflowTaskCompleted,
// flushes buffered events in arrival order (DECISIONS section 65),
// then applies the commands in order. Terminal commands close the
// execution in this transaction; a non-terminal completion
// schedules the next workflow task immediately (I3). Any invalid
// command aborts the whole transaction before events append.
func (s *Service) CompleteWorkflowTask(ctx context.Context, in CompleteRequest) error {
	if ctx == nil {
		return persistence.ErrNilContext
	}
	decoded, err := DecodeWorkflowTaskToken(in.Token)
	if err != nil {
		return err
	}
	return s.persistence.Transact(ctx, func(ctx context.Context, tx Tx) error {
		row, err := tx.LockExecution(ctx, Key{
			NamespaceID: decoded.NamespaceID,
			WorkflowID:  decoded.WorkflowID,
			RunID:       decoded.RunID,
		})
		if err != nil {
			if errors.Is(err, persistence.ErrNoRows) {
				return ErrStaleToken
			}
			return fmt.Errorf("execution: lock execution: %w", err)
		}
		state, err := s.LockedWorkflowTask(row)
		if err != nil {
			return err
		}
		if state.ScheduledEventID != decoded.ScheduledEventID ||
			state.Attempt != decoded.Attempt || row.DbVersion != state.DbVersion {
			return ErrStaleToken
		}
		if in.ExpectedDbVersion > 0 && in.ExpectedDbVersion != row.DbVersion {
			return ErrStaleToken
		}
		now := tx.Now()
		var mutable map[string]any
		if err := json.Unmarshal(row.MutableState, &mutable); err != nil {
			return fmt.Errorf("execution: decode mutable state: %w", err)
		}
		// Validate the full command batch before appending any
		// event, so a bad command aborts with no partial history.
		terminal := ""
		for _, command := range in.Commands {
			switch command.Kind {
			case "CompleteWorkflow":
				terminal = "completed"
			case "FailWorkflow":
				terminal = "failed"
			case "CancelWorkflow":
				terminal = "canceled"
			default:
				return fmt.Errorf("execution: %w: %s", ErrInvalidCommand, command.Kind)
			}
		}
		batch := []persistence.Event{{
			NamespaceID: decoded.NamespaceID, WorkflowID: decoded.WorkflowID,
			RunID: decoded.RunID, EventID: row.NextEventID, Type: "WorkflowTaskCompleted",
			Timestamp: now,
			Data:      []byte(`{"scheduled_event_id":` + json.Number(fmt.Sprint(decoded.ScheduledEventID)).String() + `}`),
		}}
		nextID := row.NextEventID + 1
		historyLen := row.HistoryLength + 1
		historyBytes := row.HistoryBytes + int64(len(batch[0].Data))
		var buffered []map[string]any
		if raw, ok := mutable["buffered_events"].([]any); ok {
			for _, item := range raw {
				if entry, entryOK := item.(map[string]any); entryOK {
					buffered = append(buffered, entry)
				}
			}
		}
		for _, entry := range buffered {
			eventType, typeOK := entry["type"].(string)
			if !typeOK {
				return fmt.Errorf("execution: buffered event type: %w", ErrStaleToken)
			}
			data, err := json.Marshal(entry["data"])
			if err != nil {
				return fmt.Errorf("execution: buffered data: %w", err)
			}
			if eventType == "Signaled" {
				var signalData map[string]any
				if jsonErr := json.Unmarshal(data, &signalData); jsonErr == nil {
					if name, nameOK := signalData["name"].(string); nameOK {
						signals, signalsOK := mutable["signals"].([]any)
						if !signalsOK {
							signals = []any{}
						}
						mutable["signals"] = append(signals, name)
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
		for _, command := range in.Commands {
			switch command.Kind {
			case "CompleteWorkflow":
				data, err := json.Marshal(map[string]any{"result": command.Result})
				if err != nil {
					return fmt.Errorf("execution: completed data: %w", err)
				}
				batch = append(batch, persistence.Event{
					NamespaceID: decoded.NamespaceID, WorkflowID: decoded.WorkflowID,
					RunID: decoded.RunID, EventID: nextID, Type: "WorkflowExecutionCompleted",
					Timestamp: now, Data: data,
				})
				nextID++
				historyLen++
				historyBytes += int64(len(data))
			case "FailWorkflow":
				data, err := json.Marshal(map[string]any{"failure": command.Failure})
				if err != nil {
					return fmt.Errorf("execution: failed data: %w", err)
				}
				batch = append(batch, persistence.Event{
					NamespaceID: decoded.NamespaceID, WorkflowID: decoded.WorkflowID,
					RunID: decoded.RunID, EventID: nextID, Type: "WorkflowExecutionFailed",
					Timestamp: now, Data: data,
				})
				nextID++
				historyLen++
				historyBytes += int64(len(data))
			case "CancelWorkflow":
				batch = append(batch, persistence.Event{
					NamespaceID: decoded.NamespaceID, WorkflowID: decoded.WorkflowID,
					RunID: decoded.RunID, EventID: nextID, Type: "WorkflowExecutionCanceled",
					Timestamp: now, Data: []byte(`{}`),
				})
				nextID++
				historyLen++
				historyBytes += int64(len("{}"))
			}
		}
		closeStatus := terminal
		if terminal == "" {
			batch = append(batch, persistence.Event{
				NamespaceID: decoded.NamespaceID, WorkflowID: decoded.WorkflowID,
				RunID: decoded.RunID, EventID: nextID, Type: "WorkflowTaskScheduled",
				Timestamp: now, Data: []byte(`{}`),
			})
			scheduledID := nextID
			nextID++
			historyLen++
			historyBytes += 2
			if err := tx.InsertQueueTask(ctx, QueueTask{
				NamespaceID: decoded.NamespaceID, Queue: row.TaskQueue, Kind: "workflow",
				WorkflowID: decoded.WorkflowID, RunID: decoded.RunID,
				ScheduledEventID: scheduledID, Attempt: state.Attempt + 1,
				Priority: 3, FairnessWeight: 1, Vtime: 0, VisibleAt: now,
			}); err != nil {
				return err
			}
			if err := tx.RecordQueueEvent(ctx, QueueEvent{
				NamespaceID: decoded.NamespaceID, Queue: row.TaskQueue, Kind: "workflow",
				Event: "add", At: now,
			}); err != nil {
				return err
			}
		}
		if err := tx.AppendEvents(ctx, batch); err != nil {
			return err
		}
		previousVersion := row.DbVersion
		row.DbVersion++
		row.NextEventID = nextID
		row.HistoryLength = historyLen
		row.HistoryBytes = historyBytes
		if closeStatus != "" {
			row.State = "closed"
			row.Status = closeStatus
			row.CloseTime = &now
		}
		delete(mutable, "buffered_events")
		delete(mutable, "workflow_task")
		folded, foldedOK := mutable["events"].([]any)
		if !foldedOK {
			folded = []any{}
		}
		for _, event := range batch {
			folded = append(folded, map[string]any{
				"id": event.EventID, "type": event.Type,
			})
		}
		mutable["events"] = folded
		encoded, err := json.Marshal(mutable)
		if err != nil {
			return fmt.Errorf("execution: marshal mutable state: %w", err)
		}
		row.MutableState = encoded
		if err := tx.UpdateExecution(ctx, Write{
			Row: row, ExpectedDbVersion: previousVersion,
		}); err != nil {
			return err
		}
		catalog, err := tx.LockCatalog(ctx, CatalogKey{
			NamespaceID: decoded.NamespaceID, RunID: decoded.RunID,
		})
		if err != nil {
			return fmt.Errorf("execution: lock catalog: %w", err)
		}
		catalog.HistoryLength = &historyLen
		catalog.HistorySizeBytes = &historyBytes
		transitions := int64(1)
		if catalog.StateTransitionCount != nil {
			transitions = *catalog.StateTransitionCount + 1
		}
		catalog.StateTransitionCount = &transitions
		if closeStatus != "" {
			catalog.Status = closeStatus
			catalog.CloseTime = &now
		}
		if err := tx.UpdateCatalog(ctx, catalog); err != nil {
			return err
		}
		if closeStatus != "" {
			key := Key{
				NamespaceID: decoded.NamespaceID, WorkflowID: decoded.WorkflowID,
				RunID: decoded.RunID,
			}
			if err := tx.DeleteQueueTasksForRun(ctx, key); err != nil {
				return err
			}
			current, err := tx.LockCurrent(ctx, CurrentKey{
				NamespaceID: decoded.NamespaceID, WorkflowID: decoded.WorkflowID,
			})
			if err != nil && !errors.Is(err, persistence.ErrNoRows) {
				return fmt.Errorf("execution: lock current: %w", err)
			}
			if err == nil && current.RunID == decoded.RunID {
				if err := tx.UpsertCurrent(ctx, Current{
					NamespaceID: decoded.NamespaceID, WorkflowID: decoded.WorkflowID,
					RunID: decoded.RunID, State: "closed", Status: closeStatus,
				}); err != nil {
					return err
				}
			}
			return nil
		}
		return tx.NotifyTasks(ctx, row.TaskQueue)
	})
}
