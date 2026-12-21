package configuration

// Validate reports the first invalid configuration value. It is pure:
// the loader substitutes environment-specific values (dev DSN) before
// calling it, never the other way round.
func (c Config) Validate() error {
	if c.Server.Addr == "" {
		return ErrServerAddrRequired
	}
	if c.Server.RPCReadHeaderTimeout <= 0 || c.Server.RPCIdleTimeout <= 0 || c.Server.MaxMessageBytes <= 0 {
		return ErrRPCSettingsInvalid
	}
	if c.Server.MaxStreamBytes <= 0 {
		return ErrMaxStreamBytesInvalid
	}
	poolInvalid := c.Persistence.MaxConns <= 0 ||
		c.Persistence.MinConns < 0 ||
		c.Persistence.MinIdleConns < 0 ||
		c.Persistence.MinIdleConns > c.Persistence.MinConns ||
		c.Persistence.MinConns > c.Persistence.MaxConns
	if poolInvalid {
		return ErrPoolSizesInvalid
	}
	if c.Persistence.MaxConnLifetime <= 0 || c.Persistence.MaxConnIdleTime <= 0 || c.Persistence.PingTimeout <= 0 {
		return ErrPoolTimingsInvalid
	}
	if c.Server.ShutdownGrace <= 0 {
		return ErrShutdownGraceRequired
	}
	if c.Persistence.DSN == "" {
		return ErrDSNRequired
	}
	return nil
}
