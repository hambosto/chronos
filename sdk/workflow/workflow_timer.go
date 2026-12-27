package workflow

import (
	"encoding/json/v2"
	"errors"
	"fmt"
	"strconv"
	"time"
)

// ErrNegativeTimerDuration reports NewTimer/Sleep with a
// negative duration (upstream callback error,
// internal_event_handlers.go:927-930).
var ErrNegativeTimerDuration = errors.New("workflow: negative timer duration")

// TimerIDAttrKey is the StartTimer timer_id attribute key (Appendix D.1).
const TimerIDAttrKey = "timer_id"

// Timer is one durable server timer (section 7.5): its row
// lives in timer_tasks, so a sleeping workflow holds no worker
// memory. Get parks until TimerFired resolves it (or
// TimerCanceled resolves it with ErrCanceled).
type Timer struct {
	future        *Future[any]
	sched         *Scheduler
	id            string
	cancelEmitted bool
}

// Get blocks until the timer fires or is canceled.
func (t *Timer) Get(ctx Context) error {
	_, err := t.future.Get(ctx)
	return err
}

// GetID returns the workflow-scoped timer ID.
func (t *Timer) GetID() string { return t.id }

// Ready reports whether the timer already fired or canceled.
func (t *Timer) Ready() bool { return t.future.Ready() }

// Cancel emits one CancelTimer command for a pending timer
// (section 7.5): the server appends TimerCanceled and the
// future resolves with ErrCanceled on the next task. Cancel
// on a fired, canceled, or already-canceling timer is a no-op.
func (t *Timer) Cancel() {
	if t.sched == nil || t.cancelEmitted || t.future.Ready() {
		return
	}
	t.cancelEmitted = true
	attrs, err := json.Marshal(map[string]any{TimerIDAttrKey: t.id}, json.Deterministic(true))
	if err != nil {
		return
	}
	t.sched.commands = append(t.sched.commands, Command{
		Kind:  "CancelTimer",
		Attrs: attrs,
	})
}

// RecordedTimer is one TimerStarted already present in the
// delivered history (recorded-outcome feeding, section 7.3):
// the worker builds these from history before running workflow
// code; NewTimer consumes them positionally and resolves
// futures from fired/canceled outcomes without re-emitting
// commands.
type RecordedTimer struct {
	TimerID        string
	StartedEventID int64
	StartToFireNs  int64
	Fired          bool
	Canceled       bool
}

// NewTimer starts a durable timer firing after d and returns
// its handle (section 7.5). Timer IDs are deterministic
// sequence IDs ("1", "2", ...), unique among open timers.
// Upstream parity (internal_event_handlers.go:926-934): a
// negative duration resolves the future with an error and
// consumes no sequence ID; zero resolves immediately with no
// command and no sequence ID consumed.
func NewTimer(ctx Context, duration time.Duration) *Timer {
	future, settable := NewSettableFuture[any]()
	scope, ok := ctx.(*SchedulerScope)
	if !ok || scope.sched == nil {
		settable.ResolveFirst(nil, ErrNoScheduler)
		return &Timer{future: future}
	}
	sched := scope.sched
	future.SetWake(sched.Wake)
	if duration < 0 {
		settable.ResolveFirst(nil, fmt.Errorf("workflow: negative duration provided %v: %w", duration, ErrNegativeTimerDuration))
		return &Timer{future: future, sched: sched}
	}
	if duration == 0 {
		settable.ResolveFirst(nil, nil)
		return &Timer{future: future, sched: sched}
	}
	seq := sched.timerSeq
	sched.timerSeq++
	timerID := strconv.Itoa(seq + 1)
	timer := &Timer{
		future: future,
		id:     timerID,
		sched:  sched,
	}
	// Recorded-outcome feeding: consume the next recorded
	// start positionally (section 7.3).
	if sched.timerIndex < len(sched.recordedTimers) {
		rec := sched.recordedTimers[sched.timerIndex]
		if rec.TimerID != timerID {
			settable.ResolveFirst(nil, fmt.Errorf("workflow: event %d (TimerStarted): timer mismatch produced %s recorded %s: %w",
				rec.StartedEventID, timerID, rec.TimerID, ErrNonDeterminism))
			return timer
		}
		// Zero-crossing duration changes are non-deterministic
		// (section 7.2 compatibility); nonzero-to-nonzero is
		// compatible and keeps the recorded outcome.
		if (duration == 0) != (rec.StartToFireNs == 0) {
			settable.ResolveFirst(nil, fmt.Errorf("workflow: event %d (TimerStarted): timer duration zero-crossing produced %dns recorded %dns: %w",
				rec.StartedEventID, int64(duration), rec.StartToFireNs, ErrNonDeterminism))
			return timer
		}
		sched.timerIndex++
		switch {
		case rec.Fired:
			settable.ResolveFirst(nil, nil)
		case rec.Canceled:
			settable.ResolveFirst(nil, ErrCanceled)
		default:
			// Recorded but pending: leave the future pending;
			// Get parks to the task boundary.
		}
		return timer
	}
	// Fresh start: emit the command; the future resolves when
	// the fired/canceled event is fed in a later task.
	attrs, err := json.Marshal(map[string]any{
		TimerIDAttrKey:             timerID,
		"start_to_fire_timeout_ns": int64(duration),
	}, json.Deterministic(true))
	if err != nil {
		settable.ResolveFirst(nil, NewApplicationError("timer attrs encode failed", "PayloadsTooLarge", true))
		return timer
	}
	sched.commands = append(sched.commands, Command{
		Kind:  "StartTimer",
		Attrs: attrs,
	})
	return timer
}

// Sleep parks the current coroutine on a durable timer until
// it fires (section 7.5): no worker memory is held while
// asleep. Cancellation of the workflow context resolves with
// the teardown error.
func Sleep(ctx Context, d time.Duration) error {
	return NewTimer(ctx, d).Get(ctx)
}
