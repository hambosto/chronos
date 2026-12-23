package persistence

// StoreConfig names one configured PostgreSQL datastore (section
// 7.21). config.go owns only the two-store configuration types (one
// concern, section 18.1); validation lives in internal/configuration.
// There is no datastore plugin selection: PostgreSQL is the only
// backend (DECISIONS section 21/56).
type StoreConfig struct {
	Name         string
	DatabaseName string
}

// Config is the two-store configuration: the default history/metadata
// store plus the catalog store, over named PostgreSQL datastores.
type Config struct {
	DefaultStore             string
	VisibilityStore          string
	SecondaryVisibilityStore string // empty = single catalog store
	NumHistoryShards         int
	Datastores               map[string]StoreConfig
}

// ClusterMetadata is the static cluster identity every store reads.
type ClusterMetadata struct {
	ClusterName              string
	FailoverVersionIncrement int64
	IsGlobalDomainEnabled    bool
}
