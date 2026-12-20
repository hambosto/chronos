// Package proxy exposes the workflow-service proxy sketch (section 9.7).
//
// It is the only SDK package permitted to reference generated wire
// types; in the product module it returns a fiber.Handler serving the
// grpc-gateway handler for the WorkflowService (generated in the api
// module, section 17.3), mounted by the caller in a Fiber app. Here the
// forwarding boundary is a narrow interface so the sketch needs no
// generated code.
package proxy

import (
	"context"
	"errors"

	"github.com/gofiber/fiber/v3"
)

// Client is the forwarding boundary the proxy adapts to Fiber.
type Client interface {
	Forward(ctx context.Context, method string, req []byte) ([]byte, error)
}

// Options configures the proxy handler.
type Options struct {
	DisableHeaderForwarding bool // false forwards headers by default (product module: via the gateway mux)
	Handler                 fiber.Handler
}

// NewHandler returns a fiber.Handler serving the proxied service; mount
// it with app.All("/chronos.*", handler).
func NewHandler(c Client, opts Options) (fiber.Handler, error) {
	if c == nil {
		return nil, errors.New("proxy: client is required")
	}
	handler := opts.Handler
	if handler == nil {
		handler = func(fc fiber.Ctx) error {
			resp, err := c.Forward(fc.Context(), fc.Method(), fc.Body())
			if err != nil {
				return err
			}
			return fc.Send(resp)
		}
	}
	return handler, nil
}
