// Package clock defines the single injectable time standard (section 18.6).
package clock

import "time"

// Clock is the time source for engine, dispatcher and background loops.
// Implementations: a real clock in production, a fake in tests.
type Clock interface {
	Now() time.Time
	NewTimer(d time.Duration) Timer
}

// Timer mirrors the time.Timer surface the server loops need.
type Timer interface {
	Chan() <-chan time.Time
	Stop() bool
	Reset(d time.Duration) bool
}
