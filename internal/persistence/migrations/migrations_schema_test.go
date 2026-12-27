//go:build integration

package migrations_test

import (
	"os"
	"testing"
	"time"

	"github.com/hambosto/chronos/internal/persistence/pool"
	"github.com/hambosto/chronos/test/testdb"
)

func TestCoreSchemaUpDown(t *testing.T) {
	t.Parallel()
	// Empty database (never migrated): Up must land at version 5.
	// This is the one scenario that must NOT use a template clone.
	dsn := testdb.FreshDatabase(t, os.Getenv("CHRONOS_TEST_DATABASE_URL"), "chronos_schema")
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
	if version != 5 || dirty {
		t.Errorf("version = %d dirty = %v, want 5/false (000001+...+000005)", version, dirty)
	}
}
