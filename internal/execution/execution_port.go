package execution

import (
	"context"
	"time"
	"uuid"

	"github.com/hambosto/chronos/internal/persistence"
)

// Store is the consumer-declared persistence port for the engine
// (section 18.2: narrow, domain language, declared by the consumer).
// The concrete adapter lives in internal/bootstrap wiring over the
// repository bundle — execution imports no driver, query, or
// repository types (section 17.2).
type Store interface {
	// Transact runs fn in one transaction at the database timestamp.
	Transact(ctx context.Context, now time.Time, fn func(context.Context, persistence.Tx) error) error
	// NamespaceID resolves a namespace name to its UUIDv7 id.
	NamespaceID(ctx context.Context, now time.Time, name string) (uuid.UUID, error)
	// CurrentRun returns the current run id for a workflow, if any.
	CurrentRun(ctx context.Context, now time.Time, namespaceID uuid.UUID, workflowID string) (uuid.UUID, string, bool)
	// ByRequestID returns the run started by a transport request_id.
	ByRequestID(ctx context.Context, now time.Time, namespaceID uuid.UUID, workflowID, requestID string) (uuid.UUID, bool)
	// InsertStart writes execution + current + events + queue task +
	// timers + catalog in the caller's transaction (section 7.1).
	InsertStart(ctx context.Context, now time.Time, req StartRequest, runID uuid.UUID) error
	// History returns dense events from fromEventID (I1).
	History(ctx context.Context, now time.Time, namespaceID uuid.UUID, workflowID string, runID uuid.UUID, fromEventID int64, limit int32) ([]persistence.Event, error)
	// AppendHistory appends dense events with CAS (I1/I7).
	AppendHistory(ctx context.Context, now time.Time, namespaceID uuid.UUID, workflowID string, runID uuid.UUID, events []AppendEvent) error
	// MutableState returns the persisted mutable_state JSONB.
	MutableState(ctx context.Context, now time.Time, namespaceID uuid.UUID, workflowID string, runID uuid.UUID) ([]byte, error)
	// CloseExecution marks the run closed (I7).
	CloseExecution(ctx context.Context, now time.Time, namespaceID uuid.UUID, workflowID string, runID uuid.UUID, status string) error
	// Describe returns execution summary fields.
	Describe(ctx context.Context, now time.Time, namespaceID uuid.UUID, workflowID string, runID uuid.UUID) (Description, error)
}

// Description is the describe summary (history length + next id).
type Description struct {
	HistoryLength int64
	NextEventID   int64
	Status        string
}
