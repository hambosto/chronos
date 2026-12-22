package configuration

import "time"

// ClusterConfig holds cluster metadata (section 7.22): the current cluster
// name, the failover-version increment, the global-namespace switch
// (default off), and the known cluster endpoints.
type ClusterConfig struct {
	Name                     string   `mapstructure:"name"`
	FailoverVersionIncrement int64    `mapstructure:"failover_version_increment"`
	GlobalNamespacesEnabled  bool     `mapstructure:"global_namespaces_enabled"`
	Endpoints                []string `mapstructure:"endpoints"`
}

// ArchivalConfig holds server-level archival settings (section 7.22).
// An empty provider disables archival at server level; namespace config
// may still enable it (N05, M14.7).
type ArchivalConfig struct {
	Provider string `mapstructure:"provider"`
	URI      string `mapstructure:"uri"`
}

// DynamicConfigPollMinimum is the smallest allowed dynamic-config poll
// interval (section 7.22); the default poll is 10s (D01, M13b.4).
const DynamicConfigPollMinimum = 5 * time.Second

// DynamicConfig holds dynamic-configuration loader settings.
type DynamicConfig struct {
	PollInterval time.Duration `mapstructure:"poll_interval"`
}
