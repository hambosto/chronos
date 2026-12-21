package converter

import (
	"fmt"
)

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
