package virtual

import (
	"context"
	"fmt"
	"time"
)

// VirtualTimeConfig enables or disables per-execution virtual time.
type VirtualTimeConfig struct {
	IsEnabled bool
}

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

var _ error = FastForwardInterruptedError{}

// VirtualTimeInfo describes one execution's virtual clock.
type VirtualTimeInfo struct {
	CurrentTime time.Time
	IsEnabled   bool
}

// FastForwardWorkflow advances one workflow's virtual clock.
func FastForwardWorkflow(ctx context.Context, workflowID string, opts FastForwardWorkflowOptions) error {
	return nil
}

// FastForwardSchedule advances one schedule's virtual clock.
func FastForwardSchedule(ctx context.Context, scheduleID string, opts FastForwardScheduleOptions) error {
	return nil
}

// PollWorkflowFastForward polls one workflow fast-forward.
func PollWorkflowFastForward(
	ctx context.Context,
	workflowID string,
	opts PollWorkflowFastForwardOptions,
) (FastForwardPollResult, error) {
	return FastForwardPollResult{}, nil
}

// PollScheduleFastForward polls one schedule fast-forward.
func PollScheduleFastForward(
	ctx context.Context,
	scheduleID string,
	opts PollScheduleFastForwardOptions,
) (FastForwardPollResult, error) {
	return FastForwardPollResult{}, nil
}

// SetScheduleVirtualTime sets one schedule's virtual-time config.
func SetScheduleVirtualTime(
	ctx context.Context,
	scheduleID string,
	opts SetScheduleVirtualTimeOptions,
) error {
	return nil
}

// WorkflowVirtualTimeInfo returns one workflow's virtual-time info.
func WorkflowVirtualTimeInfo(ctx context.Context, workflowID string) (VirtualTimeInfo, error) {
	return VirtualTimeInfo{}, nil
}

// ScheduleVirtualTimeInfo returns one schedule's virtual-time info.
func ScheduleVirtualTimeInfo(ctx context.Context, scheduleID string) (VirtualTimeInfo, error) {
	return VirtualTimeInfo{}, nil
}

// WorkflowCurrentTime returns one workflow's virtual current time.
func WorkflowCurrentTime(ctx context.Context, workflowID string) (time.Time, error) {
	return time.Time{}, nil
}

// ScheduleCurrentTime returns one schedule's virtual current time.
func ScheduleCurrentTime(ctx context.Context, scheduleID string) (time.Time, error) {
	return time.Time{}, nil
}
