// Package pool is the PostgreSQL adapter: pgx pool wiring,
// LISTEN/NOTIFY wakeups, advisory locks, and the claim transaction.
// The query surface is generated from the single authored SQL tree
// (internal/persistence/sql/) into internal/persistence/query/
// (package query) by sqlc — this package holds only what sqlc
// cannot express.
//
// Files (section 18.1): pool.go (pgx pool wiring only), wakeup.go (LISTEN/NOTIFY wakeup surface only) — no queries and no transactions in this package.
package pool

import (
	"github.com/jackc/pgx/v5/pgxpool"
)

// Pool is the pgx pool handle the generated queries bind to. The
// generated surface itself lives in query/ (package query);
// this type only wires connections.
//
// pool.go owns connection wiring only; LISTEN wakeups live in
// wakeup.go (section 18.1).
type Pool struct {
	pool *pgxpool.Pool
}

// NewPool constructs a Pool over a pgx pool. pool must be non-nil.
func NewPool(pool *pgxpool.Pool) *Pool {
	return &Pool{pool: pool}
}
