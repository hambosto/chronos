package persistence

// ClaimRequest is one workflow-task claim attempt.
type ClaimRequest struct {
	NamespaceID string
	Queue       string
	Limit       int32
}

// ClaimedTask is one claimed workflow task.
type ClaimedTask struct {
	ID         string
	WorkflowID string
	RunID      string
	Attempt    int
}
