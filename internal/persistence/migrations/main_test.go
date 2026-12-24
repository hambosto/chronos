//go:build integration

package migrations_test

import (
	"fmt"
	"os"
	"testing"

	"go.uber.org/goleak"

	"github.com/hambosto/chronos/test/testdb"
)

// TestMain ensures the integration-test database (testcontainers
// when the compose DSN is unset, DECISIONS section 58 A5), runs the
// suite, terminates the container, verifies no goroutines leak, and
// exits. Exact-function ignores cover pgxpool's health check and
// testcontainers' own session goroutines.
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
