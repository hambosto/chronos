package proxy

import (
	"context"
	"errors"
	"io"
	"net/http"

	"go.uber.org/zap"
)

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

// NewHandler returns an http.Handler serving the proxied service; mount
// it on a net/http mux (the product handler speaks gRPC, gRPC-Web,
// Connect protocol and JSON over HTTP/2 + HTTP/1). Upstream errors are
// logged server-side and never echoed to the caller.
func NewHandler(c Client, opts Options) (http.Handler, error) {
	if c == nil {
		return nil, errors.New("proxy: client is required")
	}
	logger := opts.Logger
	if logger == nil {
		logger = zap.NewNop()
	}
	maxBytes := opts.MaxBytes
	if maxBytes <= 0 {
		maxBytes = DefaultMaxBytes
	}
	handler := opts.Handler
	if handler == nil {
		handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBytes))
			if err != nil {
				logger.Warn("proxy: bad request body", zap.Error(err))
				http.Error(w, "bad request", http.StatusBadRequest)
				return
			}
			resp, err := c.Forward(r.Context(), r.Method, body)
			if err != nil {
				logger.Warn("proxy: upstream forward failed", zap.Error(err))
				http.Error(w, "internal error", http.StatusBadGateway)
				return
			}
			w.WriteHeader(http.StatusOK)
			//nolint:gosec // G705: proxy forwards upstream response bytes verbatim by design
			if _, err := w.Write(resp); err != nil {
				logger.Warn("proxy: write response failed", zap.Error(err))
				return
			}
		})
	}
	return handler, nil
}
