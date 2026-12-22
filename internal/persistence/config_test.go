package persistence_test

import (
	"errors"
	"testing"

	"github.com/hambosto/chronos/internal/persistence"
)

func TestConfigValidate(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		cfg  persistence.Config
		want error
	}{
		{"postgres only", persistence.Config{
			DefaultStore: "default",
			CatalogStore: "catalog",
			Datastores: map[string]persistence.StoreConfig{
				"default": {Name: "default", Plugin: "postgres", DatabaseName: "chronos"},
				"catalog": {Name: "catalog", Plugin: "postgres", DatabaseName: "chronos"},
			},
		}, nil},
		{"cassandra selected", persistence.Config{
			DefaultStore: "default",
			CatalogStore: "catalog",
			Datastores: map[string]persistence.StoreConfig{
				"default": {Name: "default", Plugin: "cassandra", DatabaseName: "chronos"},
				"catalog": {Name: "catalog", Plugin: "postgres", DatabaseName: "chronos"},
			},
		}, persistence.ErrUnsupportedPlugin},
		{"secondary elasticsearch", persistence.Config{
			DefaultStore:          "default",
			CatalogStore:          "catalog",
			SecondaryCatalogStore: "secondary",
			Datastores: map[string]persistence.StoreConfig{
				"default":   {Name: "default", Plugin: "postgres", DatabaseName: "chronos"},
				"catalog":   {Name: "catalog", Plugin: "postgres", DatabaseName: "chronos"},
				"secondary": {Name: "secondary", Plugin: "elasticsearch", DatabaseName: "chronos"},
			},
		}, persistence.ErrUnsupportedPlugin},
		{"missing catalog", persistence.Config{
			DefaultStore: "default",
			CatalogStore: "catalog",
			Datastores: map[string]persistence.StoreConfig{
				"default": {Name: "default", Plugin: "postgres", DatabaseName: "chronos"},
			},
		}, persistence.ErrUnsupportedPlugin},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if err := tc.cfg.Validate(); !errors.Is(err, tc.want) {
				t.Errorf("Validate err = %v, want %v", err, tc.want)
			}
		})
	}
}
