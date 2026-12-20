// Package local is the in-process server API sketch (section 9.4, T16).
package local

import (
	"context"
	"errors"
	"os"

	"go.uber.org/zap"
)

// options accumulates functional options for Start.
type options struct {
	logger    *zap.Logger
	config    string
	interrupt <-chan os.Signal
}

// Option configures Start. Functional options are used here, and only
// here in the SDK, because options are composable overlays on a
// constructor with no required arguments (section 9.7).
type Option func(*options)

// WithLogger sets the server logger.
func WithLogger(logger *zap.Logger) Option {
	return func(o *options) { o.logger = logger }
}

// WithConfig sets an explicit config file path.
func WithConfig(path string) Option {
	return func(o *options) { o.config = path }
}

// InterruptOn blocks Start until ch delivers, then gracefully stops.
// A nil channel blocks until the process is killed.
func InterruptOn(ch <-chan os.Signal) Option {
	return func(o *options) { o.interrupt = ch }
}

// Start runs the server in-process. Without InterruptOn it is
// non-blocking; with it, Start blocks until signalled or ctx ends.
func Start(ctx context.Context, opts ...Option) error {
	if ctx == nil {
		return errors.New("local: context is required")
	}
	acc := &options{}
	for _, opt := range opts {
		opt(acc)
	}
	if acc.interrupt == nil {
		return nil
	}
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-acc.interrupt:
		return nil
	}
}
