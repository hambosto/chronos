package virtual

import (
	"context"
	"time"
)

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
