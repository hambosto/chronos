package pool_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"go.uber.org/goleak"

	"github.com/hambosto/chronos/internal/persistence/pool"
	"github.com/hambosto/chronos/test/testdb"
)

// TestMain ensures the integration-test database (testcontainers
// when the compose DSN is unset, DECISIONS section 58 A5), runs the
// suite, verifies no goroutines leak (section 18a.9; pgxpool's
// backgroundHealthCheck is the one exact-function ignore), and exits.
func TestMain(m *testing.M) {
	cleanup := testdb.EnsureDSN()
	code := m.Run()
	cleanup()
	if leaks := goleak.Find(
		goleak.IgnoreAnyFunction("github.com/jackc/pgx/v5/pgxpool.(*Pool).backgroundHealthCheck"),
		goleak.IgnoreAnyFunction("github.com/Microsoft/go-winio.ioCompletionProcessor"),
		goleak.IgnoreAnyFunction("github.com/testcontainers/testcontainers-go.(*Reaper).connect.func1"),
	); leaks != nil {
		fmt.Fprintf(os.Stderr, "goroutine leaks: %v\n", leaks)
		code = 1
	}
	os.Exit(code)
}

func TestOpenBadDSN(t *testing.T) {
	t.Parallel()
	_, err := pool.Open(t.Context(), pool.Options{
		DSN:             "://not-a-dsn",
		MaxConns:        20,
		MinConns:        2,
		MaxConnLifetime: time.Hour,
		MaxConnIdleTime: 30 * time.Minute,
		PingTimeout:     5 * time.Second,
	})
	if err == nil {
		t.Fatal("expected parse error")
	}
	if strings.Contains(err.Error(), "chronos@") {
		t.Errorf("error must not contain DSN credentials: %v", err)
	}
}

func TestOpenUnreachable(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	_, err := pool.Open(ctx, pool.Options{
		DSN:             "postgres://chronos@127.0.0.1:1/chronos?sslmode=disable",
		MaxConns:        20,
		MinConns:        2,
		MaxConnLifetime: time.Hour,
		MaxConnIdleTime: 30 * time.Minute,
		PingTimeout:     2 * time.Second,
	})
	if err == nil {
		t.Fatal("expected ping failure")
	}
	if !errors.Is(err, pool.ErrPingFailed) {
		t.Errorf("err = %v, want ErrPingFailed", err)
	}
	if strings.Contains(err.Error(), "chronos@") {
		t.Errorf("error must not contain DSN credentials: %v", err)
	}
}
