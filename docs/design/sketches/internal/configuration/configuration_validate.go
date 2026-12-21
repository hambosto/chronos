package configuration

import (
	"errors"
)

// Validate reports the first invalid configuration value. It is pure:
// the loader substitutes environment-specific values (dev DSN) before
// calling it, never the other way round.
func (c Config) Validate() error {
	if c.Server.Addr == "" {
		return errors.New("config: server addr is required")
	}
	if c.Server.RPCReadHeaderTimeout <= 0 || c.Server.RPCIdleTimeout <= 0 || c.Server.MaxMessageBytes <= 0 {
		return errors.New("config: server rpc timeouts/message limit must be positive (section 8)")
	}
	if c.Server.MaxStreamBytes <= 0 {
		return errors.New("config: server max stream bytes must be positive (section 8)")
	}
	poolInvalid := c.Persistence.MaxConns <= 0 ||
		c.Persistence.MinConns < 0 ||
		c.Persistence.MinIdleConns < 0 ||
		c.Persistence.MinIdleConns > c.Persistence.MinConns ||
		c.Persistence.MinConns > c.Persistence.MaxConns
	if poolInvalid {
		return errors.New("config: persistence pool sizes invalid (min idle <= min <= max, max > 0)")
	}
	if c.Persistence.MaxConnLifetime <= 0 || c.Persistence.MaxConnIdleTime <= 0 || c.Persistence.PingTimeout <= 0 {
		return errors.New("config: persistence connection lifetime/idle/ping timeout must be positive (section 18.7)")
	}
	if c.Server.ShutdownGrace <= 0 {
		return errors.New("config: server shutdown grace must be positive (section 14)")
	}
	if c.Persistence.DSN == "" {
		return errors.New("config: persistence dsn is required (secret via env/file only)")
	}
	return nil
}
