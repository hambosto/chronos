package persistence

import (
	"encoding/json/jsontext"
	"time"
	"uuid"
)

// Event is one history event value in the append-only history (section
// 5). The full event/command model lands with the execution engine
// (M1.6/M1.7); this value carries the envelope fields the port needs.
type Event struct {
	Timestamp         time.Time
	WorkflowID        string
	Type              string
	Data              jsontext.Value
	EventGroupMarkers jsontext.Value
	Principal         jsontext.Value
	EventID           int64
	Version           int64
	NamespaceID       uuid.UUID
	RunID             uuid.UUID
}
