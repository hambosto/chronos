package execution

import (
	"encoding/json/v2"
	"fmt"
)

// TimerState is one open user timer in mutable state (section
// 7.5): the workflow-scoped timer ID, its TimerStarted event,
// and the start-to-fire duration. Fired and canceled timers
// leave the map; the terminal event is the durable record.
type TimerState struct {
	ID                      string `json:"id"`
	ScheduledEventID        int64  `json:"scheduled_event_id"`
	WorkflowTaskCompletedID int64  `json:"workflow_task_completed_event_id"`
	StartToFireNs           int64  `json:"start_to_fire_timeout_ns"`
}

// TimerPayload is the timer_tasks payload linking one timer
// row to its timer (the row columns carry the rest).
func (t *TimerState) TimerPayload() []byte {
	data, err := json.Marshal(map[string]any{TimerIDKey: t.ID}, json.Deterministic(true))
	if err != nil {
		return []byte(`{}`)
	}
	return data
}

// TimerByScheduled finds the open timer answering one
// TimerStarted event, returning its map key for fold updates.
func (s *MutableState) TimerByScheduled(scheduledEventID int64) (*TimerState, string, bool) {
	for id, timer := range s.Timers {
		if timer.ScheduledEventID == scheduledEventID {
			return timer, id, true
		}
	}
	return nil, "", false
}

// TimerAttributes is the StartTimer command payload
// (Appendix D.1) in JSON wire form: the completion Result data.
type TimerAttributes struct {
	TimerID       string `json:"timer_id"`
	StartToFireNs int64  `json:"start_to_fire_timeout_ns"`
}

// TimerAttributes decodes one StartTimer command's attributes
// from its Result payload (method on Command so the decode
// rule lives with the command type, section 18.2).
func (c *Command) TimerAttributes() (TimerAttributes, error) {
	var attrs TimerAttributes
	if len(c.Result) == 0 {
		return attrs, fmt.Errorf("execution: %w: empty StartTimer attributes", ErrInvalidCommand)
	}
	if err := json.Unmarshal(c.Result, &attrs); err != nil {
		return attrs, fmt.Errorf("execution: %w: %w", ErrInvalidCommand, err)
	}
	return attrs, nil
}

// TimerCancelAttributes is the CancelTimer command payload
// (Appendix D.1) in JSON wire form.
type TimerCancelAttributes struct {
	TimerID string `json:"timer_id"`
}

// TimerCancelAttributes decodes one CancelTimer command's
// attributes from its Result payload (method on Command so
// the decode rule lives with the command type).
func (c *Command) TimerCancelAttributes() (TimerCancelAttributes, error) {
	var attrs TimerCancelAttributes
	if len(c.Result) == 0 {
		return attrs, fmt.Errorf("execution: %w: empty CancelTimer attributes", ErrInvalidCommand)
	}
	if err := json.Unmarshal(c.Result, &attrs); err != nil {
		return attrs, fmt.Errorf("execution: %w: %w", ErrInvalidCommand, err)
	}
	return attrs, nil
}
