package worker

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"os"
	"slices"
	"sync"
	"time"

	"github.com/hambosto/chronos/sdk/client"
	"github.com/hambosto/chronos/sdk/converter"
	"github.com/hambosto/chronos/sdk/workflow"
)

// ErrNonDeterminism reports replay producing a command that does
// not match the next command-producing recorded event (section
// 7.3): the error names the event and the mismatch.
var ErrNonDeterminism = errors.New("worker: non-determinism detected")

// ErrHistoryExhausted reports replay needing more history than
// the recording holds (the workflow blocked on an unrecorded
// result — in live execution that is the normal task boundary).
var ErrHistoryExhausted = errors.New("worker: replay history exhausted")

// ErrUnknownWorkflow reports replay of an unregistered type.
var ErrUnknownWorkflow = errors.New("worker: unknown workflow for replay")

// ReplayEvent is one recorded history event for replay (corpus
// JSON shape, DECISIONS section 65): event_id, type, data object,
// and RFC3339 event_time.
type ReplayEvent struct {
	EventTime time.Time      `json:"event_time"`
	Type      string         `json:"type"`
	Data      jsontext.Value `json:"data"`
	EventID   int64          `json:"event_id"`
}

// WorkflowReplayer replays recorded histories against registered
// workflow functions (section 9.3): deterministic random/time
// sources (event times) and recorded-result feeding with
// command/event matching (section 7.3). Replay failures name the
// event and the mismatch.
type WorkflowReplayer struct {
	workflows map[string]WorkflowFunc
	mu        sync.Mutex
}

// NewWorkflowReplayer constructs an empty replayer.
func NewWorkflowReplayer() *WorkflowReplayer {
	return &WorkflowReplayer{workflows: map[string]WorkflowFunc{}}
}

