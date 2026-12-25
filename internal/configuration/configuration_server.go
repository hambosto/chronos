package configuration

import (
	"slices"
	"time"
)

// Service roles a single Chronos process may run (section 4). The default
// is all four; "all" expands to the full set at load time.
const (
	RoleGateway     = "gateway"
	RoleEngine      = "engine"
	RoleDispatcher  = "dispatcher"
	RoleBackground  = "background"
	RoleAllServices = "all"
)

// AllRoles returns every service role in canonical order.
func AllRoles() []string {
	return []string{
		RoleGateway,
		RoleEngine,
		RoleDispatcher,
		RoleBackground,
	}
}

// ServerConfig holds listener, message-size, timeout and service-role
// settings (section 8, section 18.8). Zero values are meaningful
// pre-validation states: Load materializes defaults for every field.
//
//exhaustruct:optional
type ServerConfig struct {
	Addr                 string        `mapstructure:"addr"`
	AdminAddr            string        `mapstructure:"admin_addr"`
	Services             []string      `mapstructure:"services"`
	RPCReadHeaderTimeout time.Duration `mapstructure:"rpc_read_header_timeout"`
	RPCIdleTimeout       time.Duration `mapstructure:"rpc_idle_timeout"`
	MaxMessageBytes      int           `mapstructure:"max_message_bytes"`
	MaxStreamBytes       int64         `mapstructure:"max_stream_bytes"`
	ShutdownGrace        time.Duration `mapstructure:"shutdown_grace"`
}

// HasRole reports whether the role is enabled. The literal "all" enables
// every role and is accepted here so hand-built configs validate the same
// way loaded ones do.
func (s *ServerConfig) HasRole(role string) bool {
	return slices.Contains(s.Services, RoleAllServices) || slices.Contains(s.Services, role)
}
