package converter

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
