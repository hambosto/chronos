package client

import (
	"context"
)

// WorkflowOptions starts one workflow execution.
type WorkflowOptions struct {
	ID        string
	Type      string
	TaskQueue string
	Args      []any
}

// WorkflowHandle refers to one workflow execution.
type WorkflowHandle struct {
	id         string
	runID      string
	firstRunID string
}

// ID returns the workflow ID.
func (h *WorkflowHandle) ID() string { return h.id }

// RunID returns the current run ID.
func (h *WorkflowHandle) RunID() string { return h.runID }

// FirstExecutionRunID returns the first execution's run ID.
func (h *WorkflowHandle) FirstExecutionRunID() string { return h.firstRunID }

// Result is a workflow's terminal outcome payload.
type Result struct {
	Payload []byte
}

// Get waits for the workflow result.
func (h *WorkflowHandle) Get(ctx context.Context) (Result, error) { return Result{}, nil }

// Cancel requests cooperative cancellation.
func (h *WorkflowHandle) Cancel(ctx context.Context) error { return nil }

// Signal delivers one signal to the workflow.
func (h *WorkflowHandle) Signal(ctx context.Context, name string, arg any) error { return nil }
