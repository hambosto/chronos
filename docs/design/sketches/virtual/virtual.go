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
