package gateway

import (
	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connectproto"
	chronos "github.com/hambosto/chronos/api/chronos"
)

// Exhausted builds a ResourceExhausted connect error carrying the
// typed ResourceExhaustedFailure detail (section 8, Appendix D.6).
// On detail-encoding failure it falls back to CodeInternal without
// the detail (section 8 rule).
func Exhausted(cause, message string) *connect.Error {
	detail, err := connectproto.NewErrorDetail(&chronos.ResourceExhaustedFailure{
		Cause:   cause,
		Message: message,
	})
	if err != nil {
		return connect.Errorf(connect.CodeInternal, "%s", message)
	}
	return connect.NewError(connect.CodeResourceExhausted, message).WithDetail(detail)
}
