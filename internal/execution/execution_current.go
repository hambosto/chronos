package execution

// CurrentPointerStore surface (section 18.2): the current-execution
// pointer port, declared with the Current types it carries.

import (
	"context"
	"uuid"
)

// CurrentPointerStore is the current-execution pointer surface:
// claim, lock, resolve, and repoint the current row per workflow ID.
type CurrentPointerStore interface {
	// NamespaceID resolves a namespace name to its UUIDv7 id.
	// Deleted/soft-deleted namespaces do not resolve.
	NamespaceID(ctx context.Context, name string) (uuid.UUID, error)
	// NamespaceIDByName resolves any namespace state (including
	// deleted) for existence checks in delivery paths.
	NamespaceIDByName(ctx context.Context, name string) (uuid.UUID, error)
	// ClaimCurrent inserts the current pointer if absent, serializing
	// concurrent starts per workflow ID before the lock.
	ClaimCurrent(ctx context.Context, in *Current) error
	// LockCurrent locks the current-execution row for update.
	LockCurrent(ctx context.Context, in CurrentKey) (Current, error)
	// CurrentRun resolves the current run ID for one workflow ID.
	CurrentRun(ctx context.Context, in CurrentKey) (Current, error)
	// UpsertCurrent points current_executions at the given run.
	UpsertCurrent(ctx context.Context, in *Current) error
}

// CurrentKey identifies the current-execution pointer row.
type CurrentKey struct {
	WorkflowID  string
	NamespaceID uuid.UUID
}

// Current is the current-execution pointer for one workflow ID.
type Current struct {
	WorkflowID  string
	State       string
	Status      string
	NamespaceID uuid.UUID
	RunID       uuid.UUID
}
