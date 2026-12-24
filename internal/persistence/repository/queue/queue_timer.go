package queue

import (
	"context"
	"errors"
	"fmt"
	"time"
	"uuid"

	"github.com/hambosto/chronos/internal/execution"
	"github.com/hambosto/chronos/internal/persistence"
	"github.com/hambosto/chronos/internal/persistence/query"
	"github.com/jackc/pgx/v5"
)

// ClaimDueActivity claims one due activity timer row lock-first
// (FOR UPDATE SKIP LOCKED inside the caller's transaction).
// Driver not-found translates to persistence.ErrNoRows.
func (r Repository) ClaimDueActivity(ctx context.Context, now time.Time) (execution.TimerRow, error) {
	row, err := r.q.ClaimDueActivityTimer(ctx, now)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return execution.TimerRow{}, persistence.ErrNoRows
		}
		return execution.TimerRow{}, fmt.Errorf("queue: claim due activity timer: %w", err)
	}
	return execution.TimerRow{
		ID: row.ID, NamespaceID: row.NamespaceID, WorkflowID: row.WorkflowID,
		RunID: row.RunID, Kind: row.Kind, FireAt: row.FireAt,
		EventID: row.EventID, Attempt: row.Attempt, Version: row.Version,
		Payload: row.Payload,
	}, nil
}

// NextActivityWait returns the DB-computed milliseconds
// until the nearest pending activity timer (negative when
// none pending): the processor sleeps on database time,
// never the app wall clock (section 18.6).
func (r Repository) NextActivityWait(ctx context.Context) (time.Duration, error) {
	ms, err := r.q.NextActivityTimerWaitMs(ctx)
	if err != nil {
		return 0, fmt.Errorf("queue: next activity timer wait: %w", err)
	}
	if ms < 0 {
		return 0, nil
	}
	return time.Duration(ms) * time.Millisecond, nil
}

// DeleteTimerRow deletes one timer row by id (processor
// consumes the claimed row in the effect transaction).
func (r Repository) DeleteTimerRow(ctx context.Context, id int64) error {
	if _, err := r.q.DeleteTimerTask(ctx, id); err != nil {
		return fmt.Errorf("queue: delete timer task: %w", err)
	}
	return nil
}

// DeleteTimersForActivity deletes all pending activity timers
// for one scheduled activity (terminal cleanup).
func (r Repository) DeleteTimersForActivity(ctx context.Context, namespaceID uuid.UUID, workflowID string, runID uuid.UUID, scheduledEventID int64) error {
	if _, err := r.q.DeleteActivityTimers(ctx, query.DeleteActivityTimersParams{
		NamespaceID: namespaceID, WorkflowID: workflowID, RunID: runID,
		EventID: &scheduledEventID,
	}); err != nil {
		return fmt.Errorf("queue: delete activity timers: %w", err)
	}
	return nil
}

// DeleteTimerForActivityKind deletes pending timers of one
// kind for one scheduled activity (per-attempt cleanup on
// dispatch and retry).
func (r Repository) DeleteTimerForActivityKind(ctx context.Context, namespaceID uuid.UUID, workflowID string, runID uuid.UUID, scheduledEventID int64, kind string) error {
	if _, err := r.q.DeleteActivityTimerByKind(ctx, query.DeleteActivityTimerByKindParams{
		NamespaceID: namespaceID, WorkflowID: workflowID, RunID: runID,
		EventID: &scheduledEventID, Kind: kind,
	}); err != nil {
		return fmt.Errorf("queue: delete activity timer by kind: %w", err)
	}
	return nil
}
