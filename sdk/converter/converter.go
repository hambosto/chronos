// Package converter is the payload/failure conversion port
// (section 17.1/18a.3): values cross the wire as JSON payloads
// with metadata; implementations live here so client and worker
// share one conversion contract. External storage (M13b.5) and
// codecs (M13b.10) extend this port without changing callers.
package converter

import (
	"bytes"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"time"
)

// EncodingKey is the payload metadata encoding key (section 5 envelope).
const EncodingKey = "encoding"

// EncodingJSON is the JSON payload encoding value (section 5).
const EncodingJSON = "json"

// DecimalBase is the radix for Duration nanosecond encoding.
const DecimalBase = 10

// ErrPayloadValidation reports a payload conversion failure.
var ErrPayloadValidation = errors.New("converter: payload validation failed")

// JSONConverter is the default PayloadConverter: values marshal
// as JSON; []byte and jsontext.Value pass through unwrapped.
// Metadata always carries encoding=json so stored payloads stay
// self-describing across converter changes.
type JSONConverter struct{}

// DurationMarshaler returns the duration marshaler preserving
// the v1 wire form (nanoseconds as a JSON number): json/v2
// (unlike v1) refuses to encode time.Duration, so user payloads
// carrying Duration fields would otherwise fail to convert.
func (JSONConverter) DurationMarshaler() *json.Marshalers {
	return json.MarshalFunc[time.Duration](func(duration time.Duration) ([]byte, error) {
		return strconv.AppendInt(nil, int64(duration), DecimalBase), nil
	})
}

// DurationUnmarshaler returns the Duration unmarshaler accepting
// the v1 wire form (nanoseconds as a JSON number).
func (JSONConverter) DurationUnmarshaler() *json.Unmarshalers {
	return json.UnmarshalFunc[*time.Duration](func(data []byte, duration *time.Duration) error {
		ns, err := strconv.ParseInt(string(bytes.TrimSpace(data)), DecimalBase, 64)
		if err != nil {
			return fmt.Errorf("duration unmarshaler: %w", err)
		}
		*duration = time.Duration(ns)
		return nil
	})
}

// Payload is one encoded value: metadata plus opaque bytes
// (section 5 envelope; wire Payload.metadata/data map 1:1).
type Payload struct {
	Metadata map[string]string `json:"metadata"`
	Data     []byte            `json:"data"`
}

// PayloadConverter converts Go values to and from Payloads.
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

// NewJSONConverter constructs the default JSON converter.
func NewJSONConverter() JSONConverter { return JSONConverter{} }

// ToPayload encodes v as JSON bytes with encoding metadata.
func (c JSONConverter) ToPayload(value any) (Payload, error) {
	switch value := value.(type) {
	case nil:
		return Payload{
			Metadata: map[string]string{EncodingKey: EncodingJSON},
			Data:     []byte("null"),
		}, nil
	case []byte:
		if value == nil {
			return Payload{
				Metadata: map[string]string{EncodingKey: EncodingJSON},
				Data:     []byte("null"),
			}, nil
		}
		// Clone: in-flight payloads must not alias caller buffers.
		return Payload{
			Metadata: map[string]string{EncodingKey: EncodingJSON},
			Data:     slices.Clone(value),
		}, nil
	case jsontext.Value:
		return Payload{
			Metadata: map[string]string{EncodingKey: EncodingJSON},
			Data:     slices.Clone(value),
		}, nil
	case Payload:
		return Payload{
			Metadata: maps.Clone(value.Metadata),
			Data:     slices.Clone(value.Data),
		}, nil
	}
	data, err := json.Marshal(value, json.Deterministic(true), json.WithMarshalers(c.DurationMarshaler()))
	if err != nil {
		return Payload{}, fmt.Errorf("converter: %w: %w", ErrPayloadValidation, err)
	}
	return Payload{
		Metadata: map[string]string{EncodingKey: EncodingJSON},
		Data:     data,
	}, nil
}

// FromPayload decodes p into out. A nil out or a Payload-typed out
// receives the raw payload; otherwise JSON unmarshals into out.
func (c JSONConverter) FromPayload(payload Payload, out any) error {
	if out == nil {
		return nil
	}
	if target, ok := out.(*Payload); ok {
		*target = payload
		return nil
	}
	if target, ok := out.(*[]byte); ok {
		*target = slices.Clone(payload.Data)
		return nil
	}
	if err := json.Unmarshal(payload.Data, out, json.WithUnmarshalers(c.DurationUnmarshaler())); err != nil {
		return fmt.Errorf("converter: %w: %w", ErrPayloadValidation, err)
	}
	return nil
}

