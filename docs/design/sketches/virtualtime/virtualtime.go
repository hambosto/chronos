// Package virtualtime is the product virtual-time API sketch (W29, section 9.3).
package virtualtime

import (
	"context"
	"fmt"
	"time"
)

// VirtualTimeConfig enables or disables per-execution virtual time.
type VirtualTimeConfig struct {
	Enabled bool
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

// FastForwardPollResult is one poll outcome.
type FastForwardPollResult struct {
	Completed    bool
	FailedReason string
}

// FastForwardInterruptedError reports an interrupted fast-forward.
type FastForwardInterruptedError struct {
	FastForwardID string
	TargetID      string
	Reason        string
}

// Error returns the interruption message.
func (e *FastForwardInterruptedError) Error() string {
	return fmt.Sprintf("fast-forward %s interrupted for %s: %s", e.FastForwardID, e.TargetID, e.Reason)
}

// VirtualTimeInfo describes one execution's virtual clock.
type VirtualTimeInfo struct {
	CurrentTime time.Time
	Enabled     bool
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
func PollWorkflowFastForward(ctx context.Context, workflowID string, opts PollWorkflowFastForwardOptions) (FastForwardPollResult, error) {
	return FastForwardPollResult{}, nil
}

// PollScheduleFastForward polls one schedule fast-forward.
func PollScheduleFastForward(ctx context.Context, scheduleID string, opts PollScheduleFastForwardOptions) (FastForwardPollResult, error) {
	return FastForwardPollResult{}, nil
}

// WorkflowCurrentTime returns one workflow's virtual current time.
func WorkflowCurrentTime(ctx context.Context, workflowID string) (time.Time, error) {
	return time.Time{}, nil
}

// ScheduleCurrentTime returns one schedule's virtual current time.
func ScheduleCurrentTime(ctx context.Context, scheduleID string) (time.Time, error) {
	return time.Time{}, nil
}
