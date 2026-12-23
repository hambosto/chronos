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
		{"both stores configured", persistence.Config{
			DefaultStore: "default",
			CatalogStore: "catalog",
			Datastores: map[string]persistence.StoreConfig{
				"default": {Name: "default", DatabaseName: "chronos"},
				"catalog": {Name: "catalog", DatabaseName: "chronos"},
			},
		}, nil},
		{"secondary configured", persistence.Config{
			DefaultStore:          "default",
			CatalogStore:          "catalog",
			SecondaryCatalogStore: "secondary",
			Datastores: map[string]persistence.StoreConfig{
				"default":   {Name: "default", DatabaseName: "chronos"},
				"catalog":   {Name: "catalog", DatabaseName: "chronos"},
				"secondary": {Name: "secondary", DatabaseName: "chronos"},
			},
		}, nil},
		{"missing catalog", persistence.Config{
			DefaultStore: "default",
			CatalogStore: "catalog",
			Datastores: map[string]persistence.StoreConfig{
				"default": {Name: "default", DatabaseName: "chronos"},
			},
		}, persistence.ErrStoreNotConfigured},
		{"missing secondary", persistence.Config{
			DefaultStore:          "default",
			CatalogStore:          "catalog",
			SecondaryCatalogStore: "secondary",
			Datastores: map[string]persistence.StoreConfig{
				"default": {Name: "default", DatabaseName: "chronos"},
				"catalog": {Name: "catalog", DatabaseName: "chronos"},
			},
		}, persistence.ErrStoreNotConfigured},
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
