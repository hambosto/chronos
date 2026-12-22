package persistence

// ClaimRequest asks for one due workflow task on a queue. The sweep/stale
// validation fields land with the dispatcher (M2.1).
type ClaimRequest struct {
	Namespace string
	Queue     string
	WorkerID  string
}

// ClaimedTask is one claimed workflow task with its history.
type ClaimedTask struct {
	Namespace   string
	WorkflowID  string
	RunID       string
	Queue       string
	ScheduledID int64
	Attempt     int
}
