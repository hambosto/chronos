package configuration

// ClusterConfig holds cluster metadata (section 7.22): the current cluster
// name, the failover-version increment, the global-namespace switch
// (default off), and the known cluster endpoints.
type ClusterConfig struct {
	Name                     string   `mapstructure:"name"`
	FailoverVersionIncrement int64    `mapstructure:"failover_version_increment"`
	GlobalNamespacesEnabled  bool     `mapstructure:"global_namespaces_enabled"`
	Endpoints                []string `mapstructure:"endpoints"`
}
