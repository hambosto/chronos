package workflow

import (
	"time"
)

// Context is the workflow-internal trusted context. It is not a
// context.Context and must never be converted into one.
type Context interface {
	Done() <-chan struct{}
	Err() error
	Deadline() (time.Time, bool)
	Value(key any) any
}
