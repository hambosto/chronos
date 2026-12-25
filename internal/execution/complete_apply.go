package execution

import (
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"maps"
	"slices"
	"time"

	"github.com/hambosto/chronos/internal/persistence"
)

// ApplyCommands applies one validated completion batch's
// non-update commands in order inside the caller's transaction
// (section 7.2 step 4): activity schedule/cancel, timer
// start/cancel, terminal close events, annotations, indexed
// attributes and markers append to batch while mutable state
// folds each effect. UpdateResponse outcomes apply separately
// after terminal events (ApplyUpdateResponses). Returns the
// extended batch, next event ID, history counters and the set of
// activity queues to notify. The caller holds the execution lock
// and validated the batch (ValidateCommands); queue/timer rows
// insert in the same transaction.
func (s *Service) ApplyCommands(ctx context.Context, txn *Transaction, row *Execution, mutable *MutableState, commands []Command, validated *ValidatedCommands, batch []persistence.Event, nextID, historyLen, historyBytes int64, now time.Time, completedEventID int64) ([]persistence.Event, int64, int64, int64, map[string]bool, error) { //nolint:gocritic // batch-threading carrier: batch+counters+notify set thread through completion steps (§18a.6); a result struct would churn every caller for no behavior gain
	notifyQueues := map[string]bool{}
	for index, command := range commands {
		switch command.Kind {
		case CommandScheduleActivity:
			attrs := validated.Schedules[index]
			data, err := json.Marshal(struct {
				Header                       map[string]string `json:"header"`
				RetryPolicy                  *RetryPolicyState `json:"retry_policy"`
				ActivityID                   string            `json:"activity_id"`
				ActivityType                 string            `json:"activity_type"`
				TaskQueue                    string            `json:"task_queue"`
				Input                        jsontext.Value    `json:"input"`
				ScheduleToStartTimeoutNs     int64             `json:"schedule_to_start_timeout_ns"`
				StartToCloseTimeoutNs        int64             `json:"start_to_close_timeout_ns"`
				ScheduleToCloseTimeoutNs     int64             `json:"schedule_to_close_timeout_ns"`
				HeartbeatTimeoutNs           int64             `json:"heartbeat_timeout_ns"`
				WorkflowTaskCompletedEventID int64             `json:"workflow_task_completed_event_id"`
				Priority                     int16             `json:"priority"`
			}{
				ActivityID:                   attrs.ActivityID,
				ActivityType:                 attrs.ActivityType,
				TaskQueue:                    attrs.TaskQueue,
				Header:                       attrs.Headers,
				Input:                        attrs.Input,
				ScheduleToStartTimeoutNs:     attrs.ScheduleToStartNs,
				StartToCloseTimeoutNs:        attrs.StartToCloseNs,
				ScheduleToCloseTimeoutNs:     attrs.ScheduleToCloseNs,
				HeartbeatTimeoutNs:           attrs.HeartbeatTimeoutNs,
				RetryPolicy:                  attrs.RetryPolicy,
				WorkflowTaskCompletedEventID: completedEventID,
				Priority:                     attrs.Priority,
			}, json.Deterministic(true))
			if err != nil {
				return nil, 0, 0, 0, nil, fmt.Errorf("execution: scheduled data: %w", err)
			}
			scheduledID := nextID
			batch = append(batch, persistence.Event{
				NamespaceID: row.NamespaceID,
				WorkflowID:  row.WorkflowID,
				RunID:       row.RunID,
				EventID:     nextID,
				Type:        EventActivityScheduled,
				Timestamp:   now,
				Data:        data,
			})
			nextID++
			historyLen++
			historyBytes += int64(len(data))
			if err := txn.WorkflowTasks.InsertQueueTask(ctx, &QueueTask{
				NamespaceID:      row.NamespaceID,
				Queue:            attrs.TaskQueue,
				Kind:             KindActivity,
				WorkflowID:       row.WorkflowID,
				RunID:            row.RunID,
				ScheduledEventID: scheduledID,
				Attempt:          1,
				Priority:         MaxTaskPriority - attrs.Priority,
				FairnessWeight:   1,
				Vtime:            0,
				VisibleAt:        now,
			}); err != nil {
				return nil, 0, 0, 0, nil, fmt.Errorf("apply commands: %w", err)
			}
			if err := txn.Observer.RecordQueueEvent(ctx, &QueueEvent{
				NamespaceID: row.NamespaceID,
				Queue:       attrs.TaskQueue,
				Kind:        KindActivity,
				Event:       QueueEventAdd,
				At:          now,
			}); err != nil {
				return nil, 0, 0, 0, nil, fmt.Errorf("apply commands: %w", err)
			}
			if mutable.Activities == nil {
				mutable.Activities = map[string]*ActivityState{}
			}
			attemptOne := int32(1)
			scheduledState := &ActivityState{
				ID:                      attrs.ActivityID,
				Type:                    attrs.ActivityType,
				TaskQueue:               attrs.TaskQueue,
				Input:                   attrs.Input,
				Headers:                 attrs.Headers,
				ScheduledEventID:        scheduledID,
				WorkflowTaskCompletedID: completedEventID,
				Attempt:                 attemptOne,
				Status:                  ActivityStatusScheduled,
				Priority:                attrs.Priority,
				ScheduleToStartNs:       attrs.ScheduleToStartNs,
				StartToCloseNs:          attrs.StartToCloseNs,
				ScheduleToCloseNs:       attrs.ScheduleToCloseNs,
				HeartbeatTimeoutNs:      attrs.HeartbeatTimeoutNs,
				RetryPolicy:             attrs.RetryPolicy,
			}
			mutable.Activities[attrs.ActivityID] = scheduledState
			if attrs.ScheduleToStartNs > 0 {
				if err := txn.Timers.InsertTimer(ctx, &Timer{
					NamespaceID: row.NamespaceID,
					WorkflowID:  row.WorkflowID,
					RunID:       row.RunID,
					Kind:        TimerActivityScheduleToStart,
					FireAt:      now.Add(time.Duration(attrs.ScheduleToStartNs)),
					EventID:     &scheduledID,
					Attempt:     &attemptOne,
					Version:     0,
					Payload:     scheduledState.TimerPayload(),
				}); err != nil {
					return nil, 0, 0, 0, nil, fmt.Errorf("apply commands: %w", err)
				}
			}
			if attrs.ScheduleToCloseNs > 0 {
				if err := txn.Timers.InsertTimer(ctx, &Timer{
					NamespaceID: row.NamespaceID,
					WorkflowID:  row.WorkflowID,
					RunID:       row.RunID,
					Kind:        TimerActivityScheduleToClose,
					FireAt:      now.Add(time.Duration(attrs.ScheduleToCloseNs)),
					EventID:     &scheduledID,
					Attempt:     &attemptOne,
					Version:     0,
					Payload:     scheduledState.TimerPayload(),
				}); err != nil {
					return nil, 0, 0, 0, nil, fmt.Errorf("apply commands: %w", err)
				}
			}
			notifyQueues[attrs.TaskQueue] = true
		case CommandRequestCancelActivity:
			attrs := validated.Cancels[index]
			target, _, found := mutable.ActivityByScheduled(attrs.ScheduledEventID)
			if !found && attrs.ActivityID != "" {
				target, found = mutable.Activities[attrs.ActivityID]
			}
			if found {
				data, err := json.Marshal(map[string]any{
					ScheduledEventIDKey:             target.ScheduledEventID,
					WorkflowTaskCompletedEventIDKey: completedEventID,
				}, json.Deterministic(true))
				if err != nil {
					return nil, 0, 0, 0, nil, fmt.Errorf("execution: cancel requested data: %w", err)
				}
				if !target.CancelRequested {
					batch = append(batch, persistence.Event{
						NamespaceID: row.NamespaceID,
						WorkflowID:  row.WorkflowID,
						RunID:       row.RunID,
						EventID:     nextID,
						Type:        EventActivityCancelRequested,
						Timestamp:   now,
						Data:        data,
					})
					target.CancelRequested = true
					target.LatestCancelRequestedID = nextID
					nextID++
					historyLen++
					historyBytes += int64(len(data))
				}
			}
		case CommandStartTimer:
			attrs := validated.Timers[index]
			data, err := json.Marshal(struct {
				TimerID                      string `json:"timer_id"`
				StartToFireTimeoutNs         int64  `json:"start_to_fire_timeout_ns"`
				WorkflowTaskCompletedEventID int64  `json:"workflow_task_completed_event_id"`
			}{
				TimerID:                      attrs.TimerID,
				StartToFireTimeoutNs:         attrs.StartToFireNs,
				WorkflowTaskCompletedEventID: completedEventID,
			}, json.Deterministic(true))
			if err != nil {
				return nil, 0, 0, 0, nil, fmt.Errorf("execution: timer started data: %w", err)
			}
			startedID := nextID
			batch = append(batch, persistence.Event{
				NamespaceID: row.NamespaceID,
				WorkflowID:  row.WorkflowID,
				RunID:       row.RunID,
				EventID:     nextID,
				Type:        EventTimerStarted,
				Timestamp:   now,
				Data:        data,
			})
			nextID++
			historyLen++
			historyBytes += int64(len(data))
			if mutable.Timers == nil {
				mutable.Timers = map[string]*TimerState{}
			}
			startedState := &TimerState{
				ID:                      attrs.TimerID,
				ScheduledEventID:        startedID,
				WorkflowTaskCompletedID: completedEventID,
				StartToFireNs:           attrs.StartToFireNs,
			}
			mutable.Timers[attrs.TimerID] = startedState
			if err := txn.Timers.InsertTimer(ctx, &Timer{
				NamespaceID: row.NamespaceID,
				WorkflowID:  row.WorkflowID,
				RunID:       row.RunID,
				Kind:        TimerUser,
				FireAt:      now.Add(time.Duration(attrs.StartToFireNs)),
				EventID:     &startedID,
				Payload:     startedState.TimerPayload(),
			}); err != nil {
				return nil, 0, 0, 0, nil, fmt.Errorf("apply commands: %w", err)
			}
		case CommandCancelTimer:
			attrs := validated.TimerCancels[index]
			target := mutable.Timers[attrs.TimerID]
			data, err := json.Marshal(map[string]any{
				TimerIDKey:                      attrs.TimerID,
				StartedEventIDKey:               target.ScheduledEventID,
				WorkflowTaskCompletedEventIDKey: completedEventID,
				IdentityKey:                     mutable.Identity,
			}, json.Deterministic(true))
			if err != nil {
				return nil, 0, 0, 0, nil, fmt.Errorf("execution: timer canceled data: %w", err)
			}
			batch = append(batch, persistence.Event{
				NamespaceID: row.NamespaceID,
				WorkflowID:  row.WorkflowID,
				RunID:       row.RunID,
				EventID:     nextID,
				Type:        EventTimerCanceled,
				Timestamp:   now,
				Data:        data,
			})
			nextID++
			historyLen++
			historyBytes += int64(len(data))
			if err := txn.Timers.DeleteTimerByScheduledKind(ctx, Key{
				NamespaceID: row.NamespaceID,
				WorkflowID:  row.WorkflowID,
				RunID:       row.RunID,
			}, target.ScheduledEventID, TimerUser); err != nil {
				return nil, 0, 0, 0, nil, fmt.Errorf("apply commands: %w", err)
			}
			delete(mutable.Timers, attrs.TimerID)
		case CommandCompleteWorkflow:
			data, err := json.Marshal(map[string]any{ResultKey: command.Result}, json.Deterministic(true))
			if err != nil {
				return nil, 0, 0, 0, nil, fmt.Errorf("execution: completed data: %w", err)
			}
			batch = append(batch, persistence.Event{
				NamespaceID: row.NamespaceID,
				WorkflowID:  row.WorkflowID,
				RunID:       row.RunID,
				EventID:     nextID,
				Type:        EventWorkflowExecutionCompleted,
				Timestamp:   now,
				Data:        data,
			})
			nextID++
			historyLen++
			historyBytes += int64(len(data))
		case CommandFailWorkflow:
			data, err := json.Marshal(map[string]any{FailureKey: command.Failure}, json.Deterministic(true))
			if err != nil {
				return nil, 0, 0, 0, nil, fmt.Errorf("execution: failed data: %w", err)
			}
			batch = append(batch, persistence.Event{
				NamespaceID: row.NamespaceID,
				WorkflowID:  row.WorkflowID,
				RunID:       row.RunID,
				EventID:     nextID,
				Type:        EventWorkflowExecutionFailed,
				Timestamp:   now,
				Data:        data,
			})
			nextID++
			historyLen++
			historyBytes += int64(len(data))
		case CommandCancelWorkflow:
			batch = append(batch, persistence.Event{
				NamespaceID: row.NamespaceID,
				WorkflowID:  row.WorkflowID,
				RunID:       row.RunID,
				EventID:     nextID,
				Type:        EventWorkflowExecutionCanceled,
				Timestamp:   now,
				Data:        []byte(`{}`),
			})
			nextID++
			historyLen++
			historyBytes += int64(len("{}"))
		case CommandModifyAnnotations:
			mods := validated.AnnotationMods[index]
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
			}{UpsertedAnnotations: mods}, json.Deterministic(true))
			if err != nil {
				return nil, 0, 0, 0, nil, fmt.Errorf("execution: annotations data: %w", err)
			}
			batch = append(batch, persistence.Event{
				NamespaceID: row.NamespaceID,
				WorkflowID:  row.WorkflowID,
				RunID:       row.RunID,
				EventID:     nextID,
				Type:        EventAnnotationsModified,
				Timestamp:   now,
				Data:        data,
			})
			nextID++
			historyLen++
			historyBytes += int64(len(data))
		case CommandUpsertIndexedAttributes:
			upserts := validated.IndexedUpserts[index]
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
			}, json.Deterministic(true))
			if err != nil {
				return nil, 0, 0, 0, nil, fmt.Errorf("execution: indexed attributes data: %w", err)
			}
			batch = append(batch, persistence.Event{
				NamespaceID: row.NamespaceID,
				WorkflowID:  row.WorkflowID,
				RunID:       row.RunID,
				EventID:     nextID,
				Type:        EventIndexedAttributesUpserted,
				Timestamp:   now,
				Data:        data,
			})
			nextID++
			historyLen++
			historyBytes += int64(len(data))
		case CommandRecordMarker:
			attrs := validated.Markers[index]
			data, err := json.Marshal(struct {
				MarkerName                   string            `json:"marker_name"`
				Details                      jsontext.Value    `json:"details"`
				Header                       map[string]string `json:"header"`
				Failure                      jsontext.Value    `json:"failure"`
				WorkflowTaskCompletedEventID int64             `json:"workflow_task_completed_event_id"`
			}{
				MarkerName:                   attrs.Name,
				Details:                      attrs.Details,
				Header:                       attrs.Headers,
				Failure:                      attrs.Failure,
				WorkflowTaskCompletedEventID: completedEventID,
			}, json.Deterministic(true))
			if err != nil {
				return nil, 0, 0, 0, nil, fmt.Errorf("execution: marker data: %w", err)
			}
			batch = append(batch, persistence.Event{
				NamespaceID: row.NamespaceID,
				WorkflowID:  row.WorkflowID,
				RunID:       row.RunID,
				EventID:     nextID,
				Type:        EventMarkerRecorded,
				Timestamp:   now,
				Data:        data,
			})
			nextID++
			historyLen++
			historyBytes += int64(len(data))
		case CommandUpdateResponse:
			// Applied after the command loop by
			// ApplyUpdateResponses (acceptance and
			// completion events append after terminal
			// events, section 7.6).
		}
	}
	return batch, nextID, historyLen, historyBytes, notifyQueues, nil
}

