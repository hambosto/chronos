package configuration

import (
	"errors"
	"time"
)

// Config is the whole server configuration, built once in internal/bootstrap
// with precedence flag > env > file and passed to constructors.
type Config struct {
	Server      ServerConfig
	Persistence PersistenceConfig
	History     HistoryConfig
}

// ServerConfig holds listener, message-size and timeout settings
// (section 8, section 18.8).
type ServerConfig struct {
	Addr                 string        `mapstructure:"addr"`
	AdminAddr            string        `mapstructure:"admin_addr"`
	RPCReadHeaderTimeout time.Duration `mapstructure:"rpc_read_header_timeout"`
	RPCIdleTimeout       time.Duration `mapstructure:"rpc_idle_timeout"`
	MaxMessageBytes      int           `mapstructure:"max_message_bytes"`
	MaxStreamBytes       int64         `mapstructure:"max_stream_bytes"`
	ShutdownGrace        time.Duration `mapstructure:"shutdown_grace"`
}

// PersistenceConfig holds pool settings. DSN is a secret supplied via env or
// file only and is never logged.
type PersistenceConfig struct {
	DSN             string        `mapstructure:"dsn"`
	MaxConns        int32         `mapstructure:"max_conns"`
	MinConns        int32         `mapstructure:"min_conns"`
	MinIdleConns    int32         `mapstructure:"min_idle_conns"`
	MaxConnLifetime time.Duration `mapstructure:"max_conn_lifetime"`
	MaxConnIdleTime time.Duration `mapstructure:"max_conn_idle_time"`
	PingTimeout     time.Duration `mapstructure:"ping_timeout"`
}

// HistoryConfig holds history paging settings.
type HistoryConfig struct {
	MaxPageSize int `mapstructure:"max_page_size"`
}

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
