package execution

// TimerStore surface (section 18.2): the timer-task port,
// declared alongside the timer types it carries.

import (
	"context"
	"time"
	"uuid"
)

// TimerStore is the timer-task surface: insert, claim due, and
// delete user/activity timers.
type TimerStore interface {
	// InsertTimer inserts one timer task.
	InsertTimer(ctx context.Context, in *Timer) error
	// ClaimDueTimer claims one due timer row lock-first
	// inside the caller's transaction (activity timeouts and
	// user timers; widened per milestone).
	ClaimDueTimer(ctx context.Context, now time.Time) (TimerRow, error)
	// NextTimerWait returns the DB-computed wait until the
	// nearest pending claimed-kind timer.
	NextTimerWait(ctx context.Context) (time.Duration, error)
	// DeleteTimerTask deletes one timer row by id.
	DeleteTimerTask(ctx context.Context, id int64) error
	// DeleteTimerByScheduledKind deletes pending timers of
	// one kind for one scheduled event (user-timer cancel).
	DeleteTimerByScheduledKind(ctx context.Context, in Key, ScheduledEventID int64, kind string) error
	// DeleteActivityTimers deletes all pending activity timers
	// for one scheduled activity.
	DeleteActivityTimers(ctx context.Context, in Key, ScheduledEventID int64) error
	// DeleteActivityTimerByKind deletes pending timers of one
	// kind for one scheduled activity.
	DeleteActivityTimerByKind(ctx context.Context, in Key, ScheduledEventID int64, kind string) error
	// DeleteTimersForRun deletes timer tasks for one run.
	DeleteTimersForRun(ctx context.Context, in Key) error
}

// TimerRow is one claimed timer task row (processor input).
type TimerRow struct {
	FireAt      time.Time
	EventID     *int64
	Attempt     *int32
	WorkflowID  string
	Kind        string
	Payload     []byte
	ID          int64
	Version     int64
	NamespaceID uuid.UUID
	RunID       uuid.UUID
}

// Timer is one timer task inserted inside a transaction.
type Timer struct {
	FireAt      time.Time
	EventID     *int64
	Attempt     *int32
	WorkflowID  string
	Kind        string
	Payload     []byte
	Version     int64
	NamespaceID uuid.UUID
	RunID       uuid.UUID
}
