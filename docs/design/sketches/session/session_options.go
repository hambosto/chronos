package session

import (
	"time"
)

// Options configures one host session. CreationTimeout and
// ExecutionTimeout are required and have no defaults.
type Options struct {
	CreationTimeout  time.Duration // required; 0 is invalid
	ExecutionTimeout time.Duration // required; 0 is invalid
	HeartbeatTimeout time.Duration // 0 means the 20s default
}
