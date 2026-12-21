package execution

import (
	"time"
)

// TransitionFunc is a pure state transition: commands in, state and
// events out. It performs no I/O and reads no wall-clock: the only
// time it may use is the server timestamp carried on the input batch
// (database now() at transaction start, section 18.6). There is no
// system-clock abstraction in Chronos; IDs are UUIDv7 values carried
// on inputs, never generated from a clock here.
type TransitionFunc func(now time.Time, s State, cmds []Command) (State, []Event, error)
