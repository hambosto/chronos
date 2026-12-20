package bridge

import (
	"context"
	"errors"
	"fmt"
)

// HandlerError is returned by bridge handlers. Retryable is the only
// field the gateway consults when mapping to wire codes (section 9.7).
type HandlerError struct {
	Message   string
	Retryable bool
}

// Error returns the handler error message.
func (e HandlerError) Error() string { return e.Message }

// UnsuccessfulOperationError reports a completed operation with a
// non-success outcome (state plus failure).
type UnsuccessfulOperationError struct {
	State   string
	Message string
}

// Error returns the unsuccessful operation message.
func (e UnsuccessfulOperationError) Error() string {
	return fmt.Sprintf("operation %s: %s", e.State, e.Message)
}

var (
	_ error = HandlerError{}
	_ error = UnsuccessfulOperationError{}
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
		return nil, errors.New("bridge: operation name is required")
	}
	if opts.Handler == nil {
		return nil, errors.New("bridge: handler is required")
	}
	return &Operation{name: opts.Name, handler: opts.Handler}, nil
}

// NewDynamicOperation is the dynamic (any) core under NewOperation.
func NewDynamicOperation(name string, handler any) (*Operation, error) {
	if name == "" {
		return nil, errors.New("bridge: operation name is required")
	}
	if handler == nil {
		return nil, errors.New("bridge: handler is required")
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

// Result is a synchronous operation result.
type Result struct {
	Value any
	Err   error
}

// NewSyncResult wraps a synchronous handler outcome.
func NewSyncResult(v any, err error) Result { return Result{Value: v, Err: err} }
