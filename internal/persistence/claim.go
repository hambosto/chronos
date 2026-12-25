package persistence

import "uuid"

// ClaimRequest is one workflow-task claim attempt. NamespaceID and
// RunID are UUIDv7 values minted at the edge and carried on inputs
// (section 18.6); the claimed-at timestamp is database time.
type ClaimRequest struct {
	Queue       string
	Identity    string
	Limit       int32
	NamespaceID uuid.UUID
}

// ClaimedTask is one claimed workflow task.
type ClaimedTask struct {
	WorkflowID       string
	ID               int64
	ScheduledEventID int64
	Attempt          int
	NamespaceID      uuid.UUID
	RunID            uuid.UUID
}
