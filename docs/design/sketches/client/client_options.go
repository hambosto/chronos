package client

import (
	"errors"
	"time"

	"chronos/design/sketches/converter"
	"go.uber.org/zap"
)

// ErrNegativeRPCTimeout reports a negative RPC timeout.
var ErrNegativeRPCTimeout = errors.New("client: rpc timeout must not be negative")

// Options configures a Client. Zero semantics are documented per
// field; Host empty selects the loopback default (dev server).
type Options struct {
	// Host is the server address (host:port). Empty means
	// localhost:7233 (the dev default listener).
	Host string
	// Namespace is the default namespace for calls that do not
	// name one explicitly. Empty means "default".
	Namespace string
	// Identity is the client/worker identity sent on calls.
	Identity string
	// APIKey is the bearer credential. Empty sends no credential
	// (the server then rejects per its authentication policy).
	APIKey string
	// Headers are extra headers sent on every call.
	Headers map[string]string
	// PayloadConverter converts values; nil means JSON.
	PayloadConverter converter.PayloadConverter
	// FailureConverter converts failures; nil means JSON.
	FailureConverter converter.FailureConverter
	// Logger receives client diagnostics; nil means zap.NewNop().
	Logger *zap.Logger
	// RPCTimeout caps each call's context; 0 means no extra cap
	// (the caller's context governs).
	RPCTimeout time.Duration
}

// Validate reports the first invalid field combination.
func (o Options) Validate() error {
	if o.RPCTimeout < 0 {
		return ErrNegativeRPCTimeout
	}
	return nil
}
