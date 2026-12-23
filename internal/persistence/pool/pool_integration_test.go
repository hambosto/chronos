//go:build integration

package pool_test

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/hambosto/chronos/internal/persistence/pool"
)

// TestPoolMigrate proves the embedded golang-migrate runner applies the
// initial skeleton against PostgreSQL 17 through Pool.Migrate, and
// that a second run is a no-change success.
func TestPoolMigrate(t *testing.T) {
	dsn := os.Getenv("CHRONOS_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("CHRONOS_TEST_DATABASE_URL not set")
	}
	ctx := context.Background()
	p, err := pool.Open(ctx, dsn, 20, 2, time.Hour, 30*time.Minute, 5*time.Second)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer func() {
		if err := p.Close(); err != nil {
			t.Errorf("Close: %v", err)
		}
	}()
	version, dirty, err := p.Migrate(ctx)
	if err != nil {
		t.Fatalf("Migrate: %v", err)
	}
	if version < 1 || dirty {
		t.Errorf("version = %d dirty = %v, want >=1/false", version, dirty)
	}
	version, dirty, err = p.Migrate(ctx)
	if err != nil {
		t.Fatalf("second Migrate (no change): %v", err)
	}
	if version < 1 || dirty {
		t.Errorf("version = %d dirty = %v, want >=1/false", version, dirty)
	}
}
