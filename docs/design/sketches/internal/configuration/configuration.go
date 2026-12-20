// Package configuration sketches the one configuration struct tree (section 18.9).
//
// Loading is Viper-based (per-instance viper.New() in internal/bootstrap:
// Cobra flags bound, CHRONOS_ env, TOML file); this sketch is the tree
// and its validation only.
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
	Server      ServerConfig
	Persistence PersistenceConfig
	History     HistoryConfig
}

// ServerConfig holds listener, message-size and timeout settings
// (section 8, section 18.8).
type ServerConfig struct {
	GRPCAddr             string
	HTTPAddr             string
	MaxRecvMsgSize       int
	MaxSendMsgSize       int
	MaxConcurrentStreams int
	ConnectionTimeout    time.Duration
	ReadTimeout          time.Duration
	WriteTimeout         time.Duration
	IdleTimeout          time.Duration
	BodyLimit            int
	ShutdownGrace        time.Duration
}

// PersistenceConfig holds pool settings. DSN is a secret supplied via env or
// file only and is never logged.
type PersistenceConfig struct {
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
	if c.Server.GRPCAddr == "" {
		return errors.New("config: server.grpcAddr is required")
	}
	if c.Server.MaxRecvMsgSize <= 0 || c.Server.MaxSendMsgSize <= 0 || c.Server.MaxConcurrentStreams <= 0 {
		return errors.New("config: server message sizes/streams must be positive")
	}
	if c.Server.ReadTimeout <= 0 || c.Server.WriteTimeout <= 0 || c.Server.IdleTimeout <= 0 || c.Server.BodyLimit <= 0 {
		return errors.New("config: server fiber timeouts/bodyLimit must be positive (section 8)")
	}
	if c.Persistence.MaxConns <= 0 {
		return fmt.Errorf("config: persistence.maxConns must be positive, got %d", c.Persistence.MaxConns)
	}
	if c.Persistence.DSN == "" && os.Getenv("CHRONOS_DEV") == "" {
		return errors.New("config: persistence DSN is required (secret via env/file only)")
	}
	return nil
}
