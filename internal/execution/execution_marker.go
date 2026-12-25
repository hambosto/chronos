package execution

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
)

// MarkerAttributes is one RecordMarker command's attributes
// (Appendix D.1; section 7.3 marker families: recorded
// effects, refreshable effects, version gates).
type MarkerAttributes struct {
	Name    string            `json:"marker_name"`
	Details jsontext.Value    `json:"details"`
	Headers map[string]string `json:"header"`
	Failure jsontext.Value    `json:"failure"`
}

// MarkerAttributes decodes one RecordMarker command's
// result payload (worker commands ride Result, section
// 7.2).
func (c *Command) MarkerAttributes() (MarkerAttributes, error) {
	var attrs MarkerAttributes
	if len(c.Result) == 0 {
		return MarkerAttributes{}, fmt.Errorf("execution: %w: BadRecordMarkerAttributes: empty attributes", ErrInvalidCommand)
	}
	if err := json.Unmarshal(c.Result, &attrs); err != nil {
		return MarkerAttributes{}, fmt.Errorf("execution: BadRecordMarkerAttributes: %w: %w", ErrInvalidCommand, err)
	}
	if attrs.Name == "" {
		return MarkerAttributes{}, fmt.Errorf("execution: %w: BadRecordMarkerAttributes: empty marker name", ErrInvalidCommand)
	}
	if len(attrs.Details) == 0 {
		attrs.Details = []byte("null")
	}
	return attrs, nil
}
