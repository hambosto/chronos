package execution

import (
	"fmt"

	"github.com/hambosto/chronos/internal/settings"
)

// ValidateScheduleActivity checks one normalized ScheduleActivity
// against the locked mutable state and the batch already accepted
// (section 7.4, Appendix D.1): required identity fields, Appendix
// A identifier/payload limits, the timeout pair rule (Appendix B:
// at least one of start-to-close/schedule-to-close, with
// start-to-close already defaulted from schedule-to-close),
// open-activity ID uniqueness, and the pending-activity limit.
// Failures are ErrInvalidCommand with the Appendix D cause named.
func (s *Service) ValidateScheduleActivity(attrs *ActivityAttributes, mutable *MutableState, batch map[string]bool) error {
	if attrs.ActivityID == "" || attrs.ActivityType == "" || attrs.TaskQueue == "" {
		return fmt.Errorf("execution: %w: BadScheduleActivityAttributes: activity_id, activity_type and task_queue are required", ErrInvalidCommand)
	}
	limits := settings.Defaults()
	for _, id := range []string{
		attrs.ActivityID,
		attrs.ActivityType,
		attrs.TaskQueue,
	} {
		if verdict := limits.CheckIdentifier(len(id)); verdict.Level == settings.LevelError {
			return fmt.Errorf("execution: %w: BadScheduleActivityAttributes: %s", ErrInvalidCommand, verdict.Cause)
		}
	}
	if verdict := limits.CheckPayload(int64(len(attrs.Input))); verdict.Level == settings.LevelError {
		return fmt.Errorf("execution: %w: PayloadsTooLarge", ErrInvalidCommand)
	}
	if attrs.ScheduleToStartNs < 0 || attrs.StartToCloseNs < 0 ||
		attrs.ScheduleToCloseNs < 0 || attrs.HeartbeatTimeoutNs < 0 {
		return fmt.Errorf("execution: %w: BadScheduleActivityAttributes: negative timeout", ErrInvalidCommand)
	}
	if attrs.StartToCloseNs == 0 && attrs.ScheduleToCloseNs == 0 {
		return fmt.Errorf("execution: %w: BadScheduleActivityAttributes: start-to-close or schedule-to-close is required", ErrInvalidCommand)
	}
	if attrs.Priority < 1 || attrs.Priority > 5 {
		return fmt.Errorf("execution: %w: BadScheduleActivityAttributes: priority out of range", ErrInvalidCommand)
	}
	if attrs.RetryPolicy != nil {
		policy := attrs.RetryPolicy
		if policy.InitialIntervalNs < 0 || policy.BackoffCoefficient < 0 ||
			policy.MaximumIntervalNs < 0 || policy.MaximumAttempts < 0 {
			return fmt.Errorf("execution: %w: BadScheduleActivityAttributes: invalid retry policy", ErrInvalidCommand)
		}
		if policy.MaximumIntervalNs < policy.InitialIntervalNs {
			return fmt.Errorf("execution: %w: BadScheduleActivityAttributes: maximum interval below initial interval", ErrInvalidCommand)
		}
	}
	if batch[attrs.ActivityID] {
		return fmt.Errorf("execution: %w: ScheduleActivityDuplicateId: %s", ErrInvalidCommand, attrs.ActivityID)
	}
	if _, open := mutable.Activities[attrs.ActivityID]; open {
		return fmt.Errorf("execution: %w: ScheduleActivityDuplicateId: %s", ErrInvalidCommand, attrs.ActivityID)
	}
	if int64(len(mutable.Activities)+len(batch)+1) > limits.MaxPendingActivities {
		return fmt.Errorf("execution: %w: PendingActivitiesLimitExceeded", ErrInvalidCommand)
	}
	return nil
}
