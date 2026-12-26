package wire

import (
	"context"

	"google.golang.org/protobuf/encoding/protojson"

	"github.com/hambosto/chronos/api/chronos"
)

// DescribeResult carries one describe outcome (plain values).
type DescribeResult struct {
	Status              string
	RunID               string
	WorkflowID          string
	WorkflowType        string
	FirstExecutionRunID string
	Raw                 []byte
}

// DescribeWorkflow returns the execution status and run ID.
func (w *Wire) DescribeWorkflow(ctx context.Context, namespace, workflowID string) (string, error) {
	result, err := w.DescribeWorkflowFull(ctx, namespace, workflowID)
	if err != nil {
		return "", err
	}
	return result.Status, nil
}

// DescribeWorkflowFull returns status, run ID, and raw protojson
// describe bytes for RawResponse (§9.7: never a fake status string).
func (w *Wire) DescribeWorkflowFull(ctx context.Context, namespace, workflowID string) (DescribeResult, error) {
	workflowClient, _ := w.Clients()
	resp, err := workflowClient.DescribeWorkflow(ctx, &chronos.DescribeWorkflowRequest{
		Namespace:  namespace,
		WorkflowId: workflowID,
	})
	if err != nil {
		return DescribeResult{}, w.Translate(err)
	}
	raw, _ := protojson.Marshal(resp)
	return DescribeResult{
		Status:              resp.GetStatus(),
		RunID:               resp.GetRunId(),
		WorkflowID:          resp.GetWorkflowId(),
		WorkflowType:        resp.GetWorkflowType(),
		FirstExecutionRunID: resp.GetFirstExecutionRunId(),
		Raw:                 raw,
	}, nil
}
