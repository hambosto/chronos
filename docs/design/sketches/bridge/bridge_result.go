package bridge

// Result is a synchronous operation result.
type Result struct {
	Value any
	Err   error
}

// NewSyncResult wraps a synchronous handler outcome.
func NewSyncResult(v any, err error) Result { return Result{Value: v, Err: err} }