// RegisterWorkflow registers fn under name for replay.
func (r *WorkflowReplayer) RegisterWorkflow(name string, workflowFunc WorkflowFunc) error {
	if workflowFunc == nil || name == "" {
		return ErrWorkflowFunctionRequired
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, exists := r.workflows[name]; exists {
		return fmt.Errorf("worker: %s: %w", name, ErrDuplicateWorkflow)
	}
	r.workflows[name] = workflowFunc
	return nil
}

// ReplayWorkflowHistoryFromJSONFile loads a corpus history file
// (test/conformance/testdata/replay/*.json, DECISIONS section 65)
// and replays it.
func (r *WorkflowReplayer) ReplayWorkflowHistoryFromJSONFile(ctx context.Context, path string) error {
	data, err := os.ReadFile(path) //nolint:gosec // path is the caller's corpus file (CI replay entry)
	if err != nil {
		return fmt.Errorf("worker: read history file: %w", err)
	}
	return r.ReplayWorkflowHistory(ctx, data)
}

// ReplayWorkflowHistory replays one JSON history document:
// {"workflow_type":"...","events":[...]}. It runs the registered
// function against recorded results; every emitted command must
// match the next command-producing event or replay fails with
// ErrNonDeterminism naming both sides (section 7.3). A workflow
// that blocks past the recording ends with ErrHistoryExhausted
// (the live task boundary) rather than a mismatch.
func (r *WorkflowReplayer) ReplayWorkflowHistory(ctx context.Context, historyJSON []byte) error {
	if ctx == nil {
		return ErrContextRequired
	}
	var document struct {
		WorkflowType string        `json:"workflow_type"`
		WorkflowID   string        `json:"workflow_id"`
		Events       []ReplayEvent `json:"events"`
	}
	if err := json.Unmarshal(historyJSON, &document); err != nil {
		return fmt.Errorf("worker: decode replay history: %w", err)
	}
	r.mu.Lock()
	workflowFunc, ok := r.workflows[document.WorkflowType]
	r.mu.Unlock()
	if !ok {
		return fmt.Errorf("worker: %s: %w", document.WorkflowType, ErrUnknownWorkflow)
	}
	slices.SortFunc(document.Events, func(a, b ReplayEvent) int {
		return cmp.Compare(a.EventID, b.EventID)
	})
	replay := &ReplayRun{
		events: document.Events,
		cursor: 0,
	}
	// Input comes from the ExecutionStarted event when present.
	var input any
	for _, event := range document.Events {
		if event.Type == EventExecutionStarted {
			var attrs map[string]any
			if err := json.Unmarshal(event.Data, &attrs); err == nil {
				input = attrs["input"]
			}
			break
		}
	}
	now := time.Time{}
	if len(document.Events) > 0 {
		now = document.Events[0].EventTime
	}
	sched := workflow.NewScheduler(workflow.ExecutionInfo{
		WorkflowID:   document.WorkflowID,
		WorkflowType: document.WorkflowType,
	}, now)
	recordedEvents := make([]client.HistoryEvent, 0, len(document.Events))
	for _, event := range document.Events {
		recordedEvents = append(recordedEvents, client.HistoryEvent{
			EventID: event.EventID,
			Type:    event.Type,
			Data:    converter.Payload{Data: event.Data},
		})
	}
	sched.SetRecordedActivities(r.RecordedActivitiesFromHistory(recordedEvents))
	sched.SetRecordedTimers(r.RecordedTimersFromHistory(recordedEvents))
	sched.SetRecordedSignals(r.RecordedSignalsFromHistory(recordedEvents))
	sched.SetRecordedMarkers(r.RecordedMarkersFromHistory(recordedEvents))
	sched.SetRecordedChildren(r.RecordedChildrenFromHistory(recordedEvents))
	sched.SetRecordedExternals(r.RecordedExternalsFromHistory(recordedEvents))
	var result any
	var runErr error
	returned := false
	sched.Spawn(func(wctx workflow.Context) {
		result, runErr = workflowFunc(wctx, input)
		returned = !sched.BoundaryReached()
	})
	if err := sched.RunToBoundary(ctx); err != nil {
		return fmt.Errorf("replay workflow history: %w", err)
	}
	if sched.BoundaryReached() {
		runErr = nil
	}
	if runErr != nil {
		// A workflow error that matches a recorded failure
		// event is deterministic replay; anything else is a
		// mismatch against the recorded outcome.
		return replay.CheckTerminal(fmt.Sprintf("workflow returned error: %v", runErr))
	}
	if returned && sched.UnconsumedActivities() > 0 {
		return fmt.Errorf("worker: %d recorded activities never reached by replayed code: %w",
			sched.UnconsumedActivities(), ErrNonDeterminism)
	}
	if returned && sched.UnconsumedTimers() > 0 {
		return fmt.Errorf("worker: %d recorded timers never reached by replayed code: %w",
			sched.UnconsumedTimers(), ErrNonDeterminism)
	}
	return replay.CheckComplete(result)
}

// RecordedActivitiesFromHistory folds history events into the
// recorded-activity feeding list (section 7.3): schedules in
// order, terminal outcomes attached by scheduled event. Shared
// by live task execution and replay (the replayer owns the
// feeding rule; the worker borrows it per task).
func (r *WorkflowReplayer) RecordedActivitiesFromHistory(events []client.HistoryEvent) []workflow.RecordedActivity {
	out := []workflow.RecordedActivity{}
	positions := map[int64]int{}
	for _, event := range events {
		switch event.Type {
		case "ActivityScheduled":
			var attrs struct {
				ActivityID   string `json:"activity_id"`
				ActivityType string `json:"activity_type"`
			}
			if err := json.Unmarshal(event.Data.Data, &attrs); err != nil {
				continue
			}
			positions[event.EventID] = len(out)
			out = append(out, workflow.RecordedActivity{
				ScheduledEventID: event.EventID,
				ActivityID:       attrs.ActivityID,
				ActivityType:     attrs.ActivityType,
			})
		case "ActivityCompleted":
			var attrs struct {
				Result           jsontext.Value `json:"result"`
				ScheduledEventID int64          `json:"scheduled_event_id"`
			}
			if err := json.Unmarshal(event.Data.Data, &attrs); err != nil {
				continue
			}
			if index, ok := positions[attrs.ScheduledEventID]; ok {
				out[index].HasResult = true
				out[index].Result = attrs.Result
			}
		case "ActivityFailed", EventActivityTimedOut:
			var attrs struct {
				RetryState       string         `json:"retry_state"`
				Failure          jsontext.Value `json:"failure"`
				ScheduledEventID int64          `json:"scheduled_event_id"`
			}
			if err := json.Unmarshal(event.Data.Data, &attrs); err != nil {
				continue
			}
			if index, ok := positions[attrs.ScheduledEventID]; ok {
				out[index].Failure = attrs.Failure
				out[index].RetryState = attrs.RetryState
				out[index].TimedOut = event.Type == EventActivityTimedOut
				var failureAttrs struct {
					Kind string `json:"kind"`
				}
				if err := json.Unmarshal(attrs.Failure, &failureAttrs); err == nil {
					out[index].TimeoutKind = failureAttrs.Kind
				}
			}
		case "ActivityCanceled":
			var attrs struct {
				Details          jsontext.Value `json:"details"`
				ScheduledEventID int64          `json:"scheduled_event_id"`
			}
			if err := json.Unmarshal(event.Data.Data, &attrs); err != nil {
				continue
			}
			if index, ok := positions[attrs.ScheduledEventID]; ok {
				out[index].Canceled = true
				out[index].Failure = attrs.Details
			}
		}
	}
	return out
}

// RecordedTimersFromHistory folds history events into the
// recorded-timer feeding list (section 7.3): starts in order,
// fired/canceled outcomes attached by started event. Shared
// by live task execution and replay.
func (r *WorkflowReplayer) RecordedTimersFromHistory(events []client.HistoryEvent) []workflow.RecordedTimer {
	out := []workflow.RecordedTimer{}
	positions := map[int64]int{}
	for _, event := range events {
		switch event.Type {
		case "TimerStarted":
			var attrs struct {
				TimerID       string `json:"timer_id"`
				StartToFireNs int64  `json:"start_to_fire_timeout_ns"`
			}
			if err := json.Unmarshal(event.Data.Data, &attrs); err != nil {
				continue
			}
			positions[event.EventID] = len(out)
			out = append(out, workflow.RecordedTimer{
				StartedEventID: event.EventID,
				TimerID:        attrs.TimerID,
				StartToFireNs:  attrs.StartToFireNs,
			})
		case EventTimerFired, EventTimerCanceled:
			var attrs struct {
				TimerID        string `json:"timer_id"`
				StartedEventID int64  `json:"started_event_id"`
			}
			if err := json.Unmarshal(event.Data.Data, &attrs); err != nil {
				continue
			}
			if index, ok := positions[attrs.StartedEventID]; ok {
				out[index].Fired = event.Type == EventTimerFired
				out[index].Canceled = event.Type == EventTimerCanceled
			}
		}
	}
	return out
}

// RecordedSignalsFromHistory folds Signaled events into the
// recorded-signal feeding list (section 7.6): every signal
// in arrival order. Shared by live task execution and
// replay.
func (r *WorkflowReplayer) RecordedSignalsFromHistory(events []client.HistoryEvent) []workflow.RecordedSignal {
	out := []workflow.RecordedSignal{}
	for _, event := range events {
		if event.Type != "Signaled" {
			continue
		}
		var attrs struct {
			Name  string         `json:"name"`
			Input jsontext.Value `json:"input"`
		}
		if err := json.Unmarshal(event.Data.Data, &attrs); err != nil {
			continue
		}
		out = append(out, workflow.RecordedSignal{
			EventID: event.EventID,
			Name:    attrs.Name,
			Input:   []byte(attrs.Input),
		})
	}
	return out
}

// RecordedMarkersFromHistory folds MarkerRecorded events
// into the recorded-marker feeding list (section 7.3).
// Shared by live task execution and replay.
func (r *WorkflowReplayer) RecordedMarkersFromHistory(events []client.HistoryEvent) []workflow.RecordedMarker {
	out := []workflow.RecordedMarker{}
	for _, event := range events {
		if event.Type != "MarkerRecorded" {
			continue
		}
		var attrs struct {
			MarkerName string         `json:"marker_name"`
			Details    jsontext.Value `json:"details"`
			Failure    jsontext.Value `json:"failure"`
		}
		if err := json.Unmarshal(event.Data.Data, &attrs); err != nil {
			continue
		}
		out = append(out, workflow.RecordedMarker{
			EventID: event.EventID,
			Key:     attrs.MarkerName,
			Name:    attrs.MarkerName,
			Details: []byte(attrs.Details),
			Failure: []byte(attrs.Failure),
		})
	}
	return out
}

// RecordedChildrenFromHistory folds child events into the
// recorded-child feeding list (section 7.3): initiations in
// order, started/failed/terminal outcomes attached by
// initiated event. Shared by live task execution and replay.
func (r *WorkflowReplayer) RecordedChildrenFromHistory(events []client.HistoryEvent) []workflow.RecordedChild {
	out := []workflow.RecordedChild{}
	positions := map[int64]int{}
	for _, event := range events {
		switch event.Type {
		case "ChildWorkflowStartInitiated":
			var attrs struct {
				WorkflowID   string `json:"workflow_id"`
				WorkflowType string `json:"workflow_type"`
			}
			if err := json.Unmarshal(event.Data.Data, &attrs); err != nil {
				continue
			}
			positions[event.EventID] = len(out)
			out = append(out, workflow.RecordedChild{
				WorkflowID:       attrs.WorkflowID,
				WorkflowType:     attrs.WorkflowType,
				InitiatedEventID: event.EventID,
			})
		case "ChildWorkflowStarted":
			var attrs struct {
				RunID            string `json:"run_id"`
				InitiatedEventID int64  `json:"initiated_event_id"`
				StartedEventID   int64  `json:"started_event_id"`
			}
			if err := json.Unmarshal(event.Data.Data, &attrs); err != nil {
				continue
			}
			if index, ok := positions[attrs.InitiatedEventID]; ok {
				out[index].Started = true
				out[index].RunID = attrs.RunID
				out[index].StartedEventID = attrs.StartedEventID
			}
		case "ChildWorkflowStartFailed":
			var attrs struct {
				InitiatedEventID int64 `json:"initiated_event_id"`
			}
			if err := json.Unmarshal(event.Data.Data, &attrs); err != nil {
				continue
			}
			if index, ok := positions[attrs.InitiatedEventID]; ok {
				out[index].StartFailed = true
			}
		case "ChildWorkflowCompleted":
			var attrs struct {
				Result           jsontext.Value `json:"result"`
				InitiatedEventID int64          `json:"initiated_event_id"`
			}
			if err := json.Unmarshal(event.Data.Data, &attrs); err != nil {
				continue
			}
			if index, ok := positions[attrs.InitiatedEventID]; ok {
				out[index].Completed = true
				out[index].HasResult = true
				out[index].Result = attrs.Result
			}
		case EventChildWorkflowFailed, EventChildWorkflowTimedOut,
			EventChildWorkflowCanceled, EventChildWorkflowTerminated:
			var attrs struct {
				Failure          jsontext.Value `json:"failure"`
				InitiatedEventID int64          `json:"initiated_event_id"`
			}
			if err := json.Unmarshal(event.Data.Data, &attrs); err != nil {
				continue
			}
			if index, ok := positions[attrs.InitiatedEventID]; ok {
				out[index].Failure = attrs.Failure
				switch event.Type {
				case EventChildWorkflowFailed:
					out[index].Failed = true
				case EventChildWorkflowTimedOut:
					out[index].TimedOut = true
				case EventChildWorkflowCanceled:
					out[index].Canceled = true
				case EventChildWorkflowTerminated:
					out[index].Terminated = true
				}
			}
		}
	}
	return out
}

// RecordedExternalsFromHistory folds external initiated
// events into the recorded-external feeding list (section
// 7.3): initiations in order; outcomes ride the sender's
// later events and are not consumed positionally. Shared by
// live task execution and replay.
func (r *WorkflowReplayer) RecordedExternalsFromHistory(events []client.HistoryEvent) []workflow.RecordedExternal {
	out := []workflow.RecordedExternal{}
	for _, event := range events {
		switch event.Type {
		case "ExternalSignalInitiated":
			var attrs struct {
				WorkflowID string `json:"workflow_id"`
				SignalName string `json:"signal_name"`
			}
			if err := json.Unmarshal(event.Data.Data, &attrs); err != nil {
				continue
			}
			out = append(out, workflow.RecordedExternal{
				WorkflowID: attrs.WorkflowID, SignalName: attrs.SignalName,
				InitiatedEventID: event.EventID, Signal: true,
			})
		case "ExternalCancelInitiated":
			var attrs struct {
				WorkflowID string `json:"workflow_id"`
			}
			if err := json.Unmarshal(event.Data.Data, &attrs); err != nil {
				continue
			}
			out = append(out, workflow.RecordedExternal{
				WorkflowID:       attrs.WorkflowID,
				InitiatedEventID: event.EventID, Signal: false,
			})
		}
	}
	return out
}

// ReplayRun tracks the command-matching cursor over recorded
// events (section 7.3: match each produced command against the
// next command-producing event in history).
type ReplayRun struct {
	events []ReplayEvent
	cursor int
}

// NextCommandEvent advances past non-command events (task
// lifecycle, started) and returns the next command-producing
// event, or nil at the recording end.
func (r *ReplayRun) NextCommandEvent() *ReplayEvent {
	for r.cursor < len(r.events) {
		event := &r.events[r.cursor]
		r.cursor++
		switch event.Type {
		case EventWorkflowExecutionCompleted, EventWorkflowExecutionFailed,
			EventWorkflowExecutionCanceled, EventWorkflowExecutionTerminated,
			EventWorkflowExecutionTimedOut:
			return event
		}
	}
	return nil
}

// CheckComplete verifies the workflow's successful return
// matched a recorded completion with the same result (or the
// recording ended at the task boundary first).
func (r *ReplayRun) CheckComplete(result any) error {
	event := r.NextCommandEvent()
	if event == nil {
		return nil // matched the task boundary; nothing more recorded
	}
	if event.Type != EventWorkflowExecutionCompleted {
		return fmt.Errorf("worker: event %d (%s): completed workflow but history has %s: %w",
			event.EventID, event.Type, event.Type, ErrNonDeterminism)
	}
	var attrs map[string]any
	if err := json.Unmarshal(event.Data, &attrs); err == nil {
		if recorded, ok := attrs["result"]; ok {
			produced, produceErr := json.Marshal(result, json.Deterministic(true))
			if produceErr != nil {
				return fmt.Errorf("worker: encode replay result: %w", produceErr)
			}
			recordedBytes, recordErr := json.Marshal(recorded, json.Deterministic(true))
			if recordErr != nil {
				return fmt.Errorf("worker: encode recorded result: %w", recordErr)
			}
			if !bytes.Equal(produced, recordedBytes) {
				return fmt.Errorf("worker: event %d (WorkflowExecutionCompleted): result mismatch produced %s recorded %s: %w",
					event.EventID, produced, recordedBytes, ErrNonDeterminism)
			}
		}
	}
	return nil
}

// CheckTerminal verifies a workflow error matched a recorded
// failure outcome.
func (r *ReplayRun) CheckTerminal(detail string) error {
	event := r.NextCommandEvent()
	if event == nil {
		return fmt.Errorf("worker: %s: %w", detail, ErrHistoryExhausted)
	}
	switch event.Type {
	case EventWorkflowExecutionFailed, EventWorkflowExecutionCanceled,
		EventWorkflowExecutionTerminated, EventWorkflowExecutionTimedOut:
		return nil
	default:
		return fmt.Errorf("worker: event %d (%s): %s but history completed: %w",
			event.EventID, event.Type, detail, ErrNonDeterminism)
	}
}
