// Package proxy exposes the workflow-service proxy sketch (section 9.7).
//
// It is the only SDK package permitted to reference generated wire
// types; in the product module it returns the generated Connect handler
// for the WorkflowService (generated in the api module, section 17.3) as
// an http.Handler for a net/http mux. Here the forwarding boundary is a
// narrow interface so the sketch needs no generated code.
package proxy

import (
	"context"
	"errors"
	"io"
	"net/http"
)

// Client is the forwarding boundary the proxy adapts to net/http.
type Client interface {
	Forward(ctx context.Context, method string, req []byte) ([]byte, error)
}

// Options configures the proxy handler.
type Options struct {
	DisableHeaderForwarding bool // false forwards headers by default (product module: via the Connect handler/mux)
	Handler                 http.Handler
}

// NewHandler returns an http.Handler serving the proxied service; mount
// it on a net/http ServeMux (the product handler speaks gRPC, gRPC-Web,
// Connect protocol and JSON over HTTP/2 + HTTP/1).
func NewHandler(c Client, opts Options) (http.Handler, error) {
	if c == nil {
		return nil, errors.New("proxy: client is required")
	}
	handler := opts.Handler
	if handler == nil {
		handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			body, err := io.ReadAll(r.Body)
			if err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			resp, err := c.Forward(r.Context(), r.Method, body)
			if err != nil {
				http.Error(w, err.Error(), http.StatusBadGateway)
				return
			}
			w.WriteHeader(http.StatusOK)
			//nolint:gosec // G705: proxy forwards upstream response bytes verbatim by design.
			if _, err := w.Write(resp); err != nil {
				return
			}
		})
	}
	return handler, nil
}
