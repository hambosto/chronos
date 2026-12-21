package bridge

import (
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
