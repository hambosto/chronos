package configuration

import (
	"slices"
	"strings"
)

// Validate reports the first invalid configuration value. It is pure:
// the loader substitutes environment-specific values (the dev DSN) before
// calling it, never the other way round. Error strings never include
// secret values such as the DSN.
func (c *Config) Validate() error {
	if c.Server.Addr == "" {
		return ErrServerAddrRequired
	}
	if len(c.Server.Services) == 0 {
		return ErrInvalidServices
	}
	for _, role := range c.Server.Services {
		if role != RoleAllServices && !slices.Contains(AllRoles(), role) {
			return ErrInvalidServices
		}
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
	if c.History.MaxPageSize < 1 || c.History.MaxPageSize > 1000 {
		return ErrHistoryPageSizeInvalid
	}
	framework := c.Metrics.Prometheus.Framework
	if c.Metrics.StatsD.FlushInterval <= 0 || c.Metrics.StatsD.FlushBytes <= 0 ||
		(framework != PrometheusFrameworkTally && framework != PrometheusFrameworkOpenTelemetry) ||
		!strings.HasPrefix(c.Metrics.Prometheus.HandlerPath, "/") {
		return ErrInvalidMetrics
	}
	switch c.Logging.Level {
	case "debug", "info", "warn", "error":
	default:
		return ErrInvalidLoggingLevel
	}
	for _, section := range []ServerTLSConfig{
		c.TLS.Internode,
		c.TLS.Gateway,
	} {
		if (section.CertFile == "") != (section.KeyFile == "") {
			return ErrTLSFilesUnpaired
		}
		if section.RequireClientAuth && len(section.ClientCAFiles) == 0 {
			return ErrTLSClientAuthInvalid
		}
	}
	if c.Auth.HeaderName == "" {
		return ErrHeaderNameRequired
	}
	switch c.Archival.Provider {
	case "":
	case "filestore", "gstorage", "s3store", "custom":
		if c.Archival.URI == "" {
			return ErrArchivalInvalid
		}
	default:
		return ErrArchivalInvalid
	}
	if c.Dynamic.PollInterval < DynamicConfigPollMinimum {
		return ErrDynamicPollTooFast
	}
	if c.Cluster.FailoverVersionIncrement <= 0 {
		return ErrClusterInvalid
	}
	return nil
}
