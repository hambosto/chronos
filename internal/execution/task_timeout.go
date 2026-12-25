package execution

import (
	"time"
)

// Task timeout extension bounds (section 7.2.6): after attempt 3
// the start-to-close timeout is lengthened by an exponentially
// doubling added interval starting at 5s, capped at 10 minutes of
// added interval. There is no inter-attempt backoff; a failed or
// timed-out task reschedules immediately at the next attempt.
const (
	TaskTimeoutExtensionBase = 5 * time.Second
	TaskTimeoutExtensionCap  = 10 * time.Minute
)

// StartedTimeout returns the start-to-close timeout for one
// claimed task: the configured workflow task timeout (default 10s
// when unset, section 7.2.6) plus the post-attempt-3 extension.
func StartedTimeout(claimed *ClaimedTask) time.Duration {
	base := time.Duration(claimed.TaskTimeoutSeconds) * time.Second
	if base <= 0 {
		base = DefaultLeaseTimeout
	}
	extension := time.Duration(0)
	Step := TaskTimeoutExtensionBase
	for attempt := 3; attempt < int(claimed.Attempt); attempt++ {
		extension += Step
		if extension >= TaskTimeoutExtensionCap {
			extension = TaskTimeoutExtensionCap
			break
		}
		Step *= 2
		Step = min(Step, TaskTimeoutExtensionCap)
	}
	return base + extension
}
