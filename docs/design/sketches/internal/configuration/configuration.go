// Package configuration sketches the one configuration struct tree (section 18.9).
//
// Loading is Viper-based (per-instance viper.New() in internal/configuration, wired by internal/bootstrap:
// Cobra flags bound, CHRONOS_ env, TOML file); this sketch is the tree
// and its validation only.
//
// Files (section 18.1): configuration.go (sentinels at top, the whole tree: Config, ServerConfig, PersistenceConfig, HistoryConfig, Validate) — one topic file.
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

// Config is the whole server configuration, built once in internal/bootstrap
// with precedence flag > env > file and passed to constructors.
type Config struct {
	Server      ServerConfig
	Persistence PersistenceConfig
	History     HistoryConfig
}

// HistoryConfig holds history paging settings.
type HistoryConfig struct {
	MaxPageSize int `mapstructure:"max_page_size"`
}
