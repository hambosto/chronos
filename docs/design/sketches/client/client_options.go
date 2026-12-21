package client

import (
	"chronos/design/sketches/converter"
	"chronos/design/sketches/interceptor"
	"errors"
	"net/http"
	"time"

	"go.uber.org/zap"
)

// ErrContextRequired reports a missing context.
var ErrContextRequired = errors.New("client: context is required")

// ErrNegativeRPCTimeout reports a negative RPC timeout.
var ErrNegativeRPCTimeout = errors.New("client: rpc timeout must not be negative")

// ErrWorkerHeartbeatIntervalRange reports an out-of-range worker heartbeat interval.
var ErrWorkerHeartbeatIntervalRange = errors.New("client: worker heartbeat interval must be negative (disable) or between 1s and 60s")

// ErrWorkerHeartbeatIntervalTooSmall reports a worker heartbeat interval below the minimum.
var ErrWorkerHeartbeatIntervalTooSmall = errors.New("client: worker heartbeat interval below the 1s minimum")

// Options configures a Client. Zero semantics are documented per field.
type Options struct {
	Namespace                    string
	PayloadConverter             converter.PayloadConverter      // nil means the default converter
	FailureConverter             converter.FailureConverter      // nil means the default converter
	Interceptors                 []interceptor.ClientInterceptor // nil means no client interceptors
	MetricsHandler               http.Handler                    // nil means no metrics endpoint decoration
	Logger                       *zap.Logger                     // nil means zap.NewNop()
	Headers                      map[string]string               // nil means no extra headers
	Extensions                   map[string]string               // nil means no extensions
	ExternalStorage              converter.ExternalStorage       // zero means no offload
	RPCTimeout                   time.Duration                   // 0 means the default cap
	SDKName                      string                          // empty means the SDK default name
	SDKVersion                   string                          // empty means the build version
	ErrorWhenAlreadyStarted      bool
	DisableWorkerEnvironmentInfo bool
	WorkerHeartbeatInterval      time.Duration // 0 means the 60s default; negative disables
}

// Validate reports the first invalid field combination.
func (o Options) Validate() error {
	if o.RPCTimeout < 0 {
		return ErrNegativeRPCTimeout
	}
	if o.WorkerHeartbeatInterval > 60*time.Second {
		return ErrWorkerHeartbeatIntervalRange
	}
	if o.WorkerHeartbeatInterval < time.Second && o.WorkerHeartbeatInterval > 0 {
		return ErrWorkerHeartbeatIntervalTooSmall
	}
	return nil
}
