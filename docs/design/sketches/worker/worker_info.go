package worker

// Info is a concurrent-safe snapshot of worker slot usage. All counts
// are taken under one lock, so the snapshot is internally consistent.
type Info struct {
	WorkflowSlotsUsed  int
	WorkflowSlotsTotal int
	ActivitySlotsUsed  int
	ActivitySlotsTotal int
}

// Info returns a consistent slot-usage snapshot. All counts are taken
// under one lock, so the snapshot is internally consistent.
func (w *Worker) Info() Info {
	w.mu.Lock()
	defer w.mu.Unlock()
	return Info{
		WorkflowSlotsUsed:  w.workflowSlotsUsed,
		WorkflowSlotsTotal: w.opts.MaxConcurrentWorkflowTaskExecutionSize,
		ActivitySlotsUsed:  w.activitySlotsUsed,
		ActivitySlotsTotal: w.opts.MaxConcurrentActivityExecutionSize,
	}
}
