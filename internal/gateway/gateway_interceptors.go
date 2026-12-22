package gateway

import (
	"context"
	"errors"
	"time"

	"connectrpc.com/connect/v2"
	"go.uber.org/zap"
)

// ErrUnauthenticated reports a rejected Bearer credential. The auth
// interceptor hook is wired here; verified-credential authorization
// lands with the authentication slice (M1.4).
var ErrUnauthenticated = errors.New("gateway: unauthenticated")

// RecoveryInterceptor converts handler panics into CodeInternal errors
// (single recovery layer for the RPC surface, section 18.8: Gin owns
// recovery for its own routes, never stacked).
func RecoveryInterceptor(logger *zap.Logger) connect.ServerInterceptor {
	return func(next connect.ServerFunc) connect.ServerFunc {
		return func(ctx context.Context, spec connect.Spec, stream connect.ServerStream) (err error) {
			defer func() {
				if recovered := recover(); recovered != nil {
					logger.Error("rpc panic recovered",
						zap.String("procedure", spec.Procedure),
						zap.Any("panic", recovered))
					err = connect.Errorf(connect.CodeInternal, "internal error")
				}
			}()
			return next(ctx, spec, stream)
		}
	}
}

// LoggingInterceptor logs one line per RPC with its procedure and code.
// It never logs payload bytes, credentials, or auth_context values
// (section 18a.7).
func LoggingInterceptor(logger *zap.Logger) connect.ServerInterceptor {
	return func(next connect.ServerFunc) connect.ServerFunc {
		return func(ctx context.Context, spec connect.Spec, stream connect.ServerStream) error {
			start := time.Now()
			err := next(ctx, spec, stream)
			logger.Info("rpc",
				zap.String("procedure", spec.Procedure),
				zap.String("code", connect.CodeOf(err).String()),
				zap.Duration("elapsed", time.Since(start)),
				zap.Error(err))
			return err
		}
	}
}

// AuthInterceptor is the authentication hook (section 8): it rejects
// requests without an Authorization header before the handler runs.
// connect v2 server interceptors run before decompression/decoding, so
// auth rejects before payload work. Credential verification lands with
// the authentication slice (M1.4).
func AuthInterceptor() connect.ServerInterceptor {
	return func(next connect.ServerFunc) connect.ServerFunc {
		return func(ctx context.Context, spec connect.Spec, stream connect.ServerStream) error {
			info, ok := connect.CallInfoForServerContext(ctx)
			if ok && info.RequestHeader().Get("Authorization") == "" {
				return connect.NewError(connect.CodeUnauthenticated, "missing Authorization header")
			}
			return next(ctx, spec, stream)
		}
	}
}
