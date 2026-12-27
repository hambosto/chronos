package worker

import (
	"encoding/json/jsontext"
	"encoding/json/v2"

	"github.com/hambosto/chronos/sdk/client"
	"github.com/hambosto/chronos/sdk/workflow"
)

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
		if event.Type != "ExecutionSignaled" {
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
// 7.3), then folds the delivered outcome events
// (ExternalSignaled/ExternalSignalFailed /
// ExternalCancelRequested/ExternalCancelFailed) onto their
// initiation by InitiatedEventID: success sets Resolved with
// empty Outcome (future resolves nil), failure records the
// delivery cause string (resolved as the typed external
// error), and no outcome event leaves the entry pending
// (Resolved false: the future parks to the task boundary).
// Shared by live task execution and replay.
func (r *WorkflowReplayer) RecordedExternalsFromHistory(events []client.HistoryEvent) []workflow.RecordedExternal {
	out := []workflow.RecordedExternal{}
	byInitiated := map[int64]int{}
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
			byInitiated[event.EventID] = len(out)
			out = append(out, workflow.RecordedExternal{
				WorkflowID:       attrs.WorkflowID,
				SignalName:       attrs.SignalName,
				InitiatedEventID: event.EventID,
				Signal:           true,
			})
		case "ExternalCancelInitiated":
			var attrs struct {
				WorkflowID string `json:"workflow_id"`
			}
			if err := json.Unmarshal(event.Data.Data, &attrs); err != nil {
				continue
			}
			byInitiated[event.EventID] = len(out)
			out = append(out, workflow.RecordedExternal{
				WorkflowID:       attrs.WorkflowID,
				InitiatedEventID: event.EventID,
				Signal:           false,
			})
		case "ExternalSignalFailed", "ExternalCancelFailed":
			var attrs struct {
				Cause            string `json:"cause"`
				InitiatedEventID int64  `json:"initiated_event_id"`
			}
			if err := json.Unmarshal(event.Data.Data, &attrs); err != nil {
				continue
			}
			if index, ok := byInitiated[attrs.InitiatedEventID]; ok {
				out[index].Outcome = attrs.Cause
				out[index].Resolved = true
			}
		case "ExternalSignaled", "ExternalCancelRequested":
			var attrs struct {
				InitiatedEventID int64 `json:"initiated_event_id"`
			}
			if err := json.Unmarshal(event.Data.Data, &attrs); err != nil {
				continue
			}
			if index, ok := byInitiated[attrs.InitiatedEventID]; ok {
				out[index].Resolved = true
			}
		}
	}
	return out
}

// RecordedAnnotationsFromHistory folds AnnotationsModified
// events into the recorded-annotation feeding list (§7.3).
func (r *WorkflowReplayer) RecordedAnnotationsFromHistory(events []client.HistoryEvent) []workflow.RecordedAnnotation {
	out := []workflow.RecordedAnnotation{}
	for _, event := range events {
		if event.Type != "AnnotationsModified" {
			continue
		}
		var attrs struct {
			UpsertedAnnotations map[string]string `json:"upserted_annotations"`
		}
		if err := json.Unmarshal(event.Data.Data, &attrs); err != nil {
			continue
		}
		out = append(out, workflow.RecordedAnnotation{
			EventID:     event.EventID,
			Annotations: attrs.UpsertedAnnotations,
		})
	}
	return out
}

// RecordedIndexedFromHistory folds IndexedAttributesUpserted
// events into the recorded-indexed feeding list (§7.3).
func (r *WorkflowReplayer) RecordedIndexedFromHistory(events []client.HistoryEvent) []workflow.RecordedIndexed {
	out := []workflow.RecordedIndexed{}
	for _, event := range events {
		if event.Type != "IndexedAttributesUpserted" {
			continue
		}
		var attrs struct {
			IndexedAttributes map[string]any `json:"indexed_attributes"`
		}
		if err := json.Unmarshal(event.Data.Data, &attrs); err != nil {
			continue
		}
		out = append(out, workflow.RecordedIndexed{
			EventID:    event.EventID,
			Attributes: attrs.IndexedAttributes,
		})
	}
	return out
}
