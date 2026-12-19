// Package persistence sketches the transaction helper contract (section 18.7).
package persistence

import (
	"context"
	"errors"
	"fmt"
	"time"
)

// Tx is one transaction's write surface (pgx.Tx in the product).
type Tx interface {
	Exec(ctx context.Context, sql string, args ...any) error
	Commit(ctx context.Context) error
	Rollback(ctx context.Context) error
}

// Pool begins transactions (pgxpool.Pool in the product).
type Pool interface {
	BeginTx(ctx context.Context) (Tx, error)
}

// sqlStater is implemented by pgconn.PgError in the product.
type sqlStater interface {
	SQLState() string
}

// RunInTx runs fn once at Read Committed, retrying only serialization
// failures (40001) and deadlocks (40P01) with bounded attempts and
// context-aware backoff. fn is transaction-pure: external effects
// happen once, after commit, in the caller.
func RunInTx(ctx context.Context, pool Pool, fn func(tx Tx) error) error {
	const maxAttempts = 5
	var lastErr error
	for attempt := 0; attempt < maxAttempts; attempt++ {
		if attempt > 0 {
			if err := sleepBackoff(ctx, attempt); err != nil {
				return err
			}
		}
		err := runOnce(ctx, pool, fn)
		if err == nil {
			return nil
		}
		lastErr = err
		if !isRetryable(err) {
			return fmt.Errorf("run tx: %w", err)
		}
	}
	return fmt.Errorf("run tx after %d attempts: %w", maxAttempts, lastErr)
}

func runOnce(ctx context.Context, pool Pool, fn func(tx Tx) error) error {
	tx, err := pool.BeginTx(ctx)
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	defer tx.Rollback(ctx) //nolint:errcheck // rollback after commit is a no-op error
	if err := fn(tx); err != nil {
		return fmt.Errorf("tx work: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit tx: %w", err)
	}
	return nil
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
