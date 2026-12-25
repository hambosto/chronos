// Package testdb owns the integration-test database lifecycle
// (DECISIONS section 58 A5): compose DSN fast path, otherwise one
// postgres:17-alpine testcontainer per test package.
package testdb

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/modules/postgres"
	"github.com/testcontainers/testcontainers-go/wait"
)

// Container lifecycle timeouts for the test database.
const (
	ContainerStartTimeout = 2 * time.Minute
	ContainerReadyTimeout = 90 * time.Second
	ContainerStopTimeout  = 30 * time.Second
	ReadyOccurrences      = 2 // postgres readiness log lines before accepting
)

// FreshDatabase creates an empty per-test database on the same
// server as dsn (name: prefix plus a microsecond timestamp) and
// returns its DSN; the database is dropped and the maintenance
// connection closed at test cleanup. For scenarios only provable
// on an EMPTY database (first-start bootstrap seeding, membership
// in an unfiltered capped list page) while the suite otherwise
// shares one database isolated by unique names (see the EnsureDSN
// shortcut).
func FreshDatabase(t *testing.T, dsn, prefix string) string {
	t.Helper()
	name := prefix + "_" + time.Now().Format("150405.000000")
	maintDSN, err := DatabaseURLWithName(dsn, "postgres")
	if err != nil {
		t.Fatal(err)
	}
	maintConn, err := pgx.Connect(t.Context(), maintDSN)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := maintConn.Exec(t.Context(), `CREATE DATABASE "`+name+`"`); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		// t.Context() is already canceled at cleanup; drop on a
		// fresh bounded context.
		dropCtx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		if _, err := maintConn.Exec(dropCtx, `DROP DATABASE "`+name+`" WITH (FORCE)`); err != nil {
			t.Errorf("drop test database: %v", err)
		}
		if err := maintConn.Close(dropCtx); err != nil {
			t.Errorf("close maintenance conn: %v", err)
		}
	})
	freshDSN, err := DatabaseURLWithName(dsn, name)
	if err != nil {
		t.Fatal(err)
	}
	return freshDSN
}

// DatabaseURLWithName rewrites the database path segment of a
// postgres DSN.
func DatabaseURLWithName(dsn, name string) (string, error) {
	parsed, err := url.Parse(dsn)
	if err != nil {
		return "", fmt.Errorf("testdb: parse dsn: %w", err)
	}
	parsed.Path = "/" + name
	return parsed.String(), nil
}

// EnsureDSN makes CHRONOS_TEST_DATABASE_URL usable for integration
// tests (DECISIONS section 58 A5): when the compose fast path is set
// it is kept; otherwise one postgres:17-alpine container is started
// for the package and its DSN exported. Failure is fatal to the test
// binary — integration tests must never silently skip (this harness
// exists because M1.8's green run depended on an env var).
//
// shortcut: template-clone isolation deferred — tests isolate by
// unique namespace/key names instead. Upgrade when parallel
// conformance tests need per-test databases (owner: M2 gate).
func EnsureDSN() func() {
	if os.Getenv("CHRONOS_TEST_DATABASE_URL") != "" {
		return func() {}
	}
	ctx, cancel := context.WithTimeout(context.Background(), ContainerStartTimeout)
	container, err := postgres.Run(ctx, "postgres:17-alpine",
		postgres.WithDatabase("chronos"),
		postgres.WithUsername("chronos"),
		postgres.WithPassword("chronos"),
		testcontainers.WithWaitStrategy(
			wait.ForLog("database system is ready to accept connections").
				WithOccurrence(ReadyOccurrences).
				WithStartupTimeout(ContainerReadyTimeout),
		),
	)
	if err != nil {
		fmt.Fprintln(os.Stderr, "testdb: start postgres container:", err)
		cancel()
		os.Exit(1)
	}
	dsn, err := container.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		fmt.Fprintln(os.Stderr, "testdb: connection string:", err)
		cancel()
		os.Exit(1)
	}
	if err := os.Setenv("CHRONOS_TEST_DATABASE_URL", dsn); err != nil {
		fmt.Fprintln(os.Stderr, "testdb: set env:", err)
		cancel()
		os.Exit(1)
	}
	cancel()
	return func() {
		terminateCtx, terminateCancel := context.WithTimeout(context.Background(), ContainerStopTimeout)
		defer terminateCancel()
		if err := container.Terminate(terminateCtx); err != nil {
			fmt.Fprintln(os.Stderr, "testdb: terminate container:", err)
		}
	}
}
