package converter

import (
	"context"
	"fmt"
)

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
	// Store persists the payload and returns its claim via req.
	Store(ctx context.Context, req StoreRequest) error
	// Retrieve loads the payload stored under claim.
	Retrieve(ctx context.Context, req RetrieveRequest) ([]byte, error)
	// Delete releases the claim.
	Delete(ctx context.Context, claim string) error
}

// StorageDriverSelector chooses the driver for one namespace/size.
type StorageDriverSelector interface {
	// Select returns the driver to use for this namespace and size.
	Select(ctx context.Context, req SelectRequest) (StorageDriver, error)
}

// ExternalStorage configures payload offload.
type ExternalStorage struct {
	Drivers              []StorageDriver
	DriverSelector       StorageDriverSelector
	Concurrency          int // 0 means the documented default
	PayloadSizeThreshold int // 0 means the default threshold; 1 offloads all
}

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

var (
	_ error = WorkflowTaskFailureError{}
	_ error = (*PayloadValidationError)(nil)
)
