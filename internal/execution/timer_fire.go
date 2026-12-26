package execution

import (
	"context"
	"encoding/json/v2"
	"fmt"
)

// ApplyTimerFired applies one claimed user-timer row's effect
// (section 7.5) inside the caller's transaction: it records
// TimerFired, removes the open timer, and delivers the event
// (buffered behind an outstanding workflow task, section
// 7.2.5, or appended directly followed by a fresh workflow
// task). The caller holds the execution lock, validated the
// timer is open, and already consumed the timer row.
func (s *Service) ApplyTimerFired(
	ctx context.Context,
	txn *Transaction,
	row *Execution,
	mutable *MutableState,
	timer *TimerState,
	key string,
) error {
	data, err := json.Marshal(struct {
		TimerID        string `json:"timer_id"`
		StartedEventID int64  `json:"started_event_id"`
	}{
		TimerID:        timer.ID,
		StartedEventID: timer.ScheduledEventID,
	}, json.Deterministic(true))
	if err != nil {
		return fmt.Errorf("execution: timer fired data: %w", err)
	}
	delete(mutable.Timers, key)
	return s.DeliverEvents(ctx, txn, row, mutable, []Event{{
		NamespaceID: row.NamespaceID,
		WorkflowID:  row.WorkflowID,
		RunID:       row.RunID,
		Type:        EventTimerFired,
		Timestamp:   txn.Clock.Now(),
		Data:        data,
	}})
}
