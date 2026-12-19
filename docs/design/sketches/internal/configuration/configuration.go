// Package configuration sketches the one configuration struct tree (section 18.9).
package configuration

import (
	"errors"
	"fmt"
	"os"
	"time"
)

// Config is the whole server configuration, built once in internal/bootstrap
// with precedence flag > env > file and passed to constructors.
type Config struct {
	Server  ServerConfig
	Store   StoreConfig
	History HistoryConfig
}

// ServerConfig holds listener and HTTP timeout settings. WriteTimeout
// is deliberately absent: long-poll/SSE handlers own deadlines.
type ServerConfig struct {
	Addr              string
	ReadHeaderTimeout time.Duration
	IdleTimeout       time.Duration
	ShutdownGrace     time.Duration
}

// StoreConfig holds pool settings. DSN is a secret supplied via env or
// file only and is never logged.
type StoreConfig struct {
	DSN            string
	MaxConns       int32
	MinConns       int32
	AcquireTimeout time.Duration
}

// HistoryConfig holds history paging settings.
type HistoryConfig struct {
	MaxPageSize int
}

// Validate reports the first invalid configuration value.
func (c Config) Validate() error {
	if c.Server.Addr == "" {
		return errors.New("config: server.addr is required")
	}
	if c.Server.ReadHeaderTimeout <= 0 {
		return errors.New("config: server.readHeaderTimeout must be positive")
	}
	if c.Server.IdleTimeout <= 0 {
		return errors.New("config: server.idleTimeout must be positive")
	}
	if c.Store.MaxConns <= 0 {
		return fmt.Errorf("config: store.maxConns must be positive, got %d", c.Store.MaxConns)
	}
	if c.Store.DSN == "" && os.Getenv("CHRONOS_DEV") == "" {
		return errors.New("config: store DSN is required (secret via env/file only)")
	}
	return nil
}
