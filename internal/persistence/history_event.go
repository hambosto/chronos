package persistence

import (
	"encoding/json"
	"time"
)

// Event is one history event value in the append-only history (section
// 5). The full event/command model lands with the execution engine
// (M1.6/M1.7); this value carries only the envelope fields the port
// needs until then.
type Event struct {
	Namespace  string
	WorkflowID string
	RunID      string
	EventID    int64
	Type       string
	Timestamp  time.Time
	Payload    json.RawMessage
}
