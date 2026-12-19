// Package approval is the human-approval primitive sketch (section 9.3, X04).
package approval

import (
	"chronos/design/sketches/workflow"
	"time"
)

// Options configures one approval request.
type Options struct {
	Title   string
	Timeout time.Duration // 0 means the 24h default
}

// Decision is the outcome of an approval after its timeout or verdict.
type Decision struct {
	approved bool
}

// Approved reports whether the approval was granted.
func (d Decision) Approved() bool { return d.approved }

// Request creates an approval and waits for a verdict or timeout.
// It runs inside workflow code, so it takes workflow.Context.
func Request(ctx workflow.Context, opts Options) Decision {
	return Decision{}
}
