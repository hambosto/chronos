package execution

import (
	"fmt"

	"github.com/hambosto/chronos/internal/settings"
)

// ValidateStartTimer checks one normalized StartTimer against
// the locked mutable state and the batch already accepted
// (section 7.5, Appendix D.1/D.2): required timer ID, Appendix
// A identifier limits, non-negative duration, and timer ID
// uniqueness among open timers (plus this batch). Failures are
// ErrInvalidCommand with the Appendix D cause named.
func (s *Service) ValidateStartTimer(attrs TimerAttributes, mutable *MutableState, batch map[string]bool) error {
	if attrs.TimerID == "" {
		return fmt.Errorf("execution: %w: BadStartTimerAttributes: timer_id is required", ErrInvalidCommand)
	}
	limits := settings.Defaults()
	if verdict := limits.CheckIdentifier(len(attrs.TimerID)); verdict.Level == settings.LevelError {
		return fmt.Errorf("execution: %w: BadStartTimerAttributes: %s", ErrInvalidCommand, verdict.Cause)
	}
	if attrs.StartToFireNs < 0 {
		return fmt.Errorf("execution: %w: BadStartTimerAttributes: negative start_to_fire_timeout", ErrInvalidCommand)
	}
	if batch[attrs.TimerID] {
		return fmt.Errorf("execution: %w: StartTimerDuplicateId: %s", ErrInvalidCommand, attrs.TimerID)
	}
	if _, open := mutable.Timers[attrs.TimerID]; open {
		return fmt.Errorf("execution: %w: StartTimerDuplicateId: %s", ErrInvalidCommand, attrs.TimerID)
	}
	return nil
}

// ValidateCancelTimer checks one CancelTimer against the
// locked mutable state and this batch's accepted starts and
// cancels (section 7.5, Appendix D.1/D.2): the timer must be
// open (or started earlier in this batch) and not already
// canceled in this batch. Failures are ErrInvalidCommand with
// the Appendix D cause named.
func (s *Service) ValidateCancelTimer(attrs TimerCancelAttributes, mutable *MutableState, batchStarted, batchCanceled map[string]bool) error {
	if attrs.TimerID == "" {
		return fmt.Errorf("execution: %w: BadCancelTimerAttributes: timer_id is required", ErrInvalidCommand)
	}
	if batchCanceled[attrs.TimerID] {
		return fmt.Errorf("execution: %w: BadCancelTimerAttributes: timer %s already canceled", ErrInvalidCommand, attrs.TimerID)
	}
	if _, open := mutable.Timers[attrs.TimerID]; open {
		return nil
	}
	if batchStarted[attrs.TimerID] {
		return nil
	}
	return fmt.Errorf("execution: %w: BadCancelTimerAttributes: unknown timer %s", ErrInvalidCommand, attrs.TimerID)
}
