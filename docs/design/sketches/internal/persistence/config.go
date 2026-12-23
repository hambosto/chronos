package persistence

// Config is the two-store configuration (section 7.21): the default
// history/metadata store plus the catalog store. Both stores are
// PostgreSQL in the same database — there is no datastore map, no
// plugin selection, and no other backend (DECISIONS section 21/56/57).
// config.go owns only these types (one concern, section 18.1); the
// loader values live in internal/configuration.
type Config struct {
	DefaultStore             string
	VisibilityStore          string
	SecondaryVisibilityStore string // empty = single catalog store
	NumHistoryShards         int
}

// ClusterMetadata is the static cluster identity every store reads.
type ClusterMetadata struct {
	ClusterName              string
	FailoverVersionIncrement int64
	IsGlobalDomainEnabled    bool
}
