package activity

import (
	"errors"
)

// ErrCompletionPending is returned to complete an activity asynchronously.
var ErrCompletionPending = errors.New("activity: completion pending")

// ErrPaused is reported via context.Cause after an operator pause.
var ErrPaused = errors.New("activity: paused")

// ErrReset is reported via context.Cause after an operator reset.
var ErrReset = errors.New("activity: reset")
