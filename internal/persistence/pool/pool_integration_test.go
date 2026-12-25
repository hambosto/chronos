//go:build integration

package pool_test

import (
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
		t.Fatal("CHRONOS_TEST_DATABASE_URL not set (testdb harness bug)")
	}
	ctx := t.Context()
	p, err := pool.Open(ctx, pool.Options{
		DSN:             dsn,
		MaxConns:        20,
		MinConns:        2,
		MaxConnLifetime: time.Hour,
		MaxConnIdleTime: 30 * time.Minute,
		PingTimeout:     5 * time.Second,
	})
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
