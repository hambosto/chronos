package workflow

import (
	"time"
)

// Sleep suspends the workflow for d of workflow time.
func Sleep(ctx Context, d time.Duration) error { return nil }

// Timer is a pending workflow timer.
type Timer struct{}

// NewTimer creates a workflow timer.
func NewTimer(ctx Context, d time.Duration) *Timer { return &Timer{} }

// Get waits until the timer fires.
func (t *Timer) Get(ctx Context) error { return nil }
