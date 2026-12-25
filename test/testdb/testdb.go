// Package testdb owns the integration-test database lifecycle
// (DECISIONS section 58 A5): compose DSN fast path, otherwise one
// postgres:17-alpine testcontainer per test package.
package testdb

import (
	"context"
	"fmt"
	"os"
	"time"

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
