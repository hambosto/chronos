package persistence

import "uuid"

// ClaimRequest is one workflow-task claim attempt. NamespaceID and
// RunID are UUIDv7 values minted at the edge and carried on inputs
// (section 18.6); the claimed-at timestamp is database time.
type ClaimRequest struct {
	NamespaceID uuid.UUID
	Queue       string
	Limit       int32
}

// ClaimedTask is one claimed workflow task.
type ClaimedTask struct {
	ID               int64
	NamespaceID      uuid.UUID
	WorkflowID       string
	RunID            uuid.UUID
	ScheduledEventID int64
	Attempt          int
}
