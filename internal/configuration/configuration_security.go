package configuration

import "time"

// AuthenticationConfig holds authorization settings (section 7.22, Appendix I.4).
// Authorizer and claim mapper default to their built-in implementations;
// a key refresh interval of 0 loads JWKS keys once. Remote-cluster
// authentication is fail-closed when
// RequireRemoteClusterAuthentication is true.
type AuthenticationConfig struct {
	Audience                           string        `mapstructure:"audience"`
	HeaderName                         string        `mapstructure:"header_name"`
	KeySourceURIs                      []string      `mapstructure:"key_source_uris"`
	KeyRefreshInterval                 time.Duration `mapstructure:"key_refresh_interval"`
	RequireRemoteClusterAuthentication bool          `mapstructure:"require_remote_cluster_authentication"`
}

// TLSConfig holds the internode and gateway server sections plus the
// outbound client section (section 7.22, Appendix I.4). Full mTLS
// validation lands with N04 (M14.6); M0.3 checks certificate/key pairing.
type TLSConfig struct {
	Client    ClientTLSConfig `mapstructure:"client"`
	Internode ServerTLSConfig `mapstructure:"internode"`
	Gateway   ServerTLSConfig `mapstructure:"gateway"`
}

// ServerTLSConfig is one server-side TLS section.
type ServerTLSConfig struct {
	CertFile                    string   `mapstructure:"cert_file"`
	KeyFile                     string   `mapstructure:"key_file"`
	ClientCAFiles               []string `mapstructure:"client_ca_files"`
	RequireClientAuthentication bool     `mapstructure:"require_client_authentication"`
}

// ClientTLSConfig is the outbound-client TLS section.
type ClientTLSConfig struct {
	ServerName  string   `mapstructure:"server_name"`
	RootCAFiles []string `mapstructure:"root_ca_files"`
}