// ApplyUpdateResponses appends validated UpdateResponse outcomes
// after terminal events (section 7.6): accepted appends
// UpdateAccepted and records acceptance; completed appends
// UpdateCompleted with its outcome; a rejection writes no event
// (the error rides the waiter only). Outcomes queue into
// wakeIDs/wakeOutcomes for the caller to fire after commit
// (DECISIONS section 74). Pending updates the batch addressed
// leave mutable state; completed ones record for dedupe.
func (s *Service) ApplyUpdateResponses(row *Execution, mutable *MutableState, validated *ValidatedCommands, batch []persistence.Event, nextID, historyLen, historyBytes int64, now time.Time, completedEventID int64, wakeIDs *[]string, wakeOutcomes *[]UpdateOutcome) (outBatch []persistence.Event, outNextID, outHistoryLen, outHistoryBytes int64, err error) {
	for _, updateID := range validated.UpdateOrder {
		for _, response := range validated.UpdateResponses[updateID] {
			switch response.Outcome {
			case UpdateStageAccepted:
				data, marshalErr := json.Marshal(struct {
					UpdateID          string `json:"update_id"`
					AcceptedRequestID string `json:"accepted_request_message_id"`
					SequencingEventID int64  `json:"sequencing_event_id"`
				}{
					UpdateID:          updateID,
					AcceptedRequestID: updateID,
					SequencingEventID: completedEventID,
				}, json.Deterministic(true))
				if marshalErr != nil {
					return nil, 0, 0, 0, fmt.Errorf("execution: update accepted data: %w", marshalErr)
				}
				batch = append(batch, persistence.Event{
					NamespaceID: row.NamespaceID,
					WorkflowID:  row.WorkflowID,
					RunID:       row.RunID,
					EventID:     nextID,
					Type:        EventUpdateAccepted,
					Timestamp:   now,
					Data:        data,
				})
				if mutable.AcceptedUpdates == nil {
					mutable.AcceptedUpdates = map[string]int64{}
				}
				mutable.AcceptedUpdates[updateID] = nextID
				nextID++
				historyLen++
				historyBytes += int64(len(data))
				*wakeIDs = append(*wakeIDs, updateID)
				*wakeOutcomes = append(*wakeOutcomes, UpdateOutcome{
					Stage: UpdateStageAccepted,
				})
			case UpdateStageRejected:
				*wakeIDs = append(*wakeIDs, updateID)
				*wakeOutcomes = append(*wakeOutcomes, UpdateOutcome{
					Stage:        UpdateStageRejected,
					FailureData:  []byte(response.Failure),
					RejectReason: string(response.Failure),
				})
			case StatusCompleted:
				outcomeValue := response.Result
				if len(response.Failure) > 0 {
					outcomeValue = response.Failure
				}
				data, marshalErr := json.Marshal(struct {
					UpdateID        string         `json:"update_id"`
					Outcome         jsontext.Value `json:"outcome"`
					AcceptedEventID int64          `json:"accepted_event_id"`
				}{
					UpdateID:        updateID,
					AcceptedEventID: completedEventID,
					Outcome:         outcomeValue,
				}, json.Deterministic(true))
				if marshalErr != nil {
					return nil, 0, 0, 0, fmt.Errorf("execution: update completed data: %w", marshalErr)
				}
				batch = append(batch, persistence.Event{
					NamespaceID: row.NamespaceID,
					WorkflowID:  row.WorkflowID,
					RunID:       row.RunID,
					EventID:     nextID,
					Type:        EventUpdateCompleted,
					Timestamp:   now,
					Data:        data,
				})
				nextID++
				historyLen++
				historyBytes += int64(len(data))
				*wakeIDs = append(*wakeIDs, updateID)
				*wakeOutcomes = append(*wakeOutcomes, UpdateOutcome{
					Stage:       UpdateStageCompleted,
					OutcomeData: []byte(response.Result),
					FailureData: []byte(response.Failure),
				})
			}
		}
	}
	if len(validated.UpdateResponses) > 0 {
		mutable.PendingUpdates = slices.DeleteFunc(mutable.PendingUpdates, func(p PendingUpdate) bool {
			_, addressed := validated.UpdateResponses[p.UpdateID]
			return addressed
		})
		for updateID := range mutable.AcceptedUpdates {
			for _, response := range validated.UpdateResponses[updateID] {
				if response.Outcome == StatusCompleted {
					delete(mutable.AcceptedUpdates, updateID)
					if mutable.CompletedUpdates == nil {
						mutable.CompletedUpdates = map[string]bool{}
					}
					mutable.CompletedUpdates[updateID] = true
				}
			}
		}
		for _, updateID := range validated.UpdateOrder {
			for _, response := range validated.UpdateResponses[updateID] {
				if response.Outcome == StatusCompleted {
					if mutable.CompletedUpdates == nil {
						mutable.CompletedUpdates = map[string]bool{}
					}
					mutable.CompletedUpdates[updateID] = true
				}
			}
		}
		// Close after acceptance: wake accepted-but-open
		// updates with AcceptedUpdateCompletedWorkflow in
		// ResolveAfterComplete, once closeStatus is known.
	}
	return batch, nextID, historyLen, historyBytes, nil
}
