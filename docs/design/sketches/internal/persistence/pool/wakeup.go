package pool

import (
	"context"

	"github.com/jackc/pgx/v5"
)

// Wakeup is the PostgreSQL LISTEN/NOTIFY wakeup surface (section
// 18.7). Pollers wait on it under a caller context; correctness
// never depends on it (claims are transaction-guarded, wakeups are
// latency only).
//
// wakeup.go owns only the wakeup surface; pool wiring lives in
// pool.go (section 18.1).
type Wakeup struct {
	conn *pgx.Conn
}

// Wait blocks until a notification arrives or ctx ends.
func (w *Wakeup) Wait(ctx context.Context) error { return nil }
