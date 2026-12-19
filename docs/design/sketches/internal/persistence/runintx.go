// Package persistence sketches the sqlc-backed store contract (section 18.7).
//
// Layout (normative):
//
//	internal/persistence/postgres/
//	  store.go      hand-written: Store, NewStore, ExecTx (this file's shape)
//	  sql/          authored SQL statements consumed by sqlc (never Go strings)
//	  queries/      sqlc-generated Go (package queries) — never hand-edited
//	  migrations/   golang-migrate SQL (DDL + schema versions)
//
// All SQL is authored once in sql/*.sql and generated into typed methods
// on Queries. Hand-written Go contains no SQL text: Go code calls
// generated methods only.
package persistence

import (
	"context"
	"errors"
	"fmt"
	"time"
)

// DBTX is the small surface sqlc generates against (pgxpool.Pool and
// pgx.Tx both satisfy it).
type DBTX interface {
	Exec(ctx context.Context, sql string, args ...any) error
}

// Queries is the sqlc-generated query set (package queries in the
// product). The product type is generated; this sketch declares the
// shape the transaction helper depends on.
type Queries struct{ db DBTX }

// New constructs the generated query set over a pool or transaction
// (sqlc emits this constructor; sketched here).
func New(db DBTX) *Queries { return &Queries{db: db} }

// Store embeds the generated Queries and owns the pool. It is the only
// hand-written persistence type.
type Store struct {
	*Queries
	connPool Pool
}

// NewStore constructs a Store over a pool.
func NewStore(pool Pool) *Store {
	return &Store{connPool: pool, Queries: New(pool)}
}

// Pool begins transactions and executes queries (pgxpool.Pool in the
// product: it satisfies DBTX and begins transactions).
type Pool interface {
	DBTX
	BeginTx(ctx context.Context) (Tx, error)
}

// Tx is one transaction's write surface (pgx.Tx in the product).
type Tx interface {
	Exec(ctx context.Context, sql string, args ...any) error
	Commit(ctx context.Context) error
	Rollback(ctx context.Context) error
}

// ExecTx runs fn with transaction-scoped *Queries. fn is
// transaction-pure: it may call generated query methods only and must
// not perform external effects; side effects happen once, after
// commit, in the caller. ExecTx retries only serialization failures
// (40001) and deadlocks (40P01) with bounded attempts and
// context-aware backoff, at Read Committed on one pooled connection.
func (s *Store) ExecTx(ctx context.Context, fn func(*Queries) error) error {
	const maxAttempts = 5
	var lastErr error
	for attempt := 0; attempt < maxAttempts; attempt++ {
		if attempt > 0 {
			if err := sleepBackoff(ctx, attempt); err != nil {
				return err
			}
		}
		err := s.execOnce(ctx, fn)
		if err == nil {
			return nil
		}
		lastErr = err
		if !isRetryable(err) {
			return fmt.Errorf("exec tx: %w", err)
		}
	}
	return fmt.Errorf("exec tx after %d attempts: %w", maxAttempts, lastErr)
}

func (s *Store) execOnce(ctx context.Context, fn func(*Queries) error) error {
	tx, err := s.connPool.BeginTx(ctx)
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	defer tx.Rollback(ctx) //nolint:errcheck // rollback after commit is a no-op error
	q := New(tx)
	if err := fn(q); err != nil {
		return fmt.Errorf("tx work: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit tx: %w", err)
	}
	return nil
}

// sqlStater is implemented by pgconn.PgError in the product.
type sqlStater interface {
	SQLState() string
}

func isRetryable(err error) bool {
	var st sqlStater
	if !errors.As(err, &st) {
		return false
	}
	code := st.SQLState()
	return code == "40001" || code == "40P01" || code == "55P03"
}

func sleepBackoff(ctx context.Context, attempt int) error {
	d := time.Duration(1<<attempt) * 10 * time.Millisecond
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return fmt.Errorf("retry backoff: %w", ctx.Err())
	case <-t.C:
		return nil
	}
}
