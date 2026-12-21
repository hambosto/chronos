package bridge

import (
	"context"
)

// Operation is one registered bridge operation.
type Operation struct {
	name    string
	handler any
}

// OperationOptions configures one typed bridge operation.
type OperationOptions[TIn any, TOut any] struct {
	Name    string
	Handler func(context.Context, TIn) (TOut, error)
}

// NewOperation is the typed facade over the dynamic core. The handler
// is stored type-erased; the registry matches by operation name.
func NewOperation[TIn, TOut any](opts OperationOptions[TIn, TOut]) (*Operation, error) {
	if opts.Name == "" {
		return nil, ErrOperationNameRequired
	}
	if opts.Handler == nil {
		return nil, ErrHandlerRequired
	}
	return &Operation{name: opts.Name, handler: opts.Handler}, nil
}

// NewDynamicOperation is the dynamic (any) core under NewOperation.
func NewDynamicOperation(name string, handler any) (*Operation, error) {
	if name == "" {
		return nil, ErrOperationNameRequired
	}
	if handler == nil {
		return nil, ErrHandlerRequired
	}
	return &Operation{name: name, handler: handler}, nil
}

// MustNewOperation is NewOperation that panics on error. It is one of
// the few panicking functions in the public API.
func MustNewOperation[TIn, TOut any](opts OperationOptions[TIn, TOut]) *Operation {
	op, err := NewOperation(opts)
	if err != nil {
		panic(err)
	}
	return op
}

// MustNewDynamicOperation is NewDynamicOperation that panics on error.
func MustNewDynamicOperation(name string, handler any) *Operation {
	op, err := NewDynamicOperation(name, handler)
	if err != nil {
		panic(err)
	}
	return op
}
