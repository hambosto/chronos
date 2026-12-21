package proxy

import (
	"context"
	"errors"
	"net/http"

	"go.uber.org/zap"
)

// ErrClientRequired reports a missing client.
var ErrClientRequired = errors.New("proxy: client is required")

// Client is the forwarding boundary the proxy adapts to net/http.
type Client interface {
	// Forward sends one request body to the workflow service.
	Forward(ctx context.Context, method string, req []byte) ([]byte, error)
}

// DefaultMaxBytes caps a proxied request body when Options.MaxBytes is 0.
const DefaultMaxBytes int64 = 16 << 20

// Options configures the proxy handler.
type Options struct {
	DisableHeaderForwarding bool         // false forwards headers by default (product module: via the Connect handler/mux)
	Handler                 http.Handler // non-nil replaces the default forwarding handler
	MaxBytes                int64        // 0 means DefaultMaxBytes
	Logger                  *zap.Logger  // nil means zap.NewNop()
}
