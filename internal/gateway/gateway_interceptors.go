package gateway

import (
	"context"
	"errors"
	"time"

	"connectrpc.com/connect/v2"
	"go.uber.org/zap"
)

// ErrUnauthenticated reports a rejected Bearer credential. The
// authentication interceptor hook is wired here;
// verified-credential authorization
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
// It never logs payload bytes, credentials, or authentication context values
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

// AuthenticationInterceptorWithVerifier verifies the Bearer credential through
// the consumer-declared Verifier port before the handler runs.
// The verified identity is attached to the request context for
// downstream authorization (section 17.2 inward dependencies).
func AuthenticationInterceptorWithVerifier(verifier Verifier) connect.ServerInterceptor {
	return func(next connect.ServerFunc) connect.ServerFunc {
		return func(ctx context.Context, spec connect.Spec, stream connect.ServerStream) error {
			info, ok := connect.CallInfoForServerContext(ctx)
			if !ok {
				return next(ctx, spec, stream)
			}
			header := info.RequestHeader().Get("Authorization")
			if header == "" {
				return connect.NewError(connect.CodeUnauthenticated, "missing Authorization header")
			}
			verified, err := verifier.Verify(ctx, header)
			if err != nil {
				return connect.NewError(connect.CodeUnauthenticated, "invalid api key")
			}
			ctx = context.WithValue(ctx, VerifiedKeyContextKey{}, verified)
			return next(ctx, spec, stream)
		}
	}
}

// VerifiedKeyContextKey is the context key type for the verified
// identity (exported per section 18.2's public-structs-only rule;
// context values use typed keys only, section 18.3). Downstream
// authorization reads it back when handlers land authorization.
type VerifiedKeyContextKey struct{}

// VerifiedKeyFromContext returns the verified identity attached by
// AuthenticationInterceptorWithVerifier, if any.
func VerifiedKeyFromContext(ctx context.Context) (VerifiedKey, bool) {
	key, ok := ctx.Value(VerifiedKeyContextKey{}).(VerifiedKey)
	return key, ok
}
