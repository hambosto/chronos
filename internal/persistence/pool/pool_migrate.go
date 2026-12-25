package pool

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/golang-migrate/migrate/v4"
	"github.com/golang-migrate/migrate/v4/database/pgx/v5"
	"github.com/golang-migrate/migrate/v4/source/iofs"
	_ "github.com/jackc/pgx/v5/stdlib" // database/sql driver registration for the migrate runner

	"github.com/hambosto/chronos/internal/persistence/migrations"
)

// Migrate applies all pending embedded migrations on a dedicated
// database/sql handle (section 2: source/iofs over embed.FS + the
// pgx/v5 driver lock) and returns the resulting schema version and
// dirty flag. The runner and its handle are closed before returning;
// the error never contains the DSN.
func (p *Pool) Migrate(ctx context.Context) (version uint, dirty bool, err error) {
	if ctx == nil {
		return 0, false, ErrMigrationFailed
	}
	sqldb, err := sql.Open("pgx/v5", p.dsn)
	if err != nil {
		return 0, false, fmt.Errorf("%w: open sql handle: %w", ErrMigrationFailed, err)
	}
	source, err := iofs.New(migrations.FS, ".")
	if err != nil {
		if closeErr := sqldb.Close(); closeErr != nil {
			return 0, false, fmt.Errorf("migrate: %w", closeErr)
		}
		return 0, false, fmt.Errorf("%w: embed source: %w", ErrMigrationFailed, err)
	}
	driver, err := pgx.WithInstance(sqldb, &pgx.Config{})
	if err != nil {
		if closeErr := sqldb.Close(); closeErr != nil {
			return 0, false, fmt.Errorf("migrate: %w", closeErr)
		}
		return 0, false, fmt.Errorf("%w: driver: %w", ErrMigrationFailed, err)
	}
	migrator, err := migrate.NewWithInstance("iofs", source, "pgx/v5", driver)
	if err != nil {
		if closeErr := sqldb.Close(); closeErr != nil {
			return 0, false, fmt.Errorf("migrate: %w", closeErr)
		}
		return 0, false, fmt.Errorf("%w: new runner: %w", ErrMigrationFailed, err)
	}
	defer func() {
		// The migration driver owns the dedicated database/sql handle
		// (its Close also closes the pinned lock connection). A close
		// failure after a successful run is surfaced; after a failed
		// run the original error wins.
		sourceErr, databaseErr := migrator.Close()
		if err == nil {
			if sourceErr != nil {
				err = sourceErr
			} else {
				err = databaseErr
			}
		}
	}()
	// golang-migrate has no ctx-aware Up; run it on a goroutine so
	// caller cancellation unblocks the caller promptly. The
	// migration itself continues in the background (its driver
	// lock serializes concurrent migrators); the deferred Close
	// above still runs when Up returns.
	upDone := make(chan error, 1)
	go func() { upDone <- migrator.Up() }()
	select {
	case upErr := <-upDone:
		if upErr != nil && !errors.Is(upErr, migrate.ErrNoChange) {
			return 0, false, fmt.Errorf("%w: %w", ErrMigrationFailed, upErr)
		}
	case <-ctx.Done():
		return 0, false, fmt.Errorf("%w: %w", ErrMigrationFailed, ctx.Err())
	}
	version, dirty, err = migrator.Version()
	if errors.Is(err, migrate.ErrNilVersion) {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, fmt.Errorf("%w: %w", ErrMigrationFailed, err)
	}
	return version, dirty, nil
}
