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
type Options struct {
	File      string
	Overrides map[string]any
}

// Load builds the configuration with a per-instance Viper (never the
// global), registers every default key before decoding so env-only keys
// bind, rejects shard/membership topology keys, expands the "all" role
// set, and validates. Errors never contain secret values.
func Load(opts Options) (Config, error) {
	v := viper.New()
	opts.registerDefaults(v)
	v.SetEnvPrefix("CHRONOS")
	v.SetEnvKeyReplacer(strings.NewReplacer(".", "_"))
	v.AutomaticEnv()
	if opts.File != "" {
		v.SetConfigFile(opts.File)
		if err := v.ReadInConfig(); err != nil {
			return Config{}, fmt.Errorf("config: read file: %w", err)
		}
	}
	for key, value := range opts.Overrides {
		v.Set(key, value)
	}
	if err := opts.rejectTopologyKeys(v); err != nil {
		return Config{}, err
	}
	var cfg Config
	if err := v.UnmarshalExact(&cfg); err != nil {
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

// registerDefaults pins every leaf key so environment values bind through
// UnmarshalExact. Defaults follow section 7.22; the DSN default is the
// local compose development DSN, overridden by env/file in real deployments.
func (o Options) registerDefaults(v *viper.Viper) {
	v.SetDefault("server.addr", ":8080")
	v.SetDefault("server.admin_addr", "")
	v.SetDefault("server.services", AllRoles())
	v.SetDefault("server.rpc_read_header_timeout", 10*time.Second)
	v.SetDefault("server.rpc_idle_timeout", 2*time.Minute)
	v.SetDefault("server.max_message_bytes", 16<<20)
	v.SetDefault("server.max_stream_bytes", int64(64<<20))
	v.SetDefault("server.shutdown_grace", 30*time.Second)
	v.SetDefault("persistence.dsn", "postgres://chronos:chronos@localhost:5432/chronos?sslmode=disable")
	v.SetDefault("persistence.max_conns", int32(20))
	v.SetDefault("persistence.min_conns", int32(2))
	v.SetDefault("persistence.min_idle_conns", int32(0))
	v.SetDefault("persistence.max_conn_lifetime", time.Hour)
	v.SetDefault("persistence.max_conn_idle_time", 30*time.Minute)
	v.SetDefault("persistence.ping_timeout", 5*time.Second)
	v.SetDefault("history.max_page_size", 1000)
	v.SetDefault("metrics.prefix", "")
	v.SetDefault("metrics.tags", map[string]string{})
	v.SetDefault("metrics.excluded_tags", []string{})
	v.SetDefault("metrics.statsd.host", "")
	v.SetDefault("metrics.statsd.port", 8125)
	v.SetDefault("metrics.statsd.prefix", "")
	v.SetDefault("metrics.statsd.flush_interval", 300*time.Millisecond)
	v.SetDefault("metrics.statsd.flush_bytes", 1432)
	v.SetDefault("metrics.prometheus.framework", PrometheusFrameworkTally)
	v.SetDefault("metrics.prometheus.listen_addr", "")
	v.SetDefault("metrics.prometheus.handler_path", "/metrics")
	v.SetDefault("logging.level", "info")
	v.SetDefault("logging.output_file", "")
	for _, section := range []string{"internode", "gateway"} {
		v.SetDefault("tls."+section+".cert_file", "")
		v.SetDefault("tls."+section+".key_file", "")
		v.SetDefault("tls."+section+".require_client_auth", false)
		v.SetDefault("tls."+section+".client_ca_files", []string{})
	}
	v.SetDefault("tls.client.server_name", "")
	v.SetDefault("tls.client.root_ca_files", []string{})
	v.SetDefault("auth.audience", "")
	v.SetDefault("auth.header_name", "authorization")
	v.SetDefault("auth.key_source_uris", []string{})
	v.SetDefault("auth.key_refresh_interval", time.Duration(0))
	v.SetDefault("auth.require_remote_cluster_auth", false)
	v.SetDefault("cluster.name", "active")
	v.SetDefault("cluster.failover_version_increment", int64(1))
	v.SetDefault("cluster.global_namespaces_enabled", false)
	v.SetDefault("cluster.endpoints", []string{})
	v.SetDefault("archival.provider", "")
	v.SetDefault("archival.uri", "")
	v.SetDefault("dynamic.poll_interval", 10*time.Second)
}

// rejectTopologyKeys rejects shard/membership topology keys at startup
// (section 7.22), naming the offending key. The single accepted shard key
// is numHistoryShards, whose stored value wins from first run (T22).
func (o Options) rejectTopologyKeys(v *viper.Viper) error {
	denied := func(key string) bool {
		lower := strings.ToLower(key)
		leaf := lower
		if _, after, found := strings.CutLast(lower, "."); found {
			leaf = after
		}
		if strings.Contains(lower, "membership") {
			return true
		}
		return strings.Contains(lower, "shard") && leaf != "numhistoryshards" && !strings.Contains(lower, "numhistoryshards")
	}
	for _, key := range v.AllKeys() {
		if denied(key) {
			return fmt.Errorf("%w: %s", ErrUnsupportedTopologyKey, key)
		}
	}
	for _, entry := range os.Environ() {
		key, _, _ := strings.Cut(entry, "=")
		if strings.HasPrefix(key, "CHRONOS_") && denied(key) {
			return fmt.Errorf("%w: %s", ErrUnsupportedTopologyKey, key)
		}
	}
	return nil
}
