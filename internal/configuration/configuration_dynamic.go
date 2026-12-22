package configuration

import (
	"time"
)

// DynamicConfigPollMinimum is the smallest allowed dynamic-config poll
// interval (section 7.22); the default poll is 10s (D01, M13b.4).
const DynamicConfigPollMinimum = 5 * time.Second

// DynamicConfig holds dynamic-configuration loader settings.
type DynamicConfig struct {
	PollInterval time.Duration `mapstructure:"poll_interval"`
}
