package persistence

import (
	"errors"
	"fmt"
)

// ErrUnsupportedPlugin reports a selected datastore plugin that is not
// implemented. Only postgres is implemented (DECISIONS section 21);
// other plugin names parse for T10 compatibility and are rejected at
// startup when selected.
var ErrUnsupportedPlugin = errors.New("persistence: unsupported datastore plugin")

// PluginPostgres is the only implemented datastore plugin.
const PluginPostgres = "postgres"

// StoreConfig names one configured datastore (section 7.21). config.go
// owns only the two-store configuration types (one concern, section
// 18.1); the loader values live in internal/configuration.
type StoreConfig struct {
	Name         string
	Plugin       string
	DatabaseName string
}

// Config is the two-store configuration: the default history/metadata
// store plus the catalog store, over named datastores. Only the postgres
// plugin is implemented; other plugin names are rejected by Validate
// when selected. The catalog store follows the section 2.1 glossary.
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

// Validate reports the first unsupported plugin selection. It never
// includes datastore contents (names are configuration, not secrets).
func (c Config) Validate() error {
	names := []string{"default", "catalog"}
	if c.SecondaryCatalogStore != "" {
		names = append(names, "secondary")
	}
	for _, name := range names {
		store, ok := c.Datastores[name]
		if !ok {
			return fmt.Errorf("%w: datastore %q not configured", ErrUnsupportedPlugin, name)
		}
		if store.Plugin != PluginPostgres {
			return fmt.Errorf("%w: %q selects plugin %q", ErrUnsupportedPlugin, name, store.Plugin)
		}
	}
	return nil
}
