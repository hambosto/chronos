// Package approval is the human-approval primitive sketch (section 9.3, X04).
//
// Files (section 18.1): approval.go only — Options, Decision and Request are the one approval concern, kept together under the tiny-cohesive exception (section 18.1(f)).
package approval

import (
	"time"

	"chronos/design/sketches/workflow"
)

// Options configures one approval request.
//
// approval.go is the package's only file: Options, Decision and
// Request change together for the one approval reason, so the tiny-
// cohesive exception (section 18.1(f)) keeps them in one file.
type Options struct {
	Title   string
	Timeout time.Duration // 0 means the 24h default
}

// Decision is the outcome of an approval after its timeout or verdict.
type Decision struct {
	approved bool
}

// IsApproved reports whether the approval was granted.
func (d Decision) IsApproved() bool { return d.approved }

// Request creates an approval and waits for a verdict or timeout.
// It runs inside workflow code, so it takes workflow.Context.
func Request(ctx workflow.Context, opts Options) Decision {
	return Decision{}
}
