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
	PayloadConverter converter.PayloadConverter
	FailureConverter converter.FailureConverter
	Headers          map[string]string
	Logger           *zap.Logger
	Host             string
	Namespace        string
	Identity         string
	APIKey           string
	RPCTimeout       time.Duration
}

// Validate reports the first invalid field combination.
func (o *Options) Validate() error {
	if o.RPCTimeout < 0 {
		return ErrNegativeRPCTimeout
	}
	return nil
}
