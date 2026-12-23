package execution

import "time"

// Task timeout extension bounds (section 7.2.6): after attempt 3
// the start-to-close timeout is lengthened by an exponentially
// doubling added interval starting at 5s, capped at 10 minutes of
// added interval. There is no inter-attempt backoff; a failed or
// timed-out task reschedules immediately at the next attempt.
const (
	taskTimeoutExtensionBase = 5 * time.Second
	taskTimeoutExtensionCap  = 10 * time.Minute
)

// StartedTimeout returns the start-to-close timeout for this
// claim: the configured workflow task timeout (default 10s when
// unset, section 7.2.6) plus the post-attempt-3 extension.
func (c ClaimedTask) StartedTimeout() time.Duration {
	base := time.Duration(c.TaskTimeoutSeconds) * time.Second
	if base <= 0 {
		base = 10 * time.Second
	}
	extension := time.Duration(0)
	step := taskTimeoutExtensionBase
	for attempt := 3; attempt < int(c.Attempt); attempt++ {
		extension += step
		if extension >= taskTimeoutExtensionCap {
			extension = taskTimeoutExtensionCap
			break
		}
		step *= 2
		if step > taskTimeoutExtensionCap {
			step = taskTimeoutExtensionCap
		}
	}
	return base + extension
}
