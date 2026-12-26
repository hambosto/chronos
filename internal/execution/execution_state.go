package execution

import (
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
)

// MutableEventRef is one event folded into mutable state (the
// dense-history index I2 verifies against).
type MutableEventRef struct {
	Type string `json:"type"`
	ID   int64  `json:"id"`
}

// BufferedEvent is one event held during an outstanding workflow
// task (section 7.2.5; flushed in arrival order on completion).
type BufferedEvent struct {
	Type string         `json:"type"`
	Data jsontext.Value `json:"data"`
}

// MutableState is the typed persisted mutable state (section 5:
// mutable state is a cache derived from history, rebuildable by
// replay — VerifyMutableState folds the same shape). The JSON
// field set is the on-disk contract; unknown keys from older
// writers are dropped on re-marshal (single-writer engine).
type MutableState struct {
	BufferedQuery          *BufferedQueryState       `json:"buffered_query,omitempty"`
	CompletedUpdates       map[string]bool           `json:"completed_updates,omitempty"`
	Timers                 map[string]*TimerState    `json:"timers,omitempty"`
	WorkflowTask           *WorkflowTaskState        `json:"workflow_task,omitempty"`
	Activities             map[string]*ActivityState `json:"activities,omitempty"`
	Children               map[string]*ChildState    `json:"children,omitempty"`
	ExternalSignalOutcomes map[int64]string          `json:"external_signal_outcomes,omitempty"`
	AcceptedUpdates        map[string]int64          `json:"accepted_updates,omitempty"`
	Headers                map[string]string         `json:"headers"`
	ExternalCancelOutcomes map[int64]string          `json:"external_cancel_outcomes,omitempty"`
	IndexedAttributes      map[string]any            `json:"indexed_attributes,omitempty"`
	Annotations            map[string]string         `json:"annotations,omitempty"`
	Identity               string                    `json:"identity"`
	RequestID              string                    `json:"request_id"`
	Input                  jsontext.Value            `json:"input"`
	BufferedEvents         []BufferedEvent           `json:"buffered_events,omitempty"`
	PendingUpdates         []PendingUpdate           `json:"pending_updates,omitempty"`
	SignalRequestIDs       []string                  `json:"signal_request_ids,omitempty"`
	Signals                []string                  `json:"signals,omitempty"`
	Events                 []MutableEventRef         `json:"events"`
	PendingExternalCancels int64                     `json:"pending_external_cancels,omitzero"`
	PendingExternalSignals int64                     `json:"pending_external_signals,omitzero"`
	FailedAttempt          int32                     `json:"failed_attempt,omitzero"`
	HasCompletedTask       bool                      `json:"has_completed_task,omitzero"`
	ClosingRetry           bool                      `json:"closing_retry,omitzero"`
	CompletedCleanly       bool                      `json:"completed_cleanly,omitzero"`
}

// PendingScheduledID returns the latest unanswered
// WorkflowTaskScheduled event ID from the index (0 when no
// task is scheduled-not-started). Signal/query appends use it
// to choose direct-append vs schedule (sections 7.2.5/7.6).
func (s *MutableState) PendingScheduledID() int64 {
	var pending int64
	for _, ref := range s.Events {
		switch ref.Type {
		case EventWorkflowTaskScheduled:
			pending = ref.ID
		case EventWorkflowTaskStarted, EventWorkflowTaskCompleted,
			EventWorkflowTaskFailed, EventWorkflowTaskTimedOut:
			pending = 0
		}
	}
	return pending
}

// DecodeMutableState parses the persisted mutable-state JSON.
func DecodeMutableState(data []byte) (MutableState, error) {
	var state MutableState
	if err := json.Unmarshal(data, &state); err != nil {
		return MutableState{}, fmt.Errorf("execution: decode mutable state: %w", err)
	}
	if state.Events == nil {
		state.Events = []MutableEventRef{}
	}
	return state, nil
}

// Encode serializes the mutable state for persistence.
func (s *MutableState) Encode() ([]byte, error) {
	if s.Events == nil {
		s.Events = []MutableEventRef{}
	}
	data, err := json.Marshal(s, json.Deterministic(true))
	if err != nil {
		return nil, fmt.Errorf("execution: marshal mutable state: %w", err)
	}
	return data, nil
}

// AppendEventRef folds one appended event into the index.
func (s *MutableState) AppendEventRef(id int64, eventType string) {
	s.Events = append(s.Events, MutableEventRef{
		ID:   id,
		Type: eventType,
	})
}

// LoadHistory pages the full dense history for one execution
// inside the caller's transaction (I1; shared by claim delivery
// and mutable-state verification).
func (s *Service) LoadHistory(ctx context.Context, txn HistoryStore, key Key) ([]Event, error) {
	events := []Event{}
	from := int64(1)
	for {
		page, err := txn.HistoryEvents(ctx, HistoryQuery{
			NamespaceID: key.NamespaceID,
			WorkflowID:  key.WorkflowID,
			RunID:       key.RunID,
			FromEventID: from,
			Limit:       HistoryPageSize,
		})
		if err != nil {
			return nil, fmt.Errorf("execution: load history: %w", err)
		}
		events = append(events, page...)
		if len(page) < HistoryPageSize {
			break
		}
		from = page[len(page)-1].EventID + 1
	}
	return events, nil
}
