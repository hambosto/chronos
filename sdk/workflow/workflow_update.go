package workflow

import (
	"errors"
	"fmt"
)

// ErrUpdateRejected wraps a validator rejection: the SDK
// returns it to the caller as a rejected-stage outcome and
// records no history event (section 7.6).
var ErrUpdateRejected = errors.New("workflow: update rejected by validator")

// ErrUpdateHandlerPanicked converts a panicking update handler
// into a failed update outcome; the recovered value rides
// wrapped (%v).
var ErrUpdateHandlerPanicked = errors.New("workflow: update handler panicked")

// UpdateHandlerFunc runs one accepted update (section 7.6):
// input is the raw update input payload bytes; the returned
// value becomes the completed outcome.
type UpdateHandlerFunc func(input []byte) (any, error)

// UpdateValidatorFunc gates one update before acceptance
// (section 7.6): a non-nil return rejects the update with
// no history written.
type UpdateValidatorFunc func(input []byte) error

// SetUpdateHandler registers the validator and handler for
// one update name (section 7.6).
func SetUpdateHandler(ctx Context, name string, validator UpdateValidatorFunc, handler UpdateHandlerFunc) error {
	scope, ok := ctx.(*SchedulerScope)
	if !ok || scope.sched == nil {
		return ErrNoScheduler
	}
	if handler == nil {
		return ErrNoScheduler
	}
	if scope.sched.updateHandlers == nil {
		scope.sched.updateHandlers = map[string]UpdateHandlerEntry{}
	}
	scope.sched.updateHandlers[name] = UpdateHandlerEntry{
		Validator: validator,
		Handler:   handler,
	}
	return nil
}

// UpdateHandlerEntry bundles one update name's validator and
// handler (nil validator accepts everything).
type UpdateHandlerEntry struct {
	Validator UpdateValidatorFunc
	Handler   UpdateHandlerFunc
}

// UpdateHandlerFor returns the entry registered for name
// during this task execution (worker update dispatch).
func (s *Scheduler) UpdateHandlerFor(name string) (UpdateHandlerEntry, bool) {
	entry, ok := s.updateHandlers[name]
	return entry, ok
}

// RunUpdateHandler runs one update handler, converting a
// panic into an error so a bad handler completes the update
// with a failure instead of crashing the worker (section
// 7.6).
func (s *Scheduler) RunUpdateHandler(entry UpdateHandlerEntry, input []byte) (result any, err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			result = nil
			err = fmt.Errorf("%w: %v", ErrUpdateHandlerPanicked, recovered)
		}
	}()
	if entry.Validator != nil {
		if verr := entry.Validator(input); verr != nil {
			return nil, fmt.Errorf("%w: %w", ErrUpdateRejected, verr)
		}
	}
	return entry.Handler(input)
}
