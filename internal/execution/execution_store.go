package execution

// HistoryStore surface (section 18.2): the dense-history
// append/read port (I1), declared with the HistoryQuery type it
// carries.

import (
	"context"
	"encoding/json/jsontext"
	"time"
	"uuid"
)

// Event is one history event value in the append-only history
// (section 5): the envelope fields every append/read crosses the
// port with. The full event/command model lives in this package.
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

// HistoryStore is the dense-history append/read surface (I1) plus
// the in-transaction task wakeup signal.
type HistoryStore interface {
	// NotifyTasks issues the in-transaction chronos_tasks wakeup.
	NotifyTasks(ctx context.Context, payload string) error
	// AppendEvents appends history events inside this transaction.
	AppendEvents(ctx context.Context, events []Event) error
	// HistoryEvents reads dense history events from fromEventID (I1).
	HistoryEvents(ctx context.Context, in HistoryQuery) ([]Event, error)
}

// HistoryQuery selects a dense history page (I1).
type HistoryQuery struct {
	WorkflowID  string
	FromEventID int64
	Limit       int32
	NamespaceID uuid.UUID
	RunID       uuid.UUID
}
