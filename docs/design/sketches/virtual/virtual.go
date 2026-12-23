// Package virtual is the product virtual-time API sketch (W29, section 9.3).
//
// Files (section 18.1): virtual.go (VirtualTimeConfig, VirtualTimeInfo, fast-forward types + operations) — one topic file.
package virtual

import (
	"time"
)

// VirtualTimeConfig enables or disables per-execution virtual time.
type VirtualTimeConfig struct {
	IsEnabled bool
}

// VirtualTimeInfo describes one execution's virtual clock.
type VirtualTimeInfo struct {
	CurrentTime time.Time
	IsEnabled   bool
}
