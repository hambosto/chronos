package worker

import "errors"

// ErrWorkflowFunctionRequired reports a missing workflow function.
var ErrWorkflowFunctionRequired = errors.New("worker: workflow function is required")

// ErrActivityFunctionRequired reports a missing activity function.
var ErrActivityFunctionRequired = errors.New("worker: activity function is required")

// ErrBridgeHandlerRequired reports a missing bridge handler.
var ErrBridgeHandlerRequired = errors.New("worker: bridge handler is required")

// RegisterWorkflow registers one workflow function.
func (w *Worker) RegisterWorkflow(fn any) error {
	if fn == nil {
		return ErrWorkflowFunctionRequired
	}
	return nil
}

// RegisterActivity registers one activity function or struct method set.
func (w *Worker) RegisterActivity(fn any) error {
	if fn == nil {
		return ErrActivityFunctionRequired
	}
	return nil
}

// RegisterBridge registers bridge operation handlers.
func (w *Worker) RegisterBridge(handler any) error {
	if handler == nil {
		return ErrBridgeHandlerRequired
	}
	return nil
}
