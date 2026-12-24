package execution

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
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
	ExpectedDbVersion int64
	Commands          []Command
}

// Command is one worker command in a completion batch (Appendix
// D.1). Kinds outside the M2.2 core set fail the whole completion
// with their Bad* cause before any event is appended.
type Command struct {
	Kind     string
	Result   json.RawMessage
	Failure  json.RawMessage
	UpdateID string
	Outcome  string
}

// CommandResponse is one validated update response held
// for the apply phase (section 7.6).
type CommandResponse struct {
	Outcome string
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
		mutable, err := DecodeMutableState(row.MutableState)
		if err != nil {
			return err
		}
		// Validate the full command batch before appending any
		// event, so a bad command aborts with no partial history.
		terminal := ""
		schedules := map[int]ActivityAttributes{}
		cancels := map[int]CancelAttributes{}
		timers := map[int]TimerAttributes{}
		timerCancels := map[int]TimerCancelAttributes{}
		updateResponses := map[string][]CommandResponse{}
		updateOrder := []string{}
		markers := map[int]MarkerAttributes{}
		annotationMods := map[int]map[string]string{}
		indexedUpserts := map[int]map[string]any{}
		batchActivities := map[string]bool{}
		batchTimers := map[string]bool{}
		batchTimerCancels := map[string]bool{}
		completedEventID := row.NextEventID
		for index, command := range in.Commands {
			switch command.Kind {
			case "CompleteWorkflow":
				terminal = StatusCompleted
			case "FailWorkflow":
				terminal = StatusFailed
			case "CancelWorkflow":
				terminal = StatusCanceled
			case "ScheduleActivity":
				attrs, err := command.ScheduleAttributes()
				if err != nil {
					return err
				}
				attrs.Normalize()
				if err := s.ValidateScheduleActivity(attrs, mutable, batchActivities); err != nil {
					return err
				}
				batchActivities[attrs.ActivityID] = true
				schedules[index] = attrs
			case "RequestCancelActivity":
				attrs, err := command.CancelAttributes()
				if err != nil {
					return err
				}
				if _, _, open := mutable.ActivityByScheduled(attrs.ScheduledEventID); !open && attrs.ActivityID == "" {
					// A same-batch schedule can be the
					// target (scheduled earlier in this
					// batch): its event ID is assigned at
					// apply time in command order.
					found := false
					for prior := range index {
						if priorAttrs, ok := schedules[prior]; ok && priorAttrs.ActivityID == attrs.ActivityID {
							found = true
						}
					}
					if !found {
						return fmt.Errorf("execution: %w: BadRequestCancelActivityAttributes: unknown scheduled event %d", ErrInvalidCommand, attrs.ScheduledEventID)
					}
				}
				cancels[index] = attrs
			case "StartTimer":
				attrs, err := command.TimerAttributes()
				if err != nil {
					return err
				}
				if err := s.ValidateStartTimer(attrs, mutable, batchTimers); err != nil {
					return err
				}
				batchTimers[attrs.TimerID] = true
				timers[index] = attrs
			case "CancelTimer":
				attrs, err := command.TimerCancelAttributes()
				if err != nil {
					return err
				}
				if err := s.ValidateCancelTimer(attrs, mutable, batchTimers, batchTimerCancels); err != nil {
					return err
				}
				batchTimerCancels[attrs.TimerID] = true
				timerCancels[index] = attrs
			case "UpdateResponse":
				if command.UpdateID == "" {
					return fmt.Errorf("execution: %w: BadUpdateMessage: missing update id", ErrInvalidCommand)
				}
				switch command.Outcome {
				case "accepted", "rejected", "completed":
				default:
					return fmt.Errorf("execution: %w: BadUpdateMessage: unknown outcome %q", ErrInvalidCommand, command.Outcome)
				}
				known := false
				if _, ok := mutable.AcceptedUpdates[command.UpdateID]; ok {
					known = true
				}
				for _, pending := range mutable.PendingUpdates {
					if pending.UpdateID == command.UpdateID {
						known = true
					}
				}
				if !known {
					replayed := false
					for _, ref := range mutable.Events {
						if ref.Type == EventUpdateAccepted || ref.Type == EventUpdateCompleted {
							replayed = true
						}
					}
					if !replayed {
						return fmt.Errorf("execution: %w: BadUpdateMessage: unknown update %s", ErrInvalidCommand, command.UpdateID)
					}
				}
				if _, seen := updateResponses[command.UpdateID]; !seen {
					updateOrder = append(updateOrder, command.UpdateID)
				}
				updateResponses[command.UpdateID] = append(updateResponses[command.UpdateID], CommandResponse{
					Outcome: command.Outcome, Result: command.Result, Failure: command.Failure,
				})
			case "RecordMarker":
				attrs, err := command.MarkerAttributes()
				if err != nil {
					return err
				}
				markers[index] = attrs
			case "ModifyAnnotations":
				mods, err := command.AnnotationAttributes()
				if err != nil {
					return err
				}
				annotationMods[index] = mods
			case "UpsertIndexedAttributes":
				upserts, err := command.IndexedAttributes()
				if err != nil {
					return err
				}
				if err := s.ValidateIndexedUpsert(ctx, tx, decoded.NamespaceID, upserts); err != nil {
					return err
				}
				indexedUpserts[index] = upserts
			default:
				return fmt.Errorf("execution: %w: %s", ErrInvalidCommand, command.Kind)
			}
		}
		// Signal-while-closing (section 7.2.6/7.6): a signal
		// buffered during a task that closes the workflow
		// fails the task UnhandledCommand instead of applying
		// its commands; buffered events flush in arrival
		// order and a fresh task is scheduled. New signals
		// during the retry are BusyWorkflow (ClosingRetry).
		bufferedSignal := false
		for _, entry := range mutable.BufferedEvents {
			if entry.Type == EventSignaled {
				bufferedSignal = true
			}
		}
		if terminal != "" && bufferedSignal {
			failedData, err := json.Marshal(map[string]any{
				"scheduled_event_id": decoded.ScheduledEventID,
				"started_event_id":   state.StartedEventID,
				"attempt":            decoded.Attempt,
				"cause":              "UnhandledCommand",
				"failure":            nil,
				"identity":           mutable.Identity,
				"base_run_id":        nil,
				"new_run_id":         nil,
				"fork_event_version": nil,
			})
			if err != nil {
				return fmt.Errorf("execution: unhandled data: %w", err)
			}
			batch := []persistence.Event{{
				NamespaceID: decoded.NamespaceID, WorkflowID: decoded.WorkflowID,
				RunID: decoded.RunID, EventID: row.NextEventID, Type: EventWorkflowTaskFailed,
				Timestamp: now, Data: failedData,
			}}
			nextID := row.NextEventID + 1
			historyLen := row.HistoryLength + 1
			historyBytes := row.HistoryBytes + int64(len(failedData))
			for _, entry := range mutable.BufferedEvents {
				data := entry.Data
				if len(data) == 0 {
					data = []byte("null")
				}
				if entry.Type == EventSignaled {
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
					RunID: decoded.RunID, EventID: nextID, Type: entry.Type,
					Timestamp: now, Data: data,
				})
				nextID++
				historyLen++
				historyBytes += int64(len(data))
			}
			batch = append(batch, persistence.Event{
				NamespaceID: decoded.NamespaceID, WorkflowID: decoded.WorkflowID,
				RunID: decoded.RunID, EventID: nextID, Type: EventWorkflowTaskScheduled,
				Timestamp: now, Data: []byte(`{}`),
			})
			scheduledID := nextID
			nextID++
			historyLen++
			historyBytes += 2
			if err := tx.InsertQueueTask(ctx, QueueTask{
				NamespaceID: decoded.NamespaceID, Queue: row.TaskQueue, Kind: KindWorkflow,
				WorkflowID: decoded.WorkflowID, RunID: decoded.RunID,
				ScheduledEventID: scheduledID, Attempt: state.Attempt + 1,
				Priority: 3, FairnessWeight: 1, Vtime: 0, VisibleAt: now,
			}); err != nil {
				return err
			}
			if err := tx.RecordQueueEvent(ctx, QueueEvent{
				NamespaceID: decoded.NamespaceID, Queue: row.TaskQueue, Kind: KindWorkflow,
				Event: "add", At: now,
			}); err != nil {
				return err
			}
			if err := tx.AppendEvents(ctx, batch); err != nil {
				return err
			}
			previousVersion := row.DbVersion
			row.DbVersion++
			row.NextEventID = nextID
			row.HistoryLength = historyLen
			row.HistoryBytes = historyBytes
			mutable.BufferedEvents = nil
			mutable.WorkflowTask = nil
			mutable.ClosingRetry = true
			mutable.CompletedCleanly = false
			mutable.FailedAttempt = state.Attempt
			for _, event := range batch {
				mutable.AppendEventRef(event.EventID, event.Type)
			}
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
				NamespaceID: decoded.NamespaceID, RunID: decoded.RunID,
			}, historyLen, historyBytes, "", nil); err != nil {
				return err
			}
			return tx.NotifyTasks(ctx, row.TaskQueue)
		}
		scheduledAny := len(schedules) > 0
		// A started timer blocks the workflow on its future:
		// no immediate reschedule unless a cancel in this
		// batch must be delivered (section 7.5).
		startedTimer := len(timers) > 0
		canceledTimer := len(timerCancels) > 0
		waitingCancel := false
		for _, attrs := range cancels {
			if attrs.WaitForCancellation {
				if act, _, found := mutable.ActivityByScheduled(attrs.ScheduledEventID); found && !act.CancelRequested {
					waitingCancel = true
				}
			}
		}
		notifyQueues := map[string]bool{}
		completedData, err := json.Marshal(struct {
			ScheduledEventID int64 `json:"scheduled_event_id"`
		}{ScheduledEventID: decoded.ScheduledEventID})
		if err != nil {
			return fmt.Errorf("execution: completed data: %w", err)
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
		for index, command := range in.Commands {
			switch command.Kind {
			case "ScheduleActivity":
				attrs := schedules[index]
				data, err := json.Marshal(struct {
					ActivityID                   string            `json:"activity_id"`
					ActivityType                 string            `json:"activity_type"`
					TaskQueue                    string            `json:"task_queue"`
					Header                       map[string]string `json:"header"`
					Input                        json.RawMessage   `json:"input"`
					ScheduleToStartTimeoutNs     int64             `json:"schedule_to_start_timeout_ns"`
					StartToCloseTimeoutNs        int64             `json:"start_to_close_timeout_ns"`
					ScheduleToCloseTimeoutNs     int64             `json:"schedule_to_close_timeout_ns"`
					HeartbeatTimeoutNs           int64             `json:"heartbeat_timeout_ns"`
					RetryPolicy                  *RetryPolicyState `json:"retry_policy"`
					WorkflowTaskCompletedEventID int64             `json:"workflow_task_completed_event_id"`
					Priority                     int16             `json:"priority"`
				}{
					ActivityID: attrs.ActivityID, ActivityType: attrs.ActivityType,
					TaskQueue: attrs.TaskQueue, Header: attrs.Headers, Input: attrs.Input,
					ScheduleToStartTimeoutNs:     attrs.ScheduleToStartNs,
					StartToCloseTimeoutNs:        attrs.StartToCloseNs,
					ScheduleToCloseTimeoutNs:     attrs.ScheduleToCloseNs,
					HeartbeatTimeoutNs:           attrs.HeartbeatTimeoutNs,
					RetryPolicy:                  attrs.RetryPolicy,
					WorkflowTaskCompletedEventID: completedEventID, Priority: attrs.Priority,
				})
				if err != nil {
					return fmt.Errorf("execution: scheduled data: %w", err)
				}
				scheduledID := nextID
				batch = append(batch, persistence.Event{
					NamespaceID: decoded.NamespaceID, WorkflowID: decoded.WorkflowID,
					RunID: decoded.RunID, EventID: nextID, Type: EventActivityScheduled,
					Timestamp: now, Data: data,
				})
				nextID++
				historyLen++
				historyBytes += int64(len(data))
				if err := tx.InsertQueueTask(ctx, QueueTask{
					NamespaceID: decoded.NamespaceID, Queue: attrs.TaskQueue, Kind: KindActivity,
					WorkflowID: decoded.WorkflowID, RunID: decoded.RunID,
					ScheduledEventID: scheduledID, Attempt: 1,
					Priority: 6 - attrs.Priority, FairnessWeight: 1, Vtime: 0, VisibleAt: now,
				}); err != nil {
					return err
				}
				if err := tx.RecordQueueEvent(ctx, QueueEvent{
					NamespaceID: decoded.NamespaceID, Queue: attrs.TaskQueue, Kind: KindActivity,
					Event: "add", At: now,
				}); err != nil {
					return err
				}
				if mutable.Activities == nil {
					mutable.Activities = map[string]*ActivityState{}
				}
				attemptOne := int32(1)
				scheduledState := &ActivityState{
					ID: attrs.ActivityID, Type: attrs.ActivityType, TaskQueue: attrs.TaskQueue,
					Input: attrs.Input, Headers: attrs.Headers,
					ScheduledEventID: scheduledID, WorkflowTaskCompletedID: completedEventID,
					Attempt: attemptOne, Status: ActivityStatusScheduled, Priority: attrs.Priority,
					ScheduleToStartNs: attrs.ScheduleToStartNs, StartToCloseNs: attrs.StartToCloseNs,
					ScheduleToCloseNs: attrs.ScheduleToCloseNs, HeartbeatTimeoutNs: attrs.HeartbeatTimeoutNs,
					RetryPolicy: attrs.RetryPolicy,
				}
				mutable.Activities[attrs.ActivityID] = scheduledState
				if attrs.ScheduleToStartNs > 0 {
					if err := tx.InsertTimer(ctx, Timer{
						NamespaceID: decoded.NamespaceID, WorkflowID: decoded.WorkflowID, RunID: decoded.RunID,
						Kind:    TimerActivityScheduleToStart,
						FireAt:  now.Add(time.Duration(attrs.ScheduleToStartNs)),
						EventID: &scheduledID, Attempt: &attemptOne, Version: 0,
						Payload: scheduledState.TimerPayload(),
					}); err != nil {
						return err
					}
				}
				if attrs.ScheduleToCloseNs > 0 {
					if err := tx.InsertTimer(ctx, Timer{
						NamespaceID: decoded.NamespaceID, WorkflowID: decoded.WorkflowID, RunID: decoded.RunID,
						Kind:    TimerActivityScheduleToClose,
						FireAt:  now.Add(time.Duration(attrs.ScheduleToCloseNs)),
						EventID: &scheduledID, Attempt: &attemptOne, Version: 0,
						Payload: scheduledState.TimerPayload(),
					}); err != nil {
						return err
					}
				}
				notifyQueues[attrs.TaskQueue] = true
			case "RequestCancelActivity":
				attrs := cancels[index]
				target, _, found := mutable.ActivityByScheduled(attrs.ScheduledEventID)
				if !found && attrs.ActivityID != "" {
					target, found = mutable.Activities[attrs.ActivityID]
				}
				if found {
					data, err := json.Marshal(map[string]any{
						"scheduled_event_id":               target.ScheduledEventID,
						"workflow_task_completed_event_id": completedEventID,
					})
					if err != nil {
						return fmt.Errorf("execution: cancel requested data: %w", err)
					}
					if !target.CancelRequested {
						batch = append(batch, persistence.Event{
							NamespaceID: decoded.NamespaceID, WorkflowID: decoded.WorkflowID,
							RunID: decoded.RunID, EventID: nextID, Type: EventActivityCancelRequested,
							Timestamp: now, Data: data,
						})
						target.CancelRequested = true
						target.LatestCancelRequestedID = nextID
						nextID++
						historyLen++
						historyBytes += int64(len(data))
					}
				}
			case "StartTimer":
				attrs := timers[index]
				data, err := json.Marshal(struct {
					TimerID                      string `json:"timer_id"`
					StartToFireTimeoutNs         int64  `json:"start_to_fire_timeout_ns"`
					WorkflowTaskCompletedEventID int64  `json:"workflow_task_completed_event_id"`
				}{
					TimerID:                      attrs.TimerID,
					StartToFireTimeoutNs:         attrs.StartToFireNs,
					WorkflowTaskCompletedEventID: completedEventID,
				})
				if err != nil {
					return fmt.Errorf("execution: timer started data: %w", err)
				}
				startedID := nextID
				batch = append(batch, persistence.Event{
					NamespaceID: decoded.NamespaceID, WorkflowID: decoded.WorkflowID,
					RunID: decoded.RunID, EventID: nextID, Type: EventTimerStarted,
					Timestamp: now, Data: data,
				})
				nextID++
				historyLen++
				historyBytes += int64(len(data))
				if mutable.Timers == nil {
					mutable.Timers = map[string]*TimerState{}
				}
				startedState := &TimerState{
					ID: attrs.TimerID, ScheduledEventID: startedID,
					WorkflowTaskCompletedID: completedEventID, StartToFireNs: attrs.StartToFireNs,
				}
				mutable.Timers[attrs.TimerID] = startedState
				if err := tx.InsertTimer(ctx, Timer{
					NamespaceID: decoded.NamespaceID, WorkflowID: decoded.WorkflowID, RunID: decoded.RunID,
					Kind:    TimerUser,
					FireAt:  now.Add(time.Duration(attrs.StartToFireNs)),
					EventID: &startedID, Payload: startedState.TimerPayload(),
				}); err != nil {
					return err
				}
			case "CancelTimer":
				attrs := timerCancels[index]
				target := mutable.Timers[attrs.TimerID]
				data, err := json.Marshal(map[string]any{
					"timer_id":                         attrs.TimerID,
					"started_event_id":                 target.ScheduledEventID,
					"workflow_task_completed_event_id": completedEventID,
					"identity":                         mutable.Identity,
				})
				if err != nil {
					return fmt.Errorf("execution: timer canceled data: %w", err)
				}
				batch = append(batch, persistence.Event{
					NamespaceID: decoded.NamespaceID, WorkflowID: decoded.WorkflowID,
					RunID: decoded.RunID, EventID: nextID, Type: EventTimerCanceled,
					Timestamp: now, Data: data,
				})
				nextID++
				historyLen++
				historyBytes += int64(len(data))
				if err := tx.DeleteTimerByScheduledKind(ctx, Key{
					NamespaceID: decoded.NamespaceID, WorkflowID: decoded.WorkflowID, RunID: decoded.RunID,
				}, target.ScheduledEventID, TimerUser); err != nil {
					return err
				}
				delete(mutable.Timers, attrs.TimerID)
			case "CompleteWorkflow":
				data, err := json.Marshal(map[string]any{"result": command.Result})
				if err != nil {
					return fmt.Errorf("execution: completed data: %w", err)
				}
				batch = append(batch, persistence.Event{
					NamespaceID: decoded.NamespaceID, WorkflowID: decoded.WorkflowID,
					RunID: decoded.RunID, EventID: nextID, Type: EventWorkflowExecutionCompleted,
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
					RunID: decoded.RunID, EventID: nextID, Type: EventWorkflowExecutionFailed,
					Timestamp: now, Data: data,
				})
				nextID++
				historyLen++
				historyBytes += int64(len(data))
			case "CancelWorkflow":
				batch = append(batch, persistence.Event{
					NamespaceID: decoded.NamespaceID, WorkflowID: decoded.WorkflowID,
					RunID: decoded.RunID, EventID: nextID, Type: EventWorkflowExecutionCanceled,
					Timestamp: now, Data: []byte(`{}`),
				})
				nextID++
				historyLen++
				historyBytes += int64(len("{}"))
			case "ModifyAnnotations":
				mods := annotationMods[index]
				for key, value := range mods {
					if value == "" {
						delete(mutable.Annotations, key)
					} else {
						if mutable.Annotations == nil {
							mutable.Annotations = map[string]string{}
						}
						mutable.Annotations[key] = value
					}
				}
				data, err := json.Marshal(struct {
					UpsertedAnnotations map[string]string `json:"upserted_annotations"`
				}{UpsertedAnnotations: mods})
				if err != nil {
					return fmt.Errorf("execution: annotations data: %w", err)
				}
				batch = append(batch, persistence.Event{
					NamespaceID: decoded.NamespaceID, WorkflowID: decoded.WorkflowID,
					RunID: decoded.RunID, EventID: nextID, Type: EventAnnotationsModified,
					Timestamp: now, Data: data,
				})
				nextID++
				historyLen++
				historyBytes += int64(len(data))
			case "UpsertIndexedAttributes":
				upserts := indexedUpserts[index]
				if mutable.IndexedAttributes == nil {
					mutable.IndexedAttributes = map[string]any{}
				}
				maps.Copy(mutable.IndexedAttributes, upserts)
				data, err := json.Marshal(struct {
					IndexedAttributes            map[string]any `json:"indexed_attributes"`
					WorkflowTaskCompletedEventID int64          `json:"workflow_task_completed_event_id"`
				}{
					IndexedAttributes:            upserts,
					WorkflowTaskCompletedEventID: completedEventID,
				})
				if err != nil {
					return fmt.Errorf("execution: indexed attributes data: %w", err)
				}
				batch = append(batch, persistence.Event{
					NamespaceID: decoded.NamespaceID, WorkflowID: decoded.WorkflowID,
					RunID: decoded.RunID, EventID: nextID, Type: EventIndexedAttributesUpserted,
					Timestamp: now, Data: data,
				})
				nextID++
				historyLen++
				historyBytes += int64(len(data))
			case "RecordMarker":
				attrs := markers[index]
				data, err := json.Marshal(struct {
					MarkerName                   string            `json:"marker_name"`
					Details                      json.RawMessage   `json:"details"`
					Header                       map[string]string `json:"header"`
					Failure                      json.RawMessage   `json:"failure"`
					WorkflowTaskCompletedEventID int64             `json:"workflow_task_completed_event_id"`
				}{
					MarkerName: attrs.Name, Details: attrs.Details,
					Header: attrs.Headers, Failure: attrs.Failure,
					WorkflowTaskCompletedEventID: completedEventID,
				})
				if err != nil {
					return fmt.Errorf("execution: marker data: %w", err)
				}
				batch = append(batch, persistence.Event{
					NamespaceID: decoded.NamespaceID, WorkflowID: decoded.WorkflowID,
					RunID: decoded.RunID, EventID: nextID, Type: EventMarkerRecorded,
					Timestamp: now, Data: data,
				})
				nextID++
				historyLen++
				historyBytes += int64(len(data))
			case "UpdateResponse":
				// Applied after the command loop (acceptance
				// and completion events append in batch
				// order below, after terminal events).
			}
		}
		// UpdateResponse outcomes append after terminal events
		// (section 7.6): accepted appends UpdateAccepted and
		// records acceptance; completed appends UpdateCompleted
		// with its outcome; a rejection writes no event.
		type updateWake struct {
			updateID string
			outcome  UpdateOutcome
		}
		wakes := []updateWake{}
		for _, updateID := range updateOrder {
			for _, response := range updateResponses[updateID] {
				switch response.Outcome {
				case "accepted":
					data, marshalErr := json.Marshal(struct {
						UpdateID          string `json:"update_id"`
						AcceptedRequestID string `json:"accepted_request_message_id"`
						SequencingEventID int64  `json:"sequencing_event_id"`
					}{
						UpdateID:          updateID,
						AcceptedRequestID: updateID,
						SequencingEventID: completedEventID,
					})
					if marshalErr != nil {
						return fmt.Errorf("execution: update accepted data: %w", marshalErr)
					}
					batch = append(batch, persistence.Event{
						NamespaceID: decoded.NamespaceID, WorkflowID: decoded.WorkflowID,
						RunID: decoded.RunID, EventID: nextID, Type: EventUpdateAccepted,
						Timestamp: now, Data: data,
					})
					if mutable.AcceptedUpdates == nil {
						mutable.AcceptedUpdates = map[string]int64{}
					}
					mutable.AcceptedUpdates[updateID] = nextID
					nextID++
					historyLen++
					historyBytes += int64(len(data))
					wakes = append(wakes, updateWake{updateID: updateID, outcome: UpdateOutcome{
						Stage: UpdateStageAccepted,
					}})
				case "rejected":
					wakes = append(wakes, updateWake{updateID: updateID, outcome: UpdateOutcome{
						Stage: UpdateStageRejected, FailureData: []byte(response.Failure),
						RejectReason: string(response.Failure),
					}})
				case "completed":
					outcomeValue := json.RawMessage(response.Result)
					if len(response.Failure) > 0 {
						outcomeValue = json.RawMessage(response.Failure)
					}
					data, marshalErr := json.Marshal(struct {
						UpdateID        string          `json:"update_id"`
						AcceptedEventID int64           `json:"accepted_event_id"`
						Outcome         json.RawMessage `json:"outcome"`
					}{
						UpdateID:        updateID,
						AcceptedEventID: completedEventID,
						Outcome:         outcomeValue,
					})
					if marshalErr != nil {
						return fmt.Errorf("execution: update completed data: %w", marshalErr)
					}
					batch = append(batch, persistence.Event{
						NamespaceID: decoded.NamespaceID, WorkflowID: decoded.WorkflowID,
						RunID: decoded.RunID, EventID: nextID, Type: EventUpdateCompleted,
						Timestamp: now, Data: data,
					})
					nextID++
					historyLen++
					historyBytes += int64(len(data))
					wakes = append(wakes, updateWake{updateID: updateID, outcome: UpdateOutcome{
						Stage: UpdateStageCompleted, OutcomeData: []byte(response.Result),
						FailureData: []byte(response.Failure),
					}})
				}
			}
		}
		if len(updateResponses) > 0 {
			kept := mutable.PendingUpdates[:0]
			for _, pending := range mutable.PendingUpdates {
				if _, addressed := updateResponses[pending.UpdateID]; !addressed {
					kept = append(kept, pending)
				}
			}
			mutable.PendingUpdates = kept
			for updateID := range mutable.AcceptedUpdates {
				for _, response := range updateResponses[updateID] {
					if response.Outcome == "completed" {
						delete(mutable.AcceptedUpdates, updateID)
						if mutable.CompletedUpdates == nil {
							mutable.CompletedUpdates = map[string]bool{}
						}
						mutable.CompletedUpdates[updateID] = true
					}
				}
			}
			for _, updateID := range updateOrder {
				for _, response := range updateResponses[updateID] {
					if response.Outcome == "completed" {
						if mutable.CompletedUpdates == nil {
							mutable.CompletedUpdates = map[string]bool{}
						}
						mutable.CompletedUpdates[updateID] = true
					}
				}
			}
			// Close after acceptance: wake accepted-but-open
			// updates with AcceptedUpdateCompletedWorkflow
			// below, once closeStatus is known.
		}
		closeStatus := terminal
		// Reschedule only when this task flushed buffered
		// events or emitted commands (DECISIONS section
		// 73(4)); a zero-command completion with nothing
		// flushed parks idle (e.g. signal-blocked) instead
		// of spinning fresh tasks forever.
		willReschedule := terminal == "" && !scheduledAny && (!startedTimer || canceledTimer) && !waitingCancel &&
			(flushedCount > 0 || len(in.Commands) > 0)
		if willReschedule {
			batch = append(batch, persistence.Event{
				NamespaceID: decoded.NamespaceID, WorkflowID: decoded.WorkflowID,
				RunID: decoded.RunID, EventID: nextID, Type: EventWorkflowTaskScheduled,
				Timestamp: now, Data: []byte(`{}`),
			})
			scheduledID := nextID
			nextID++
			historyLen++
			historyBytes += 2
			if err := tx.InsertQueueTask(ctx, QueueTask{
				NamespaceID: decoded.NamespaceID, Queue: row.TaskQueue, Kind: KindWorkflow,
				WorkflowID: decoded.WorkflowID, RunID: decoded.RunID,
				ScheduledEventID: scheduledID, Attempt: state.Attempt + 1,
				Priority: 3, FairnessWeight: 1, Vtime: 0, VisibleAt: now,
			}); err != nil {
				return err
			}
			if err := tx.RecordQueueEvent(ctx, QueueEvent{
				NamespaceID: decoded.NamespaceID, Queue: row.TaskQueue, Kind: KindWorkflow,
				Event: "add", At: now,
			}); err != nil {
				return err
			}
		} else if terminal == "" && !scheduledAny && (mutable.BufferedQuery != nil || len(mutable.PendingUpdates) > 0) {
			// A buffered query needs a carrier task once
			// this task completes (section 7.6 dispatch
			// after completion); nothing else schedules one.
			batch = append(batch, persistence.Event{
				NamespaceID: decoded.NamespaceID, WorkflowID: decoded.WorkflowID,
				RunID: decoded.RunID, EventID: nextID, Type: EventWorkflowTaskScheduled,
				Timestamp: now, Data: []byte(`{}`),
			})
			scheduledID := nextID
			nextID++
			historyLen++
			historyBytes += 2
			if err := tx.InsertQueueTask(ctx, QueueTask{
				NamespaceID: decoded.NamespaceID, Queue: row.TaskQueue, Kind: KindWorkflow,
				WorkflowID: decoded.WorkflowID, RunID: decoded.RunID,
				ScheduledEventID: scheduledID, Attempt: 1,
				Priority: 3, FairnessWeight: 1, Vtime: 0, VisibleAt: now,
			}); err != nil {
				return err
			}
			if err := tx.RecordQueueEvent(ctx, QueueEvent{
				NamespaceID: decoded.NamespaceID, Queue: row.TaskQueue, Kind: KindWorkflow,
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
			row.State = StateClosed
			row.Status = closeStatus
			row.CloseTime = &now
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
		var closeTimePtr *time.Time
		if closeStatus != "" {
			closeTimePtr = &now
		}
		if err := s.SyncCatalog(ctx, tx, CatalogKey{
			NamespaceID: decoded.NamespaceID, RunID: decoded.RunID,
		}, historyLen, historyBytes, closeStatus, closeTimePtr); err != nil {
			return err
		}
		// Annotations/indexed attributes ride the same
		// transaction (section 7.6): rewrite the catalog
		// columns from mutable state when this batch touched
		// them (X07).
		if len(annotationMods) > 0 || len(indexedUpserts) > 0 {
			catalog, err := tx.LockCatalog(ctx, CatalogKey{
				NamespaceID: decoded.NamespaceID, RunID: decoded.RunID,
			})
			if err == nil {
				if len(annotationMods) > 0 {
					encoded, merr := json.Marshal(mutable.Annotations)
					if merr != nil {
						return fmt.Errorf("execution: catalog annotations: %w", merr)
					}
					catalog.Annotations = encoded
				}
				if len(indexedUpserts) > 0 {
					encoded, merr := json.Marshal(mutable.IndexedAttributes)
					if merr != nil {
						return fmt.Errorf("execution: catalog indexed attributes: %w", merr)
					}
					catalog.IndexedAttributes = encoded
				}
				if err := tx.UpdateCatalog(ctx, catalog); err != nil {
					return fmt.Errorf("execution: catalog upsert update: %w", err)
				}
			} else if !errors.Is(err, persistence.ErrNoRows) {
				return fmt.Errorf("execution: lock catalog for upsert: %w", err)
			}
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
					RunID: decoded.RunID, State: StateClosed, Status: closeStatus,
				}); err != nil {
					return err
				}
			}
			// Accepted-but-open updates close with the
			// workflow (section 7.6): terminal outcome
			// AcceptedUpdateCompletedWorkflow. Accepted in
			// this very batch and completed in it already
			// resolved above; pending-unanswered updates
			// resolve not-found.
			for _, wake := range wakes {
				s.WakeUpdate(wake.updateID, wake.outcome)
			}
			for updateID := range mutable.AcceptedUpdates {
				s.WakeUpdate(updateID, UpdateOutcome{
					Stage:       UpdateStageCompleted,
					FailureData: []byte(`{"type":"AcceptedUpdateCompletedWorkflow","message":"workflow closed after update acceptance"}`),
				})
			}
			for _, pending := range mutable.PendingUpdates {
				s.WakeUpdate(pending.UpdateID, UpdateOutcome{
					Stage:        UpdateStageRejected,
					RejectReason: fmt.Sprintf("execution: %s", ErrUpdateNotFound),
				})
			}
			return nil
		}
		for _, wake := range wakes {
			s.WakeUpdate(wake.updateID, wake.outcome)
		}
		if err := tx.NotifyTasks(ctx, row.TaskQueue); err != nil {
			return err
		}
		for queue := range notifyQueues {
			if err := tx.NotifyTasks(ctx, queue); err != nil {
				return err
			}
		}
		return nil
	})
}
