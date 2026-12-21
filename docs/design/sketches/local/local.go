package local

import (
	"context"
	"errors"
	"fmt"
)

// Start runs the server in-process. Without InterruptOn it is
// non-blocking; with it, Start blocks until signalled or ctx ends.
func Start(ctx context.Context, opts ...Option) error {
	if ctx == nil {
		return errors.New("local: context is required")
	}
	acc := &options{}
	for _, opt := range opts {
		if opt == nil {
			continue
		}
		if err := opt(acc); err != nil {
			return fmt.Errorf("local: option: %w", err)
		}
	}
	if !acc.interruptSet {
		return nil
	}
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-acc.interrupt:
		return nil
	}
}
