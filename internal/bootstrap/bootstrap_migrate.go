package bootstrap

import (
	"context"
	"fmt"
	"os"

	"github.com/hambosto/chronos/internal/configuration"
	"github.com/hambosto/chronos/internal/persistence/pool"
)

// Migrate applies pending migrations and exits (the M0.4
// `chronos migrate` subcommand): it loads configuration, opens
// the pool, runs the embedded migration set, and closes.
func Migrate(ctx context.Context) error {
	if ctx == nil {
		return ErrNilContext
	}
	cfg, err := configuration.Load(configuration.Options{})
	if err != nil {
		return fmt.Errorf("%w: %w", ErrConfigInvalid, err)
	}
	if err := cfg.Validate(); err != nil {
		return fmt.Errorf("%w: %w", ErrConfigInvalid, err)
	}
	dbPool, err := pool.Open(ctx, pool.Options{
		DSN:             cfg.Persistence.DSN,
		MaxConns:        cfg.Persistence.MaxConns,
		MinConns:        cfg.Persistence.MinConns,
		MaxConnLifetime: cfg.Persistence.MaxConnLifetime,
		MaxConnIdleTime: cfg.Persistence.MaxConnIdleTime,
		PingTimeout:     cfg.Persistence.PingTimeout,
	})
	if err != nil {
		return fmt.Errorf("%w: %w", ErrDatabaseUnavailable, err)
	}
	defer func() { _ = dbPool.Close() }()
	version, _, err := dbPool.Migrate(ctx)
	if err != nil {
		return fmt.Errorf("bootstrap: migrate: %w", err)
	}
	fmt.Fprintf(os.Stderr, "migrations applied: version %d\n", version)
	return nil
}
