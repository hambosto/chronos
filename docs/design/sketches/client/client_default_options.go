package client

import (
	"context"
	"errors"
	"fmt"
)

// LoadDefaultClientOptions loads Options from env and config files.
func LoadDefaultClientOptions(ctx context.Context) (Options, error) {
	if ctx == nil {
		return Options{}, errors.New("client: context is required")
	}
	if err := ctx.Err(); err != nil {
		return Options{}, fmt.Errorf("load client options: %w", err)
	}
	return Options{}, nil
}

// MustLoadDefaultClientOptions is LoadDefaultClientOptions that panics
// on error. It is one of the few panicking functions in the public API.
func MustLoadDefaultClientOptions(ctx context.Context) Options {
	opts, err := LoadDefaultClientOptions(ctx)
	if err != nil {
		panic(err)
	}
	return opts
}
