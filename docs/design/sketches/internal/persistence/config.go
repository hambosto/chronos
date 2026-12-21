package persistence

// StoreConfig names one configured datastore (section 7.21).
//
// config.go owns only the two-store configuration types (one
// concern, section 18.1); validation lives in internal/configuration.
type StoreConfig struct {
	Name         string
	Plugin       string // postgres (the only implemented plugin)
	DatabaseName string
}

// Config is the two-store configuration: the default history/metadata
// store plus the visibility store, over named datastores. Only the
// postgres plugin is implemented (DECISIONS section 21); other
// plugin names parse for T10 compatibility and are rejected at
// startup when selected.
type Config struct {
	DefaultStore             string
	VisibilityStore          string
	SecondaryVisibilityStore string // empty = single visibility store
	NumHistoryShards         int
	Datastores               map[string]StoreConfig
}

// ClusterMetadata is the static cluster identity every store reads.
type ClusterMetadata struct {
	ClusterName              string
	FailoverVersionIncrement int64
	IsGlobalDomainEnabled    bool
}
