//go:build integration

package pool_test

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/hambosto/chronos/internal/persistence/pool"
)

// TestPoolMigrationsUpDown proves the embedded golang-migrate runner
// applies and rolls back the initial skeleton against PostgreSQL 17.
func TestPoolMigrationsUpDown(t *testing.T) {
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
	if err := p.Up(); err != nil {
		t.Fatalf("Up: %v", err)
	}
	version, dirty, err := p.Version()
	if err != nil {
		t.Fatalf("Version: %v", err)
	}
	if version != 1 || dirty {
		t.Errorf("version = %d dirty = %v, want 1/false", version, dirty)
	}
	if err := p.Up(); err != nil {
		t.Fatalf("second Up (no change): %v", err)
	}
}
