// Package pool holds pool wiring and LISTEN/NOTIFY wakeups only
// (section 18.7). It opens no transactions and carries no retry
// machinery: serialization and deadlock errors surface to the caller.
package pool

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// ErrPingFailed reports a failed startup connection check. The wrapped
// error never contains the DSN.
var ErrPingFailed = errors.New("persistence: ping failed")

// ErrMigrationFailed reports a failed migration run. The wrapped error
// never contains the DSN.
var ErrMigrationFailed = errors.New("persistence: migration failed")

// Pool is the PostgreSQL pool wiring for one store. It opens no
// transactions; the single transaction site is repository.Bundle
// (section 18a.6). Migration execution is a separate concern
// (pool_migrate.go); pool wiring here stays pure pgxpool.
type Pool struct {
	pool   *pgxpool.Pool
	wakeup *Wakeup
	dsn    string
	size   int32
}

// Options carries the pool construction inputs (section 18.1: exported
// functions take at most 4 parameters).
type Options struct {
	DSN             string
	MaxConns        int32
	MinConns        int32
	MaxConnLifetime time.Duration
	MaxConnIdleTime time.Duration
	PingTimeout     time.Duration
}

// Open builds a pgxpool from the DSN, pins the pool sizes from
// configuration (section 2: pgxpool ParseConfig field pinning — there
// is no acquire-timeout field; the caller's context bounds
// acquisition), and verifies connectivity. It does not run
// migrations; call Migrate.
func Open(ctx context.Context, opts Options) (*Pool, error) {
	if ctx == nil {
		return nil, fmt.Errorf("persistence: %w", ErrPingFailed)
	}
	if opts.PingTimeout <= 0 {
		return nil, fmt.Errorf("persistence: %w: ping timeout must be positive", ErrPingFailed)
	}
	cfg, err := pgxpool.ParseConfig(opts.DSN)
	if err != nil {
		return nil, fmt.Errorf("persistence: parse config: %w", err)
	}
	cfg.MaxConns = opts.MaxConns
	cfg.MinConns = opts.MinConns
	cfg.MaxConnLifetime = opts.MaxConnLifetime
	cfg.MaxConnIdleTime = opts.MaxConnIdleTime
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("persistence: open pool: %w", err)
	}
	pingCtx, cancel := context.WithTimeout(ctx, opts.PingTimeout)
	defer cancel()
	if err := pool.Ping(pingCtx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("%w: %w", ErrPingFailed, err)
	}
	// Best-effort wakeup: construction failure falls back to
	// dispatcher claim sweeps (section 18.7), never a startup error.
	wakeup, wakeupErr := NewWakeup(ctx, pool)
	if wakeupErr != nil {
		wakeup = nil
	}
	return &Pool{
		size:   opts.MaxConns,
		pool:   pool,
		dsn:    opts.DSN,
		wakeup: wakeup,
	}, nil
}

// Wakeup returns the LISTEN/NOTIFY broadcast surface (section 18.7),
// or nil when construction was unavailable; dispatcher polling then
// relies on its periodic claim sweep alone.
func (p *Pool) Wakeup() *Wakeup {
	return p.wakeup
}

// Pool returns the underlying pgxpool for generated queries and the
// repository bundle. Callers must not open transactions on it directly
// (Bundle.Transact is the only transaction site, section 18a.6).
func (p *Pool) Pool() *pgxpool.Pool {
	return p.pool
}

// Size returns the configured pool ceiling (section 18 pool
// budget: background claim loops size against it).
func (p *Pool) Size() int32 {
	return p.size
}

// Close releases the pool. It returns nil today (pgxpool.Close has no
// error); the signature keeps the close error channel for symmetry
// with the migration handle lifecycle.
func (p *Pool) Close() error {
	if p.wakeup != nil {
		p.wakeup.Close()
	}
	p.pool.Close()
	return nil
}

// Ping verifies the pool answers queries.
func (p *Pool) Ping(ctx context.Context) error {
	if err := p.pool.Ping(ctx); err != nil {
		return fmt.Errorf("%w: %w", ErrPingFailed, err)
	}
	return nil
}
