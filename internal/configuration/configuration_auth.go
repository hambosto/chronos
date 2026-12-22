package configuration

import (
	"time"
)

// AuthConfig holds authorization settings (section 7.22, Appendix I.4).
// Authorizer and claim mapper default to their built-in implementations;
// a key refresh interval of 0 loads JWKS keys once. Remote-cluster auth
// is fail-closed when RequireRemoteClusterAuth is true.
type AuthConfig struct {
	Audience                 string        `mapstructure:"audience"`
	HeaderName               string        `mapstructure:"header_name"`
	KeySourceURIs            []string      `mapstructure:"key_source_uris"`
	KeyRefreshInterval       time.Duration `mapstructure:"key_refresh_interval"`
	RequireRemoteClusterAuth bool          `mapstructure:"require_remote_cluster_auth"`
}
