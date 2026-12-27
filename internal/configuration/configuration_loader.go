package configuration

import (
	"fmt"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/spf13/viper"
)

// Options selects the configuration sources for Load. File is a TOML path
// (empty means defaults + environment only, until CLI flags land at M11.1);
// Overrides carry flag values under dotted keys (server.addr) and win over
// environment and file. Precedence: flag > env > file > default.
//
//exhaustruct:optional
type Options struct {
	Overrides map[string]any
	File      string
}

// Section 7.22 default values registered in Load.
const (
	DefaultRPCReadHeaderTimeout = 10 * time.Second
	DefaultRPCIdleTimeout       = 2 * time.Minute
	DefaultMaxMessageBytes      = 4 << 20
	DefaultMaxStreamBytes       = int64(64 << 20)
	DefaultShutdownGrace        = 30 * time.Second
	DefaultMaxConns             = int32(20)
	DefaultMinConns             = int32(2)
	DefaultMaxConnIdleTime      = 30 * time.Minute
	DefaultPingTimeout          = 5 * time.Second
	DefaultHistoryMaxPageSize   = 1000
	DefaultStatsdPort           = 8125
	// DefaultStatsdFlushInterval mirrors the upstream default
	// (common/metrics/config.go:82-84: unspecified defaults to
	// 1 second).
	DefaultStatsdFlushInterval = 1 * time.Second
	DefaultStatsdFlushBytes    = 1432
	DefaultPollInterval        = 10 * time.Second
)

// Load builds the configuration with a per-instance Viper (never the
// global), registers every default key before decoding so env-only keys
// bind, rejects shard/membership topology keys (section 7.22; the single
// accepted shard key is numHistoryShards, whose stored value wins from
// first run, T22), expands the "all" role set, and validates. Errors
// never contain secret values (section 18a.7).
func Load(opts Options) (Config, error) {
	vip := viper.New()
	// Register every default key so environment values bind through
	// UnmarshalExact. Defaults follow section 7.22. The DSN carries a
	// secret: it has no default and must come from env or file
	// (section 18.9) — an empty DSN fails validation at startup.

	// Server.
	vip.SetDefault("server.addr", ":8080")
	vip.SetDefault("server.admin_addr", "")
	vip.SetDefault("server.services", AllRoles())
	vip.SetDefault("server.rpc_read_header_timeout", DefaultRPCReadHeaderTimeout)
	vip.SetDefault("server.rpc_idle_timeout", DefaultRPCIdleTimeout)
	vip.SetDefault("server.max_message_bytes", DefaultMaxMessageBytes)
	vip.SetDefault("server.max_stream_bytes", DefaultMaxStreamBytes)
	vip.SetDefault("server.shutdown_grace", DefaultShutdownGrace)

	// Persistence.
	vip.SetDefault("persistence.dsn", "")
	vip.SetDefault("persistence.max_conns", DefaultMaxConns)
	vip.SetDefault("persistence.min_conns", DefaultMinConns)
	vip.SetDefault("persistence.min_idle_conns", int32(0))
	vip.SetDefault("persistence.max_conn_lifetime", time.Hour)
	vip.SetDefault("persistence.max_conn_idle_time", DefaultMaxConnIdleTime)
	vip.SetDefault("persistence.ping_timeout", DefaultPingTimeout)
	vip.SetDefault("persistence.num_history_shards", 1)
	vip.SetDefault("persistence.redirection_policy", "noop")
	vip.SetDefault("persistence.pprof_port", 0)

	// History.
	vip.SetDefault("history.max_page_size", DefaultHistoryMaxPageSize)

	// Metrics.
	vip.SetDefault("metrics.prefix", "")
	vip.SetDefault("metrics.tags", map[string]string{})
	vip.SetDefault("metrics.excluded_tags", []string{})
	vip.SetDefault("metrics.statsd.host", "")
	vip.SetDefault("metrics.statsd.port", DefaultStatsdPort)
	vip.SetDefault("metrics.statsd.prefix", "")
	vip.SetDefault("metrics.statsd.flush_interval", DefaultStatsdFlushInterval)
	vip.SetDefault("metrics.statsd.flush_bytes", DefaultStatsdFlushBytes)
	vip.SetDefault("metrics.prometheus.framework", PrometheusFrameworkTally)
	vip.SetDefault("metrics.prometheus.listen_addr", "")

	// Logging.
	vip.SetDefault("logging.level", "info")
	vip.SetDefault("logging.output_file", "")

	// TLS.
	vip.SetDefault("tls.internode.cert_file", "")
	vip.SetDefault("tls.internode.key_file", "")
	vip.SetDefault("tls.internode.require_client_authentication", false)
	vip.SetDefault("tls.internode.client_ca_files", []string{})
	vip.SetDefault("tls.gateway.cert_file", "")
	vip.SetDefault("tls.gateway.key_file", "")
	vip.SetDefault("tls.gateway.require_client_authentication", false)
	vip.SetDefault("tls.gateway.client_ca_files", []string{})
	vip.SetDefault("tls.client.server_name", "")
	vip.SetDefault("tls.client.root_ca_files", []string{})

	// Authentication.
	vip.SetDefault("authentication.audience", "")
	vip.SetDefault("authentication.header_name", "authorization")
	vip.SetDefault("authentication.key_source_uris", []string{})
	vip.SetDefault("authentication.key_refresh_interval", time.Duration(0))
	vip.SetDefault("authentication.require_remote_cluster_authentication", false)

	// Cluster.
	vip.SetDefault("cluster.name", "active")
	vip.SetDefault("cluster.failover_version_increment", int64(1))
	vip.SetDefault("cluster.global_namespaces_enabled", false)
	vip.SetDefault("cluster.endpoints", []string{})

	// Archival.
	vip.SetDefault("archival.provider", "")
	vip.SetDefault("archival.uri", "")

	// Dynamic.
	vip.SetDefault("dynamic.poll_interval", DefaultPollInterval)
	vip.SetEnvPrefix("CHRONOS")
	vip.SetEnvKeyReplacer(strings.NewReplacer(".", "_"))
	vip.AutomaticEnv()
	if opts.File != "" {
		vip.SetConfigFile(opts.File)
		if err := vip.ReadInConfig(); err != nil {
			return Config{}, fmt.Errorf("config: read file: %w", err)
		}
	}
	for key, value := range opts.Overrides {
		vip.Set(key, value)
	}
	// Reject shard/membership topology keys (section 7.22) in both
	// the decoded key space and the CHRONOS_* environment. The single
	// accepted shard key is num_history_shards (snake_case wire).
	keys := vip.AllKeys()
	for _, entry := range os.Environ() {
		key, _, _ := strings.Cut(entry, "=")
		if strings.HasPrefix(key, "CHRONOS_") {
			keys = append(keys, key)
		}
	}
	for _, key := range keys {
		lower := strings.ToLower(key)
		leaf := lower
		if _, after, found := strings.CutLast(lower, "."); found {
			leaf = after
		}
		if strings.Contains(lower, "membership") ||
			(strings.Contains(lower, "shard") && leaf != "num_history_shards" && !strings.Contains(lower, "num_history_shards")) {
			return Config{}, fmt.Errorf("%w: %s", ErrUnsupportedTopologyKey, key)
		}
	}
	var cfg Config
	if err := vip.UnmarshalExact(&cfg); err != nil {
		return Config{}, fmt.Errorf("config: decode: %w", err)
	}
	if slices.Contains(cfg.Server.Services, RoleAllServices) {
		cfg.Server.Services = AllRoles()
	}
	if err := cfg.Validate(); err != nil {
		return Config{}, err
	}
	return cfg, nil
}
