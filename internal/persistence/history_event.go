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
	NamespaceID       uuid.UUID
	WorkflowID        string
	RunID             uuid.UUID
	EventID           int64
	Type              string
	Timestamp         time.Time
	Version           int64
	Data              jsontext.Value
	EventGroupMarkers jsontext.Value
	Principal         jsontext.Value
}
