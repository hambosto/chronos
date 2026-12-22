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
// The migrator is built once in Open and owned by the Pool (section
// 18.2: no private helper methods — state lives on the owning type).
type Pool struct {
	pgx      *pgxpool.Pool
	migrator *migrate.Migrate
}

// Open builds a pgxpool from the DSN, pins the pool sizes from
// configuration (section 2: pgxpool ParseConfig field pinning — there is
// no acquire-timeout field; the caller's context bounds acquisition),
// verifies connectivity, and builds the embedded golang-migrate runner
// (source/iofs over embed.FS + the pgx/v5 driver on a dedicated
// database/sql handle, section 18.7).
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
	sqldb, err := sql.Open("pgx/v5", cfg.ConnString())
	if err != nil {
		pool.Close()
		return nil, fmt.Errorf("%w: open sql handle: %w", ErrMigrationFailed, err)
	}
	source, err := iofs.New(migrations.FS, ".")
	if err != nil {
		pool.Close()
		if closeErr := sqldb.Close(); closeErr != nil {
			return nil, closeErr
		}
		return nil, fmt.Errorf("%w: embed source: %w", ErrMigrationFailed, err)
	}
	driver, err := pgxdriver.WithInstance(sqldb, &pgxdriver.Config{})
	if err != nil {
		pool.Close()
		if closeErr := sqldb.Close(); closeErr != nil {
			return nil, closeErr
		}
		return nil, fmt.Errorf("%w: driver: %w", ErrMigrationFailed, err)
	}
	migrator, err := migrate.NewWithInstance("iofs", source, "pgx/v5", driver)
	if err != nil {
		pool.Close()
		if closeErr := sqldb.Close(); closeErr != nil {
			return nil, closeErr
		}
		return nil, fmt.Errorf("%w: new runner: %w", ErrMigrationFailed, err)
	}
	return &Pool{pgx: pool, migrator: migrator}, nil
}

// Close releases the pool and the migration runner (which owns the
// dedicated database/sql handle). It returns the first close error.
func (p *Pool) Close() error {
	sourceErr, databaseErr := p.migrator.Close()
	p.pgx.Close()
	if sourceErr != nil {
		return sourceErr
	}
	return databaseErr
}

// Ping verifies the pool answers queries.
func (p *Pool) Ping(ctx context.Context) error {
	if err := p.pgx.Ping(ctx); err != nil {
		return fmt.Errorf("%w: %w", ErrPingFailed, err)
	}
	return nil
}

// Version returns the applied migration version (0 when none).
func (p *Pool) Version() (uint, bool, error) {
	version, dirty, err := p.migrator.Version()
	if errors.Is(err, migrate.ErrNilVersion) {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, fmt.Errorf("%w: %w", ErrMigrationFailed, err)
	}
	return version, dirty, nil
}

// Up applies all pending migrations.
func (p *Pool) Up() error {
	if err := p.migrator.Up(); err != nil && !errors.Is(err, migrate.ErrNoChange) {
		return fmt.Errorf("%w: %w", ErrMigrationFailed, err)
	}
	return nil
}
