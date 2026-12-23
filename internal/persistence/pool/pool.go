package pool

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/golang-migrate/migrate/v4"
	pgxdriver "github.com/golang-migrate/migrate/v4/database/pgx/v5"
	"github.com/golang-migrate/migrate/v4/source/iofs"
	"github.com/hambosto/chronos/internal/persistence/migrations"
	"github.com/jackc/pgx/v5/pgxpool"
)

// ErrPingFailed reports a failed startup connection check. The wrapped
// error never contains the DSN.
var ErrPingFailed = errors.New("persistence: ping failed")

// ErrMigrationFailed reports a failed migration run. The wrapped error
// never contains the DSN.
var ErrMigrationFailed = errors.New("persistence: migration failed")

// Pool is the PostgreSQL pool wiring for one store. It opens no
// transactions; the single transaction site is repository.Bundle (M1.2).
// Migration execution is separate (Migrate): pool wiring stays pure
// pgxpool, and the golang-migrate runner — whose pgx/v5 driver is
// database/sql-based (section 2) — is built and closed inside Migrate.
type Pool struct {
	pgx *pgxpool.Pool
	dsn string
}

// Open builds a pgxpool from the DSN, pins the pool sizes from
// configuration (section 2: pgxpool ParseConfig field pinning — there is
// no acquire-timeout field; the caller's context bounds acquisition),
// and verifies connectivity. It does not run migrations; call Migrate.
func Open(ctx context.Context, dsn string, maxConns, minConns int32, lifetime, idleTime, pingTimeout time.Duration) (*Pool, error) {
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		return nil, fmt.Errorf("persistence: parse config: %w", err)
	}
	cfg.MaxConns = maxConns
	cfg.MinConns = minConns
	cfg.MaxConnLifetime = lifetime
	cfg.MaxConnIdleTime = idleTime
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("persistence: open pool: %w", err)
	}
	pingCtx, cancel := context.WithTimeout(ctx, pingTimeout)
	defer cancel()
	if err := pool.Ping(pingCtx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("%w: %w", ErrPingFailed, err)
	}
	return &Pool{pgx: pool, dsn: dsn}, nil
}

// PGX returns the underlying pgxpool for generated queries and the
// repository bundle. Callers must not open transactions on it directly
// (Bundle.Transact is the only transaction site, section 18a.6).
func (p *Pool) PGX() *pgxpool.Pool {
	return p.pgx
}

// Close releases the pool. It returns nil today (pgxpool.Close has no
// error); the signature keeps the close error channel for symmetry
// with the migration handle lifecycle.
func (p *Pool) Close() error {
	p.pgx.Close()
	return nil
}

// Ping verifies the pool answers queries.
func (p *Pool) Ping(ctx context.Context) error {
	if err := p.pgx.Ping(ctx); err != nil {
		return fmt.Errorf("%w: %w", ErrPingFailed, err)
	}
	return nil
}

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
			return 0, false, closeErr
		}
		return 0, false, fmt.Errorf("%w: embed source: %w", ErrMigrationFailed, err)
	}
	driver, err := pgxdriver.WithInstance(sqldb, &pgxdriver.Config{})
	if err != nil {
		if closeErr := sqldb.Close(); closeErr != nil {
			return 0, false, closeErr
		}
		return 0, false, fmt.Errorf("%w: driver: %w", ErrMigrationFailed, err)
	}
	migrator, err := migrate.NewWithInstance("iofs", source, "pgx/v5", driver)
	if err != nil {
		if closeErr := sqldb.Close(); closeErr != nil {
			return 0, false, closeErr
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
	if err := migrator.Up(); err != nil && !errors.Is(err, migrate.ErrNoChange) {
		return 0, false, fmt.Errorf("%w: %w", ErrMigrationFailed, err)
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
