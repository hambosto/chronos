// Package configuration owns the single server configuration tree:
// Viper loading with flag > env > file precedence, the static defaults
// of section 7.22, and pure startup validation. It reads no globals and
// logs nothing; secrets (the DSN) enter via env/file only.
package configuration

import "errors"

// ErrServerAddrRequired reports a missing server address.
var ErrServerAddrRequired = errors.New("config: server addr is required")

// ErrRPCSettingsInvalid reports non-positive RPC timeouts or message limit.
var ErrRPCSettingsInvalid = errors.New("config: server rpc timeouts/message limit must be positive (section 8)")

// ErrMaxStreamBytesInvalid reports a non-positive max stream bytes.
var ErrMaxStreamBytesInvalid = errors.New("config: server max stream bytes must be positive (section 8)")

// ErrPoolSizesInvalid reports invalid persistence pool sizes.
var ErrPoolSizesInvalid = errors.New("config: persistence pool sizes invalid (min idle <= min <= max, max > 0)")

// ErrPoolTimingsInvalid reports non-positive persistence connection timings.
var ErrPoolTimingsInvalid = errors.New("config: persistence connection lifetime/idle/ping timeout must be positive (section 18.7)")

// ErrShutdownGraceRequired reports a non-positive shutdown grace.
var ErrShutdownGraceRequired = errors.New("config: server shutdown grace must be positive (section 14)")

// ErrDSNRequired reports a missing persistence DSN.
var ErrDSNRequired = errors.New("config: persistence dsn is required (secret via env/file only)")

// ErrInvalidServices reports an empty or unknown service role list.
var ErrInvalidServices = errors.New("config: services must be a non-empty subset of gateway,engine,dispatcher,background (or all)")

// ErrInvalidMetrics reports invalid metrics provider settings.
var ErrInvalidMetrics = errors.New("config: metrics settings invalid (statsd flush interval/bytes positive, prometheus framework tally|opentelemetry)")

// ErrInvalidLoggingLevel reports an unknown logging level.
var ErrInvalidLoggingLevel = errors.New("config: logging level must be debug, info, warn or error")

// ErrTLSFilesUnpaired reports a certificate without its key (or the reverse).
var ErrTLSFilesUnpaired = errors.New("config: tls cert_file and key_file must be set together")

// ErrTLSClientAuthenticationInvalid reports
// requireClientAuthentication without client CA files.
var ErrTLSClientAuthenticationInvalid = errors.New("config: tls require_client_authentication requires client_ca_files")

// ErrHeaderNameRequired reports an empty authentication header name.
var ErrHeaderNameRequired = errors.New("config: authentication header_name is required")

// ErrArchivalInvalid reports an unknown archival provider or missing URI.
var ErrArchivalInvalid = errors.New("config: archival provider must be filestore, gstorage, s3store or custom, with a uri when set")

// ErrDynamicPollTooFast reports a dynamic-config poll interval below the 5s minimum.
var ErrDynamicPollTooFast = errors.New("config: dynamic config poll interval must be at least 5s (section 7.22)")

// ErrHistoryPageSizeInvalid reports a history page size outside 1..1000.
var ErrHistoryPageSizeInvalid = errors.New("config: history max_page_size must be between 1 and 1000")

// ErrClusterInvalid reports a non-positive failover version increment.
var ErrClusterInvalid = errors.New("config: cluster failover_version_increment must be positive")

// ErrUnsupportedTopologyKey reports a shard/membership topology key Chronos rejects at startup.
var ErrUnsupportedTopologyKey = errors.New("config: unsupported topology key rejected at startup (section 7.22)")

// Config is the whole server configuration, built once in internal/bootstrap
// with precedence flag > env > file and passed to constructors. The DSN is a
// secret: it is never logged and no error message includes its value.
//
//nolint:govet // fieldalignment: section order matches the config file layout; padding is startup-only
type Config struct {
	Authentication AuthenticationConfig `mapstructure:"authentication"`
	Persistence    PersistenceConfig    `mapstructure:"persistence"`
	Cluster        ClusterConfig        `mapstructure:"cluster"`
	Archival       ArchivalConfig       `mapstructure:"archival"`
	TLS            TLSConfig            `mapstructure:"tls"`
	Metrics        MetricsConfig        `mapstructure:"metrics"`
	Logging        LoggingConfig        `mapstructure:"logging"`
	Server         ServerConfig         `mapstructure:"server"`
	Dynamic        DynamicConfig        `mapstructure:"dynamic"`
	History        HistoryConfig        `mapstructure:"history"`
}

// HistoryConfig holds history paging settings.
type HistoryConfig struct {
	MaxPageSize int `mapstructure:"max_page_size"`
}
