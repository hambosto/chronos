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
