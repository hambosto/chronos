package configuration

// TLSConfig holds the internode and gateway server sections plus the
// outbound client section (section 7.22, Appendix I.4). Full mTLS
// validation lands with N04 (M14.6); M0.3 checks certificate/key pairing.
type TLSConfig struct {
	Internode ServerTLSConfig `mapstructure:"internode"`
	Gateway   ServerTLSConfig `mapstructure:"gateway"`
	Client    ClientTLSConfig `mapstructure:"client"`
}

// ServerTLSConfig is one server-side TLS section.
type ServerTLSConfig struct {
	CertFile          string   `mapstructure:"cert_file"`
	KeyFile           string   `mapstructure:"key_file"`
	RequireClientAuth bool     `mapstructure:"require_client_auth"`
	ClientCAFiles     []string `mapstructure:"client_ca_files"`
}

// ClientTLSConfig is the outbound-client TLS section.
type ClientTLSConfig struct {
	ServerName  string   `mapstructure:"server_name"`
	RootCAFiles []string `mapstructure:"root_ca_files"`
}
