// Package proxy exposes the workflow-service proxy sketch (section 9.7).
//
// It is the only SDK package permitted to reference generated wire
// types; in the product module it returns the grpc-gateway handler for
// the WorkflowService (generated in the api module, section 17.3). Here the forwarding boundary is a narrow interface
// so the sketch needs no generated code.
package proxy

import (
	"context"
	"errors"
	"net/http"
)

// Client is the forwarding boundary the proxy adapts to HTTP.
type Client interface {
	Forward(ctx context.Context, method string, req []byte) ([]byte, error)
}

// Options configures the proxy handler.
type Options struct {
	DisableHeaderForwarding bool // false forwards headers by default
	Handler                 http.HandlerFunc
}

// NewHandler returns an http.Handler serving the proxied service.
func NewHandler(c Client, opts Options) (http.Handler, error) {
	if c == nil {
		return nil, errors.New("proxy: client is required")
	}
	handler := opts.Handler
	if handler == nil {
		handler = func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusNotImplemented)
		}
	}
	return handler, nil
}
