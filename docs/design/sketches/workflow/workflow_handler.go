package workflow

// UpdateHandlerOptions configures an update handler.
type UpdateHandlerOptions struct {
	Validator any
}

// SetQueryHandler registers a query handler. The handler shape is
// func(input) (output, error); it is stored type-erased by the registry.
func SetQueryHandler(ctx Context, name string, handler any) error { return nil }

// SetUpdateHandler registers an update handler with a validator.
func SetUpdateHandler(ctx Context, name string, handler any, opts UpdateHandlerOptions) error {
	return nil
}
