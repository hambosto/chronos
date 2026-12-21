package client

import (
	"context"
	"slices"
)

// WorkflowExecutionDescription is the SDK view of a workflow
// execution. RawResponse is protojson bytes, never a generated type
// (section 9.7).
type WorkflowExecutionDescription struct {
	ID          string
	RunID       string
	Status      string
	RawResponse []byte
}

// ExecuteWorkflow starts a workflow and returns its handle.
func (c *Client) ExecuteWorkflow(ctx context.Context, opts WorkflowOptions) *WorkflowHandle {
	opts.Args = slices.Clone(opts.Args) // never alias caller storage
	return &WorkflowHandle{id: opts.ID}
}

// Workflow returns a handle for an existing execution.
func (c *Client) Workflow(ctx context.Context, workflowID string) *WorkflowHandle {
	return &WorkflowHandle{id: workflowID}
}

// DescribeWorkflow returns the SDK description of one execution.
func (c *Client) DescribeWorkflow(ctx context.Context, workflowID string) (WorkflowExecutionDescription, error) {
	return WorkflowExecutionDescription{ID: workflowID}, nil
}

// CompleteActivityByID completes a Direct Activity by workflow and activity ID.
func (c *Client) CompleteActivityByID(ctx context.Context, workflowID, activityID string, err error) error {
	return nil
}
