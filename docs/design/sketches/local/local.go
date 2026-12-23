// Package local is the in-process server API sketch (section 9.4, T16).
//
// Files (section 18.1): local.go (ErrContextRequired at top, Start, Options accumulator + Option funcs — the SDK's one documented functional-options exception, section 18.2).
package local

import (
	"context"
	"errors"
	"fmt"
)

// ErrContextRequired reports a missing context.
var ErrContextRequired = errors.New("local: context is required")

// Start runs the server in-process. Without InterruptOn it is
// non-blocking; with it, Start blocks until signalled or ctx ends.
func Start(ctx context.Context, opts ...Option) error {
	if ctx == nil {
		return ErrContextRequired
	}
	acc := &Options{}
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
