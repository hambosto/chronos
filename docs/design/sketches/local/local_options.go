package local

import (
	"os"

	"go.uber.org/zap"
)

// Options accumulates functional options for Start.
type Options struct {
	logger       *zap.Logger
	config       string
	interrupt    <-chan os.Signal
	interruptSet bool
}

// Option configures Start. Functional options are used here, and only
// here in the SDK, because options are composable overlays on a
// constructor with no required arguments (section 9.7).
type Option func(*Options) error

// WithLogger sets the server logger.
func WithLogger(logger *zap.Logger) Option {
	return func(o *Options) error { o.logger = logger; return nil }
}

// WithConfig sets an explicit config file path.
func WithConfig(path string) Option {
	return func(o *Options) error { o.config = path; return nil }
}

// InterruptOn blocks Start until ch delivers, then gracefully stops.
// A nil channel blocks until the process is killed.
func InterruptOn(ch <-chan os.Signal) Option {
	return func(o *Options) error { o.interrupt = ch; o.interruptSet = true; return nil }
}
