//go:build integration

// Package conformance_test is the real-server/PostgreSQL conformance harness
// (section 15 item 8): one scenario per parity row, named
// TestConformance_<ID>_..., run against a booted server and PostgreSQL
// through this harness. docs/PARITY.md is generated from its results
// (scripts/generate_parity.py); tests are discovered by name, never
// hand-edited into the parity file.
package conformance_test

import (
	"fmt"
	"os"
	"testing"

	"go.uber.org/goleak"

	"github.com/hambosto/chronos/test/testdb"
)

// TestMain starts one postgres:17-alpine container for the package
// when CHRONOS_TEST_DATABASE_URL is unset (DECISIONS section 58 A5),
// runs the suite, terminates the container, verifies no goroutines
// leak, and exits. The compose DSN fast path keeps the container
// when the env var is set. Exact-function ignores cover pgxpool's
// health check and testcontainers' own session goroutines.
func TestMain(m *testing.M) {
	cleanup := testdb.EnsureDSN()
	code := m.Run()
	cleanup()
	if leaks := goleak.Find(
		// The server pool is never closed by service-level tests;
		// its LISTEN loop ends only at pool Close (production Run).
		goleak.IgnoreAnyFunction("github.com/hambosto/chronos/internal/persistence/pool.NewWakeup.func1"),
		goleak.IgnoreAnyFunction("github.com/jackc/pgx/v5/pgxpool.(*Pool).backgroundHealthCheck"),
		goleak.IgnoreAnyFunction("github.com/Microsoft/go-winio.ioCompletionProcessor"),
		goleak.IgnoreAnyFunction("github.com/testcontainers/testcontainers-go.(*Reaper).connect.func1"),
	); leaks != nil {
		fmt.Fprintf(os.Stderr, "goroutine leaks: %v\n", leaks)
		code = 1
	}
	os.Exit(code)
}
