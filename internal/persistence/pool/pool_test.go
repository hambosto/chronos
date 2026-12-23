package pool_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/hambosto/chronos/internal/persistence/pool"
	"go.uber.org/goleak"
)

// TestMain verifies no goroutines leak from pool tests (section 18a.9:
// every goroutine has an owner). pgxpool's backgroundHealthCheck is
// the one exact-function ignore (it exits only on pool Close).
func TestMain(m *testing.M) {
	goleak.VerifyTestMain(m,
		goleak.IgnoreAnyFunction("github.com/jackc/pgx/v5/pgxpool.(*Pool).backgroundHealthCheck"))
}

func TestOpenBadDSN(t *testing.T) {
	t.Parallel()
	_, err := pool.Open(context.Background(), "://not-a-dsn", 20, 2, time.Hour, 30*time.Minute, 5*time.Second)
	if err == nil {
		t.Fatal("expected parse error")
	}
	if strings.Contains(err.Error(), "chronos:chronos@") {
		t.Errorf("error must not contain DSN credentials: %v", err)
	}
}

func TestOpenUnreachable(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_, err := pool.Open(ctx, "postgres://chronos:chronos@127.0.0.1:1/chronos?sslmode=disable", 20, 2, time.Hour, 30*time.Minute, 2*time.Second)
	if err == nil {
		t.Fatal("expected ping failure")
	}
	if !errors.Is(err, pool.ErrPingFailed) {
		t.Errorf("err = %v, want ErrPingFailed", err)
	}
	if strings.Contains(err.Error(), "chronos:chronos@") {
		t.Errorf("error must not contain DSN credentials: %v", err)
	}
}
