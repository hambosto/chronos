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

// Load builds the configuration with a per-instance Viper (never the
// global), registers every default key before decoding so env-only keys
// bind, rejects shard/membership topology keys (section 7.22; the single
// accepted shard key is numHistoryShards, whose stored value wins from
// first run, T22), expands the "all" role set, and validates. Errors
// never contain secret values (section 18a.7).
// Section 7.22 default values registered in Load.
const (
	DefaultRPCReadHeaderTimeout = 10 * time.Second
	DefaultRPCIdleTimeout       = 2 * time.Minute
	DefaultMaxMessageBytes      = 16 << 20
	DefaultMaxStreamBytes       = int64(64 << 20)
	DefaultShutdownGrace        = 30 * time.Second
	DefaultMaxConns             = int32(20)
	DefaultMinConns             = int32(2)
	DefaultMaxConnIdleTime      = 30 * time.Minute
	DefaultPingTimeout          = 5 * time.Second
	DefaultHistoryMaxPageSize   = 1000
	DefaultStatsdPort           = 8125
	DefaultStatsdFlushInterval  = 300 * time.Millisecond
	DefaultStatsdFlushBytes     = 1432
	DefaultPollInterval         = 10 * time.Second
)

// Load builds the configuration from options (overrides, file,
// environment), applying section 7.22 defaults.
func Load(opts Options) (Config, error) {
	viperCfg := viper.New()
	// Register every default key so environment values bind through
	// UnmarshalExact. Defaults follow section 7.22. The DSN carries a
	// secret: it has no default and must come from env or file
	// (section 18.9) — an empty DSN fails validation at startup.
	viperCfg.SetDefault("server.addr", ":8080")
	viperCfg.SetDefault("server.admin_addr", "")
	viperCfg.SetDefault("server.services", AllRoles())
	viperCfg.SetDefault("server.rpc_read_header_timeout", DefaultRPCReadHeaderTimeout)
	viperCfg.SetDefault("server.rpc_idle_timeout", DefaultRPCIdleTimeout)
	viperCfg.SetDefault("server.max_message_bytes", DefaultMaxMessageBytes)
	viperCfg.SetDefault("server.max_stream_bytes", DefaultMaxStreamBytes)
	viperCfg.SetDefault("server.shutdown_grace", DefaultShutdownGrace)
	viperCfg.SetDefault("persistence.dsn", "")
	viperCfg.SetDefault("persistence.max_conns", DefaultMaxConns)
	viperCfg.SetDefault("persistence.min_conns", DefaultMinConns)
	viperCfg.SetDefault("persistence.min_idle_conns", int32(0))
	viperCfg.SetDefault("persistence.max_conn_lifetime", time.Hour)
	viperCfg.SetDefault("persistence.max_conn_idle_time", DefaultMaxConnIdleTime)
	viperCfg.SetDefault("persistence.ping_timeout", DefaultPingTimeout)
	viperCfg.SetDefault("history.max_page_size", DefaultHistoryMaxPageSize)
	viperCfg.SetDefault("metrics.prefix", "")
	viperCfg.SetDefault("metrics.tags", map[string]string{})
	viperCfg.SetDefault("metrics.excluded_tags", []string{})
	viperCfg.SetDefault("metrics.statsd.host", "")
	viperCfg.SetDefault("metrics.statsd.port", DefaultStatsdPort)
	viperCfg.SetDefault("metrics.statsd.prefix", "")
	viperCfg.SetDefault("metrics.statsd.flush_interval", DefaultStatsdFlushInterval)
	viperCfg.SetDefault("metrics.statsd.flush_bytes", DefaultStatsdFlushBytes)
	viperCfg.SetDefault("metrics.prometheus.framework", PrometheusFrameworkTally)
	viperCfg.SetDefault("metrics.prometheus.listen_addr", "")
	viperCfg.SetDefault("metrics.prometheus.handler_path", "/metrics")
	viperCfg.SetDefault("logging.level", "info")
	viperCfg.SetDefault("logging.output_file", "")
	for _, section := range []string{
		"internode",
		"gateway",
	} {
		viperCfg.SetDefault("tls."+section+".cert_file", "")
		viperCfg.SetDefault("tls."+section+".key_file", "")
		viperCfg.SetDefault("tls."+section+".require_client_auth", false)
		viperCfg.SetDefault("tls."+section+".client_ca_files", []string{})
	}
	viperCfg.SetDefault("tls.client.server_name", "")
	viperCfg.SetDefault("tls.client.root_ca_files", []string{})
	viperCfg.SetDefault("auth.audience", "")
	viperCfg.SetDefault("auth.header_name", "authorization")
	viperCfg.SetDefault("auth.key_source_uris", []string{})
	viperCfg.SetDefault("auth.key_refresh_interval", time.Duration(0))
	viperCfg.SetDefault("auth.require_remote_cluster_auth", false)
	viperCfg.SetDefault("cluster.name", "active")
	viperCfg.SetDefault("cluster.failover_version_increment", int64(1))
	viperCfg.SetDefault("cluster.global_namespaces_enabled", false)
	viperCfg.SetDefault("cluster.endpoints", []string{})
	viperCfg.SetDefault("archival.provider", "")
	viperCfg.SetDefault("archival.uri", "")
	viperCfg.SetDefault("dynamic.poll_interval", DefaultPollInterval)
	viperCfg.SetEnvPrefix("CHRONOS")
	viperCfg.SetEnvKeyReplacer(strings.NewReplacer(".", "_"))
	viperCfg.AutomaticEnv()
	if opts.File != "" {
		viperCfg.SetConfigFile(opts.File)
		if err := viperCfg.ReadInConfig(); err != nil {
			return Config{}, fmt.Errorf("config: read file: %w", err)
		}
	}
	for key, value := range opts.Overrides {
		viperCfg.Set(key, value)
	}
	for _, key := range viperCfg.AllKeys() {
		lower := strings.ToLower(key)
		leaf := lower
		if _, after, found := strings.CutLast(lower, "."); found {
			leaf = after
		}
		if strings.Contains(lower, "membership") ||
			(strings.Contains(lower, "shard") && leaf != "numhistoryshards" && !strings.Contains(lower, "numhistoryshards")) {
			return Config{}, fmt.Errorf("%w: %s", ErrUnsupportedTopologyKey, key)
		}
	}
	for _, entry := range os.Environ() {
		key, _, _ := strings.Cut(entry, "=")
		if !strings.HasPrefix(key, "CHRONOS_") {
			continue
		}
		lower := strings.ToLower(key)
		if strings.Contains(lower, "membership") || strings.Contains(lower, "shard") && !strings.Contains(lower, "numhistoryshards") {
			return Config{}, fmt.Errorf("%w: %s", ErrUnsupportedTopologyKey, key)
		}
	}
	var cfg Config
	if err := viperCfg.UnmarshalExact(&cfg); err != nil {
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
