package worker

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
