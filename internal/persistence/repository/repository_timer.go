package repository

import (
	"context"
	"fmt"
	"time"

	"github.com/hambosto/chronos/internal/execution"
)

// Timer delegates (section 18.2): the timer-task methods of the
// execution slice's Transaction, each delegating 1:1 to the queue
// repository bound to this transaction.

// InsertTimer inserts one timer task inside the transaction.
func (r Repositories) InsertTimer(ctx context.Context, in *execution.Timer) error {
	if err := r.TaskQueues.InsertTimerRow(ctx, in); err != nil {
		return fmt.Errorf("repository: insert timer: %w", err)
	}
	return nil
}

// DeleteTimersForRun deletes timer tasks for one run.
func (r Repositories) DeleteTimersForRun(ctx context.Context, in execution.Key) error {
	if err := r.TaskQueues.DeleteTimersForRun(ctx, in); err != nil {
		return fmt.Errorf("repository: delete timers for run: %w", err)
	}
	return nil
}

// ClaimDueTimer claims one due timer inside the transaction
// (execution slice surface).
func (r Repositories) ClaimDueTimer(ctx context.Context, now time.Time) (execution.TimerRow, error) {
	v, err := r.TaskQueues.ClaimDue(ctx, now)
	if err != nil {
		return execution.TimerRow{}, fmt.Errorf("repository: claim due timer: %w", err)
	}
	return v, nil
}

// NextTimerWait returns the DB-computed wait until the
// nearest pending claimed-kind timer inside the transaction.
func (r Repositories) NextTimerWait(ctx context.Context) (time.Duration, error) {
	v, err := r.TaskQueues.NextWait(ctx)
	if err != nil {
		return time.Duration(0), fmt.Errorf("repository: next timer wait: %w", err)
	}
	return v, nil
}

// DeleteTimerByScheduledKind deletes pending timers of one
// kind for one scheduled event inside the transaction.
func (r Repositories) DeleteTimerByScheduledKind(ctx context.Context, in execution.Key, scheduledEventID int64, kind string) error {
	if err := r.TaskQueues.DeleteTimerForScheduledKind(ctx, in.NamespaceID, in.WorkflowID, in.RunID, scheduledEventID, kind); err != nil {
		return fmt.Errorf("repository: delete timer by scheduled kind: %w", err)
	}
	return nil
}

// DeleteTimerTask deletes one timer row by id inside the
// transaction (execution slice surface).
func (r Repositories) DeleteTimerTask(ctx context.Context, id int64) error {
	if err := r.TaskQueues.DeleteTimerRow(ctx, id); err != nil {
		return fmt.Errorf("repository: delete timer row: %w", err)
	}
	return nil
}

// DeleteActivityTimers deletes all pending activity timers for
// one scheduled activity inside the transaction.
func (r Repositories) DeleteActivityTimers(ctx context.Context, in execution.Key, scheduledEventID int64) error {
	if err := r.TaskQueues.DeleteTimersForActivity(ctx, in.NamespaceID, in.WorkflowID, in.RunID, scheduledEventID); err != nil {
		return fmt.Errorf("repository: delete activity timers: %w", err)
	}
	return nil
}

// DeleteActivityTimerByKind deletes pending timers of one kind
// for one scheduled activity inside the transaction.
func (r Repositories) DeleteActivityTimerByKind(ctx context.Context, in execution.Key, scheduledEventID int64, kind string) error {
	if err := r.TaskQueues.DeleteTimerForActivityKind(ctx, in.NamespaceID, in.WorkflowID, in.RunID, scheduledEventID, kind); err != nil {
		return fmt.Errorf("repository: delete activity timer by kind: %w", err)
	}
	return nil
}
