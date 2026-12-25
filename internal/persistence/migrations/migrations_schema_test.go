//go:build integration

package migrations_test

import (
	"os"
	"testing"
	"time"

	"github.com/hambosto/chronos/internal/persistence/pool"
)

func TestCoreSchemaUpDown(t *testing.T) {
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
	if version != 4 || dirty {
		t.Errorf("version = %d dirty = %v, want 4/false (000001+000002+000003+000004)", version, dirty)
	}
}
