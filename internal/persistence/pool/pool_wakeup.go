package pool

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/hambosto/chronos/internal/persistence/query"
)

// ErrWakeupUnavailable reports a wakeup constructed without a pool;
// callers fall back to the periodic claim sweep (section 18.7).
var ErrWakeupUnavailable = errors.New("persistence: wakeup pool is required")

// Wakeup is the LISTEN/NOTIFY wakeup surface (section 18.7): one
// dedicated long-lived connection per process listens on
// chronos_tasks and broadcasts every notification to all current
// waiters. Pollers wait on it outside any transaction; correctness
// never depends on it (claims are transaction-guarded, wakeups are
// latency only) and a periodic claim sweep in the dispatcher covers
// a missed notification. Connection loss re-acquires and re-listens
// until Close.
//
// pool_wakeup.go owns only the wakeup surface; pool wiring lives in
// pool.go (section 18.1).

// WakeupPollInterval is the wakeup poll cadence.
const WakeupPollInterval = 100 * time.Millisecond

// Wakeup coalesces LISTEN/NOTIFY plus poll fallback into one wake signal.
type Wakeup struct {
	pool    *pgxpool.Pool
	waiters map[chan struct{}]struct{}
	done    context.CancelFunc
	mu      sync.Mutex
	closed  atomic.Bool
}

// NewWakeup starts the broadcast loop over one dedicated connection
// from pool. ctx is validated but never parents the loop: the loop
// derives from context.Background() because the wakeup outlives
// any single request and ends only at Close.
func NewWakeup(ctx context.Context, pool *pgxpool.Pool) (*Wakeup, error) {
	if ctx == nil || pool == nil {
		return nil, ErrWakeupUnavailable
	}
	//nolint:contextcheck // process-bound loop ends only at Close, never at a caller ctx (section 18.7)
	ctx, cancel := context.WithCancel(context.Background())
	wakeup := &Wakeup{
		pool:    pool,
		waiters: map[chan struct{}]struct{}{},
		done:    cancel,
	}
	go func() {
		for {
			conn, err := pool.Acquire(ctx)
			if err == nil {
				if err = query.New(conn.Conn()).ListenChronosTasks(ctx); err == nil {
					for {
						if _, err = conn.Conn().WaitForNotification(ctx); err != nil {
							break
						}
						wakeup.mu.Lock()
						for ch := range wakeup.waiters {
							select {
							case ch <- struct{}{}:
							default:
							}
						}
						wakeup.mu.Unlock()
					}
				}
				conn.Release()
			}
			if ctx.Err() != nil {
				return
			}
			timer := time.NewTimer(WakeupPollInterval)
			select {
			case <-ctx.Done():
				timer.Stop()
				return
			case <-timer.C:
			}
		}
	}()
	return wakeup, nil
}

// Wait blocks until the next notification broadcast or ctx ends.
// After Close it returns ErrWakeupUnavailable instead of parking
// on a broadcast that can never come.
func (w *Wakeup) Wait(ctx context.Context) error {
	if ctx == nil {
		return fmt.Errorf("persistence: %w", ErrWakeupUnavailable)
	}
	signal := make(chan struct{}, 1)
	w.mu.Lock()
	if w.closed.Load() {
		w.mu.Unlock()
		return fmt.Errorf("persistence: %w", ErrWakeupUnavailable)
	}
	w.waiters[signal] = struct{}{}
	w.mu.Unlock()
	defer func() {
		w.mu.Lock()
		delete(w.waiters, signal)
		w.mu.Unlock()
	}()
	select {
	case <-signal:
		return nil
	case <-ctx.Done():
		return fmt.Errorf("pool: wakeup wait: %w", ctx.Err())
	}
}

// Close stops the broadcast loop and releases the dedicated
// connection. It is idempotent.
func (w *Wakeup) Close() {
	if w.closed.Swap(true) {
		return
	}
	w.done()
	// Release any parked waiters so none block past Close.
	w.mu.Lock()
	for ch := range w.waiters {
		select {
		case ch <- struct{}{}:
		default:
		}
	}
	w.waiters = map[chan struct{}]struct{}{}
	w.mu.Unlock()
}
