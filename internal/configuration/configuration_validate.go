package configuration

import (
	"slices"
)

// Validate reports the first invalid configuration value. It is pure:
// the loader substitutes environment-specific values (the dev DSN) before
// calling it, never the other way round. Error strings never include
// secret values such as the DSN. Section order is fixed: server,
// persistence, history, metrics, logging, TLS, authentication,
// archival, dynamic, cluster.
func (c *Config) Validate() error {
	if err := c.Server.Validate(); err != nil {
		return err
	}
	if err := c.Persistence.Validate(); err != nil {
		return err
	}
	if c.History.MaxPageSize < 1 || c.History.MaxPageSize > 1000 {
		return ErrHistoryPageSizeInvalid
	}
	if err := c.Metrics.Validate(); err != nil {
		return err
	}
	switch c.Logging.Level {
	case "debug", "info", "warn", "error":
	default:
		return ErrInvalidLoggingLevel
	}
	if err := c.TLS.Validate(); err != nil {
		return err
	}
	if c.Authentication.HeaderName == "" {
		return ErrHeaderNameRequired
	}
	if err := c.Archival.Validate(); err != nil {
		return err
	}
	if c.Dynamic.PollInterval < DynamicConfigPollMinimum {
		return ErrDynamicPollTooFast
	}
	if c.Cluster.FailoverVersionIncrement <= 0 {
		return ErrClusterInvalid
	}
	return nil
}

// Validate checks the server listener, RPC limits, and service roles.
func (s *ServerConfig) Validate() error {
	if s.Addr == "" {
		return ErrServerAddrRequired
	}
	if len(s.Services) == 0 {
		return ErrInvalidServices
	}
	for _, role := range s.Services {
		if role != RoleAllServices && !slices.Contains(AllRoles(), role) {
			return ErrInvalidServices
		}
	}
	if s.RPCReadHeaderTimeout <= 0 || s.RPCIdleTimeout <= 0 || s.MaxMessageBytes <= 0 {
		return ErrRPCSettingsInvalid
	}
	if s.MaxStreamBytes <= 0 {
		return ErrMaxStreamBytesInvalid
	}
	if s.ShutdownGrace <= 0 {
		return ErrShutdownGraceRequired
	}
	return nil
}

// Validate checks the persistence pool sizes, timings, and DSN.
func (p *PersistenceConfig) Validate() error {
	if p.MaxConns <= 0 ||
		p.MinConns < 0 ||
		p.MinIdleConns < 0 ||
		p.MinIdleConns > p.MinConns ||
		p.MinConns > p.MaxConns {
		return ErrPoolSizesInvalid
	}
	if p.MaxConnLifetime <= 0 || p.MaxConnIdleTime <= 0 || p.PingTimeout <= 0 {
		return ErrPoolTimingsInvalid
	}
	if p.DSN == "" {
		return ErrDSNRequired
	}
	return nil
}

// Validate checks the metrics provider settings.
func (m *MetricsConfig) Validate() error {
	framework := m.Prometheus.Framework
	if m.StatsD.FlushInterval <= 0 || m.StatsD.FlushBytes <= 0 ||
		(framework != PrometheusFrameworkTally && framework != PrometheusFrameworkOpenTelemetry) {
		return ErrInvalidMetrics
	}
	return nil
}

// Validate checks TLS cert/key pairing on both server sections.
func (t *TLSConfig) Validate() error {
	for _, section := range []ServerTLSConfig{
		t.Internode,
		t.Gateway,
	} {
		if (section.CertFile == "") != (section.KeyFile == "") {
			return ErrTLSFilesUnpaired
		}
		if section.RequireClientAuthentication && len(section.ClientCAFiles) == 0 {
			return ErrTLSClientAuthenticationInvalid
		}
	}
	return nil
}

// Validate checks the archival provider and its URI.
func (a *ArchivalConfig) Validate() error {
	switch a.Provider {
	case "":
	case "filestore", "gstorage", "s3store", "custom":
		if a.URI == "" {
			return ErrArchivalInvalid
		}
	default:
		return ErrArchivalInvalid
	}
	return nil
}
