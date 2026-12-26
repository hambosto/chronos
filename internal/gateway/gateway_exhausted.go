package gateway

import (
	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connectproto"
	"google.golang.org/protobuf/reflect/protoreflect"

	"github.com/hambosto/chronos/api/chronos"
)

// Exhausted builds a ResourceExhausted connect error carrying the
// typed ResourceExhaustedFailure detail (section 8, Appendix D.6).
// On detail-encoding failure it falls back to CodeInternal without
// the detail (section 8 rule).
func Exhausted(cause, message string) *connect.Error {
	return WithDetail(connect.NewError(connect.CodeResourceExhausted, message), &chronos.ResourceExhaustedFailure{
		Cause:   cause,
		Message: message,
	})
}

// WithDetail attaches a typed error detail to errConn (section 8):
// on encoding failure it falls back to CodeInternal without the
// detail (section 8 rule).
func WithDetail(errConn *connect.Error, msg protoreflect.ProtoMessage) *connect.Error {
	detail, err := connectproto.NewErrorDetail(msg)
	if err != nil {
		return connect.Errorf(connect.CodeInternal, "%s", errConn.Message())
	}
	return errConn.WithDetail(detail)
}
