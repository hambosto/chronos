// Package converter is the payload/converter API sketch (section 9.3/9.7).
package converter

import (
	"context"
	"fmt"
)

// Payload is one encoded value: metadata plus opaque bytes.
type Payload struct {
	Metadata map[string]string
	Data     []byte
}

// PayloadConverter converts Go values to and from Payloads.
type PayloadConverter interface {
	ToPayload(v any) (Payload, error)
	FromPayload(p Payload, out any) error
}

// FailureConverter converts failures to and from Payloads.
type FailureConverter interface {
	ToFailure(v any) (Payload, error)
	FromFailure(p Payload) (any, error)
}

// StoreRequest carries one offload store operation. It never carries a
// context.Context; the context is the method's first parameter.
type StoreRequest struct {
	WorkflowID string
	Namespace  string
	Payload    Payload
}

// RetrieveRequest carries one offload retrieve operation.
type RetrieveRequest struct {
	Claim string
}

// SelectRequest carries one driver-selection operation.
type SelectRequest struct {
	Namespace string
	Size      int
}

// StorageDriver stores oversized payloads behind claims.
type StorageDriver interface {
	Store(ctx context.Context, req StoreRequest) error
	Retrieve(ctx context.Context, req RetrieveRequest) ([]byte, error)
	Select(ctx context.Context, req SelectRequest) (StorageDriver, error)
	Delete(ctx context.Context, claim string) error
}

// ExternalStorage configures payload offload.
type ExternalStorage struct {
	Drivers              []StorageDriver
	PayloadSizeThreshold int // 0 means the default threshold; 1 offloads all
	MaxPayloadSize       int
}

// WorkflowTaskFailureError fails the current workflow task with a cause
// instead of scheduling an activity retry.
type WorkflowTaskFailureError struct {
	Cause string
}

// Error returns the failure cause.
func (e *WorkflowTaskFailureError) Error() string { return "workflow task failure: " + e.Cause }

// PayloadValidationError is a non-retryable payload validation failure.
type PayloadValidationError struct {
	Details string
}

// Error returns the validation message.
func (e *PayloadValidationError) Error() string {
	return fmt.Sprintf("payload validation: %s", e.Details)
}

// NewPayloadValidationError creates a PayloadValidationError.
func NewPayloadValidationError(details string) error {
	return &PayloadValidationError{Details: details}
}
