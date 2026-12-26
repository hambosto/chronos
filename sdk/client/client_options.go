package client

import (
	"errors"
	"time"

	"go.uber.org/zap"

	"github.com/hambosto/chronos/sdk/converter"
)

// ErrNegativeRPCTimeout reports a negative RPC timeout.
var ErrNegativeRPCTimeout = errors.New("client: rpc timeout must not be negative")

// Options configures a Client. Zero semantics are documented per
// field; Host empty selects the loopback default (dev server).
type Options struct {
	// PayloadConverter converts values to/from payloads; nil
	// selects the JSON converter.
	PayloadConverter converter.PayloadConverter
	// FailureConverter converts failures; nil selects JSON.
	FailureConverter converter.FailureConverter
	// Headers ride every RPC as custom headers.
	Headers map[string]string
	// Logger receives client diagnostics; nil selects a no-op.
	Logger *zap.Logger
	// Host is the server address (host:port); empty defaults
	// to localhost:7233.
	Host string
	// Namespace is the default namespace; empty is "default".
	Namespace string
	// Identity stamps this client's worker identity header.
	Identity string
	// APIKey is sent as the Bearer credential when non-empty.
	APIKey string
	// UseTLS selects https for the transport when true;
	// otherwise http (h2c). API-key auto-TLS lands with the
	// full transport options milestone.
	UseTLS bool
	// RPCTimeout caps every RPC; zero means unbounded (caller
	// context governs).
	RPCTimeout time.Duration
}

// Validate reports the first invalid field combination.
func (o *Options) Validate() error {
	if o.RPCTimeout < 0 {
		return ErrNegativeRPCTimeout
	}
	return nil
}
