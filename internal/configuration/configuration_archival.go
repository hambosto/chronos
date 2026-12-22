package configuration

// ArchivalConfig holds server-level archival settings (section 7.22).
// An empty provider disables archival at server level; namespace config
// may still enable it (N05, M14.7).
type ArchivalConfig struct {
	Provider string `mapstructure:"provider"`
	URI      string `mapstructure:"uri"`
}
