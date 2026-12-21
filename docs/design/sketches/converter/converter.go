package converter

import "fmt"

// WorkflowTaskFailureError fails the current workflow task with a cause
// instead of scheduling an activity retry.
type WorkflowTaskFailureError struct {
	Cause string
}

// Error returns the failure cause.
func (e WorkflowTaskFailureError) Error() string { return "workflow task failure: " + e.Cause }

// PayloadValidationError is a non-retryable payload validation failure.
type PayloadValidationError struct {
	Details string
}

// Error returns the validation message.
func (e PayloadValidationError) Error() string {
	return fmt.Sprintf("payload validation: %s", e.Details)
}

// NewPayloadValidationError creates a PayloadValidationError. It
// returns the concrete type so callers can errors.As it directly.
func NewPayloadValidationError(details string) *PayloadValidationError {
	return &PayloadValidationError{Details: details}
}

// Payload is one encoded value: metadata plus opaque bytes.
type Payload struct {
	Metadata map[string]string `json:"metadata"`
	Data     []byte            `json:"data"`
}

// PayloadConverter converts Go values to and from Payloads. It is
// declared by the converter package (the consumer-facing port); the
// client consumes it, implementations live here (section 18a.3).
type PayloadConverter interface {
	// ToPayload encodes v into a Payload.
	ToPayload(v any) (Payload, error)
	// FromPayload decodes p into out.
	FromPayload(p Payload, out any) error
}

// FailureConverter converts failures to and from Payloads.
type FailureConverter interface {
	// ToFailure encodes v into a failure Payload.
	ToFailure(v any) (Payload, error)
	// FromFailure decodes a failure Payload back into a value.
	FromFailure(p Payload) (any, error)
}
