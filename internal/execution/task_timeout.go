package execution

import (
	"time"
)

// Task timeout extension bounds (section 7.2.6): after attempt 3
// the start-to-close timeout is lengthened by ONE exponential
// term — 5s * 2^(attempt-4) — capped at 10 minutes of added
// interval (upstream getStartToCloseTimeout,
// workflow_task_state_machine.go:1467-1491; upstream jitters the
// term to [80%,100%) via ComputeNextDelay, Chronos delivers the
// exact term, DECISIONS audit entry). There is no inter-attempt
// backoff; a failed or timed-out task reschedules immediately
// at the next attempt.
const (
	TaskTimeoutExtensionBase = 5 * time.Second
	TaskTimeoutExtensionCap  = 10 * time.Minute
	// TaskTimeoutExtensionMinAttempts is the upstream
	// workflowTaskRetryBackoffMinAttempts (attempts at or below
	// it get no extension).
	TaskTimeoutExtensionMinAttempts = 3
	TaskTimeoutExtensionFirstStep   = 4
)

// StartedTimeout returns the start-to-close timeout for one
// claimed task: the configured workflow task timeout (default 10s
// when unset, section 7.2.6) plus the post-attempt-3 extension.
func StartedTimeout(claimed *ClaimedTask) time.Duration {
	base := time.Duration(claimed.TaskTimeoutSeconds) * time.Second
	if base <= 0 {
		base = DefaultLeaseTimeout
	}
	if claimed.Attempt <= TaskTimeoutExtensionMinAttempts {
		return base
	}
	// Single exponential term (upstream ComputeNextDelay with
	// numAttempts = attempt-3: initial * coeff^(attempt-4)),
	// capped at the extension cap without accumulating.
	extension := TaskTimeoutExtensionBase
	for step := int32(TaskTimeoutExtensionFirstStep); step < claimed.Attempt; step++ {
		extension *= 2
		if extension >= TaskTimeoutExtensionCap {
			extension = TaskTimeoutExtensionCap
			break
		}
	}
	return base + min(extension, TaskTimeoutExtensionCap)
}
