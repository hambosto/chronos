package execution

import (
	"context"
	"encoding/json/jsontext"
)

// ApplyActivityTimer applies one claimed activity timer row's
// effect (section 7.4/7.5) inside the caller's transaction.
// Validity is judged against mutable state (status, attempt,
// heartbeat version): superseded rows are no-ops, the row
// itself is already consumed by the caller.
func (s *Service) ApplyActivityTimer(
	ctx context.Context,
	txn *Transaction,
	row *Execution,
	mutable *MutableState,
	act *ActivityState,
	actKey string,
	timer *TimerRow,
) error {
	var timeoutKind string
	switch timer.Kind {
	case TimerActivityScheduleToStart:
		timeoutKind = TimeoutKindScheduleToStart
		if act.Status != ActivityStatusScheduled || timer.Attempt == nil || act.Attempt != *timer.Attempt {
			return nil
		}
	case TimerActivityStartToClose:
		timeoutKind = TimeoutKindStartToClose
		if act.Status != ActivityStatusRunning || timer.Attempt == nil || act.Attempt != *timer.Attempt {
			return nil
		}
	case TimerActivityScheduleToClose:
		timeoutKind = TimeoutKindScheduleToClose
	case TimerActivityHeartbeat:
		timeoutKind = TimeoutKindHeartbeat
		if act.Status != ActivityStatusRunning || timer.Attempt == nil ||
			act.Attempt != *timer.Attempt || timer.Version != act.HeartbeatCount {
			return nil
		}
	default:
		return nil
	}
	// Schedule-to-start expiry is non-retryable by design
	// (Appendix B): terminal timeout, policy bypassed.
	// Schedule-to-close is the overall deadline: terminal
	// regardless of attempt. Both terminal-append directly;
	// start-to-close and heartbeat go through the retry
	// policy (ResolveActivityFailure).
	if timer.Kind == TimerActivityScheduleToStart || timer.Kind == TimerActivityScheduleToClose {
		return s.AppendActivityTerminal(
			ctx, txn, row, mutable, act, actKey,
			EventActivityTimedOut,
			jsontext.Value(ActivityTimeoutFailure(timeoutKind, act.HeartbeatDetails)),
			"TimeoutError", RetryStateTimeout,
		)
	}
	_, err := s.ResolveActivityFailure(
		ctx, txn, row, mutable, act, actKey,
		jsontext.Value(ActivityTimeoutFailure(timeoutKind, act.HeartbeatDetails)),
		"TimeoutError", timeoutKind,
	)
	return err
}
