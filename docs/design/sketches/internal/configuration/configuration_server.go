package configuration

import (
	"time"
)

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
