package client

import (
	"fmt"

	"go.uber.org/zap"
)

// Client is a Chronos client. It is safe for concurrent use.
type Client struct {
	opts   Options
	logger *zap.Logger
}

// New constructs a Client. It performs no network I/O (connections are
// lazy), so it takes no context.Context.
func New(opts Options) (*Client, error) {
	if err := opts.Validate(); err != nil {
		return nil, fmt.Errorf("client options: %w", err)
	}
	logger := opts.Logger
	if logger == nil {
		logger = zap.NewNop()
	}
	return &Client{opts: opts, logger: logger}, nil
}

// Close releases client resources. It is idempotent.
func (c *Client) Close() error { return nil }
