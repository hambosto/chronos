// Package bridge is the bridge operation handler API sketch (section 9.4, T13/T35).
package bridge

import (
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
func (e *HandlerError) Error() string { return e.Message }

// UnsuccessfulOperationError reports a completed operation with a
// non-success outcome (state plus failure).
type UnsuccessfulOperationError struct {
	State   string
	Message string
}

// Error returns the unsuccessful operation message.
func (e *UnsuccessfulOperationError) Error() string {
	return fmt.Sprintf("operation %s: %s", e.State, e.Message)
}

// Operation is one registered bridge operation.
type Operation struct {
	name string
}

// NewOperation creates an operation from a typed handler.
func NewOperation(name string, handler any) (*Operation, error) {
	if name == "" {
		return nil, errors.New("bridge: operation name is required")
	}
	if handler == nil {
		return nil, errors.New("bridge: handler is required")
	}
	return &Operation{name: name}, nil
}

// MustNewOperation is NewOperation that panics on error. It is one of
// the few panicking functions in the public API.
func MustNewOperation(name string, handler any) *Operation {
	op, err := NewOperation(name, handler)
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
