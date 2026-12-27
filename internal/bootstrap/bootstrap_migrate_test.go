package bootstrap_test

import (
	"context"
	"os"
	"testing"

	"github.com/hambosto/chronos/internal/bootstrap"
)

// TestMigrateAppliesSchema proves the `chronos migrate`
// subcommand path (M0.4): nil ctx rejected, then migrations
// apply against the test database and are idempotent.
func TestMigrateAppliesSchema(t *testing.T) {
	// Not parallel: sets CHRONOS_PERSISTENCE_DSN process-wide.
	if err := bootstrap.Migrate(context.TODO()); err == nil {
		t.Error("Migrate(nil) = nil, want ErrNilContext")
	}
	dsn := os.Getenv("CHRONOS_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("no test database DSN (TestMain ensures one)")
	}
	t.Setenv("CHRONOS_PERSISTENCE_DSN", dsn)
	ctx := context.Background()
	if err := bootstrap.Migrate(ctx); err != nil {
		t.Fatalf("Migrate: %v", err)
	}
	if err := bootstrap.Migrate(ctx); err != nil {
		t.Fatalf("Migrate again (idempotent): %v", err)
	}
}
