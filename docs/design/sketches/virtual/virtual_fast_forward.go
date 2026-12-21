package virtual

import (
	"fmt"
	"time"
)

// FastForwardConfig requests one bounded fast-forward.
type FastForwardConfig struct {
	ID                           string
	Duration                     time.Duration
	EnableFastForwardPropagation bool
}

// FastForwardWorkflowOptions configures a workflow fast-forward.
type FastForwardWorkflowOptions struct {
	Duration                     time.Duration
	EnableFastForwardPropagation bool
}

// FastForwardScheduleOptions configures a schedule fast-forward.
type FastForwardScheduleOptions struct {
	Duration                     time.Duration
	EnableFastForwardPropagation bool
}

// PollWorkflowFastForwardOptions selects a workflow fast-forward to poll.
type PollWorkflowFastForwardOptions struct {
	FastForwardID string
}

// PollScheduleFastForwardOptions selects a schedule fast-forward to poll.
type PollScheduleFastForwardOptions struct {
	FastForwardID string
}

// SetScheduleVirtualTimeOptions configures schedule virtual time.
type SetScheduleVirtualTimeOptions struct {
	Config VirtualTimeConfig
}

// FastForwardInfo describes one fast-forward operation.
type FastForwardInfo struct {
	ID        string
	Duration  time.Duration
	Completed bool
}

// FastForwardPollResult is one poll outcome.
type FastForwardPollResult struct {
	IsCompleted     bool
	FailedReason    string
	FastForwardInfo FastForwardInfo
}

// FastForwardInterruptedError reports an interrupted fast-forward.
type FastForwardInterruptedError struct {
	FastForwardID string
	TargetID      string
	Reason        string
}

// Error returns the interruption message.
func (e FastForwardInterruptedError) Error() string {
	return fmt.Sprintf("fast-forward %s interrupted for %s: %s", e.FastForwardID, e.TargetID, e.Reason)
}
