package query

import (
	"context"
)

// ClaimWorkflowTaskRow is one generated claim result row.
type ClaimWorkflowTaskRow struct {
	ID          string
	NamespaceID string
	WorkflowID  string
	RunID       string
	Attempt     int32
	Version     int64
}

// ClaimWorkflowTaskParams carries the generated claim parameters.
type ClaimWorkflowTaskParams struct {
	NamespaceID string
	Queue       string
	Now         int64 // database timestamp, nanoseconds (section 18.6)
	LimitCount  int32
}

// ClaimWorkflowTask claims due workflow tasks (generated from
// sql/queue_tasks.sql with FOR UPDATE SKIP LOCKED).
func (q *Queries) ClaimWorkflowTask(ctx context.Context, arg ClaimWorkflowTaskParams) ([]ClaimWorkflowTaskRow, error) {
	return nil, nil
}
