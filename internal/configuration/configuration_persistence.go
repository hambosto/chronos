package configuration

import (
	"time"
)

// PersistenceConfig holds pool settings for the single PostgreSQL backend
// serving both stores (DECISIONS section 21). DSN is a secret supplied via
// env or file only and is never logged.
type PersistenceConfig struct {
	DSN             string        `mapstructure:"dsn"`
	MaxConns        int32         `mapstructure:"max_conns"`
	MinConns        int32         `mapstructure:"min_conns"`
	MinIdleConns    int32         `mapstructure:"min_idle_conns"`
	MaxConnLifetime time.Duration `mapstructure:"max_conn_lifetime"`
	MaxConnIdleTime time.Duration `mapstructure:"max_conn_idle_time"`
	PingTimeout     time.Duration `mapstructure:"ping_timeout"`
}
