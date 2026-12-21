package worker

import (
	"errors"
)

// RegisterWorkflow registers one workflow function.
func (w *Worker) RegisterWorkflow(fn any) error {
	if fn == nil {
		return errors.New("worker: workflow function is required")
	}
	return nil
}

// RegisterActivity registers one activity function or struct method set.
func (w *Worker) RegisterActivity(fn any) error {
	if fn == nil {
		return errors.New("worker: activity function is required")
	}
	return nil
}

// RegisterBridge registers bridge operation handlers.
func (w *Worker) RegisterBridge(handler any) error {
	if handler == nil {
		return errors.New("worker: bridge handler is required")
	}
	return nil
}
