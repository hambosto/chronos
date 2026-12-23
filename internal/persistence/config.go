package persistence

import (
	"errors"
	"fmt"
)

// ErrStoreNotConfigured reports a selected store with no datastore entry.
var ErrStoreNotConfigured = errors.New("persistence: store not configured")

// StoreConfig names one configured PostgreSQL datastore (section 7.21).
// config.go owns only the two-store configuration types (one concern,
// section 18.1); the loader values live in internal/configuration.
// There is no datastore plugin selection: PostgreSQL is the only
// backend (DECISIONS section 21/56).
type StoreConfig struct {
	Name         string
	DatabaseName string
}

// Config is the two-store configuration: the default history/metadata
// store plus the catalog store, over named PostgreSQL datastores. The
// catalog store follows the section 2.1 glossary.
type Config struct {
	DefaultStore          string
	CatalogStore          string
	SecondaryCatalogStore string // empty = single catalog store
	NumHistoryShards      int
	Datastores            map[string]StoreConfig
}

// ClusterMetadata is the static cluster identity every store reads.
type ClusterMetadata struct {
	ClusterName              string
	FailoverVersionIncrement int64
	IsGlobalDomainEnabled    bool
}

// Validate reports the first selected store with no datastore entry.
func (c Config) Validate() error {
	names := []string{"default", "catalog"}
	if c.SecondaryCatalogStore != "" {
		names = append(names, "secondary")
	}
	for _, name := range names {
		if _, ok := c.Datastores[name]; !ok {
			return fmt.Errorf("%w: datastore %q not configured", ErrStoreNotConfigured, name)
		}
	}
	return nil
}
