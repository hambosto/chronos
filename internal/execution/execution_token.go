package execution

import (
	"encoding/json/v2"
	"errors"
	"fmt"
	"uuid"
)

// ErrInvalidToken reports a workflow task token that does not decode
// as the claimed-task shape (section 7.2).
var ErrInvalidToken = errors.New("execution: invalid workflow task token")

// WorkflowTaskToken is the opaque claim credential handed to the
// polling worker (section 7.2): namespace, workflow/run, the
// scheduled event it answers, and the claim attempt. Completion
// validates it against the locked mutable state (in-flight task
// identity and db_version), so a forged or superseded token never
// applies commands.
type WorkflowTaskToken struct {
	NamespaceID      uuid.UUID `json:"namespace_id"`
	WorkflowID       string    `json:"workflow_id"`
	RunID            uuid.UUID `json:"run_id"`
	ScheduledEventID int64     `json:"scheduled_event_id"`
	Attempt          int32     `json:"attempt"`
}

// Encode serializes the token for delivery to the worker.
func (t WorkflowTaskToken) Encode() ([]byte, error) {
	data, err := json.Marshal(t, json.Deterministic(true))
	if err != nil {
		return nil, fmt.Errorf("execution: encode task token: %w", err)
	}
	return data, nil
}

// ActivityTaskToken is the opaque activity claim credential
// (I6): namespace, workflow/run, the activity's scheduled event,
// and the dispatched attempt. Completion validates it against
// the locked mutable activity (attempt + running status).
type ActivityTaskToken struct {
	NamespaceID      uuid.UUID `json:"namespace_id"`
	WorkflowID       string    `json:"workflow_id"`
	RunID            uuid.UUID `json:"run_id"`
	ScheduledEventID int64     `json:"scheduled_event_id"`
	StartedEventID   int64     `json:"started_event_id"`
	Attempt          int32     `json:"attempt"`
}

// Encode serializes the activity token for delivery.
func (t ActivityTaskToken) Encode() ([]byte, error) {
	data, err := json.Marshal(t, json.Deterministic(true))
	if err != nil {
		return nil, fmt.Errorf("execution: encode activity token: %w", err)
	}
	return data, nil
}

// DecodeActivityTaskToken parses a delivered activity token.
func DecodeActivityTaskToken(token []byte) (ActivityTaskToken, error) {
	var decoded ActivityTaskToken
	if err := json.Unmarshal(token, &decoded); err != nil {
		return ActivityTaskToken{}, fmt.Errorf("execution: %w: %w", ErrInvalidToken, err)
	}
	if decoded.NamespaceID == (uuid.UUID{}) || decoded.WorkflowID == "" ||
		decoded.RunID == (uuid.UUID{}) || decoded.ScheduledEventID <= 0 || decoded.Attempt <= 0 {
		return ActivityTaskToken{}, ErrInvalidToken
	}
	return decoded, nil
}

// DecodeWorkflowTaskToken parses a delivered token. Malformed bytes
// are ErrInvalidToken; semantic staleness is checked against the
// locked execution by ValidateWorkflowTaskToken.
func DecodeWorkflowTaskToken(token []byte) (WorkflowTaskToken, error) {
	var decoded WorkflowTaskToken
	if err := json.Unmarshal(token, &decoded); err != nil {
		return WorkflowTaskToken{}, fmt.Errorf("execution: %w: %w", ErrInvalidToken, err)
	}
	if decoded.NamespaceID == (uuid.UUID{}) || decoded.WorkflowID == "" ||
		decoded.RunID == (uuid.UUID{}) || decoded.ScheduledEventID <= 0 || decoded.Attempt <= 0 {
		return WorkflowTaskToken{}, ErrInvalidToken
	}
	return decoded, nil
}