// ToFailure encodes a failure value (usually an error) as JSON
// attributes: message plus the error's type name when available.
func (c JSONConverter) ToFailure(value any) (Payload, error) {
	if value == nil {
		return Payload{
			Metadata: map[string]string{EncodingKey: EncodingJSON},
			Data:     []byte("null"),
		}, nil
	}
	if err, ok := value.(error); ok {
		attrs := map[string]any{"message": err.Error()}
		if typed, typedOK := err.(interface{ Type() string }); typedOK && typed.Type() != "" {
			attrs["type"] = typed.Type()
		}
		if nonRetryable, nrOK := err.(interface{ IsNonRetryable() bool }); nrOK && nonRetryable.IsNonRetryable() {
			attrs["non_retryable"] = true
		}
		if delay, delayOK := err.(interface{ NextRetryDelay() time.Duration }); delayOK && delay.NextRetryDelay() > 0 {
			attrs["next_retry_delay_ns"] = int64(delay.NextRetryDelay())
		}
		if category, catOK := err.(interface{ Category() any }); catOK {
			attrs["category"] = fmt.Sprint(category.Category())
		}
		data, marshalErr := json.Marshal(attrs, json.Deterministic(true), json.WithMarshalers(c.DurationMarshaler()))
		if marshalErr != nil {
			return Payload{}, fmt.Errorf("converter: %w: %w", ErrPayloadValidation, marshalErr)
		}
		return Payload{
			Metadata: map[string]string{EncodingKey: EncodingJSON},
			Data:     data,
		}, nil
	}
	data, err := json.Marshal(map[string]any{"value": value}, json.Deterministic(true), json.WithMarshalers(c.DurationMarshaler()))
	if err != nil {
		return Payload{}, fmt.Errorf("converter: %w: %w", ErrPayloadValidation, err)
	}
	return Payload{
		Metadata: map[string]string{EncodingKey: EncodingJSON},
		Data:     data,
	}, nil
}

// FailureError is a decoded recorded failure (section 9):
// callers match it with errors.As instead of string compares.
// Every recorded attribute survives the round-trip.
type FailureError struct {
	// Attributes carries any other recorded keys verbatim.
	Attributes map[string]any
	// Message is the recorded failure message.
	Message string
	// Type is the recorded failure type name.
	Type string
	// Category is the recorded category name when present.
	Category string
	// NonRetryable mirrors the recorded non_retryable flag.
	NonRetryable bool
	// NextRetryDelayNs is the recorded next-retry-delay
	// override in nanoseconds (0 = policy-computed).
	NextRetryDelayNs int64
}

// Error returns the recorded failure message.
func (e *FailureError) Error() string {
	if e.Type != "" {
		return e.Type + ": " + e.Message
	}
	return e.Message
}

// TypeName returns the recorded type.
func (e *FailureError) TypeName() string { return e.Type }

// IsNonRetryable reports whether the recorded failure forbids retry.
func (e *FailureError) IsNonRetryable() bool { return e.NonRetryable }

// NextRetryDelay returns the recorded override as a Duration.
func (e *FailureError) NextRetryDelay() time.Duration {
	return time.Duration(e.NextRetryDelayNs)
}

// FromFailure decodes a failure Payload into a *FailureError
// preserving message/type/non-retryable/delay/category (or the
// raw attributes when no message was recorded).
func (c JSONConverter) FromFailure(p Payload) (any, error) {
	var attrs map[string]any
	if err := json.Unmarshal(p.Data, &attrs, json.WithUnmarshalers(c.DurationUnmarshaler())); err != nil {
		return nil, fmt.Errorf("converter: %w: %w", ErrPayloadValidation, err)
	}
	message, hasMessage := attrs["message"].(string)
	if !hasMessage {
		return attrs, nil
	}
	out := &FailureError{
		Message:    message,
		Attributes: attrs,
	}
	if v, ok := attrs["type"].(string); ok {
		out.Type = v
	}
	if v, ok := attrs["non_retryable"].(bool); ok {
		out.NonRetryable = v
	}
	if v, ok := attrs["category"].(string); ok {
		out.Category = v
	}
	switch delay := attrs["next_retry_delay_ns"].(type) {
	case float64:
		out.NextRetryDelayNs = int64(delay)
	case int64:
		out.NextRetryDelayNs = delay
	}
	return out, nil
}
