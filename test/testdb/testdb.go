// Package testdb owns the integration-test database lifecycle
// (DECISIONS section 58 A5, section 15 item 8): one postgres:17
// server per test package, migrated once into a template database,
// then cloned per test with CREATE DATABASE ... TEMPLATE so every
// test runs against an isolated, already-migrated database.
package testdb

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/modules/postgres"
	"github.com/testcontainers/testcontainers-go/wait"

	"github.com/hambosto/chronos/internal/persistence/pool"
)

// Container lifecycle timeouts for the test database.
const (
	ContainerStartTimeout = 2 * time.Minute
	ContainerReadyTimeout = 90 * time.Second
	ContainerStopTimeout  = 30 * time.Second
	ReadyOccurrences      = 2 // postgres readiness log lines before accepting

	// TemplateDBName is the migrated template every per-test clone
	// is copied from (section 15 item 8).
	TemplateDBName = "chronos_template"
	// maintenanceDBName is the always-present admin database.
	maintenanceDBName = "postgres"
)

// ErrNoTestDSN reports a missing CHRONOS_TEST_DATABASE_URL.
var ErrNoTestDSN = errors.New("testdb: CHRONOS_TEST_DATABASE_URL not set")

// Template build bounds (mnd-exempt named constants).
const (
	TemplateBuildTimeout = 2 * time.Minute
	TemplatePoolMaxConns = 2
	TemplatePoolMinConns = 1
	DefaultPoolIdle      = 30 * time.Minute
	maxDBNameLen         = 63
	TemplatePingTimeout  = 5 * time.Second
)

// templateOnce guarantees the migrated template is built at most
// once per process; package TestMain calls EnsureDSN first, and
// per-test acquisition just clones.
var templateOnce sync.Once //nolint:gochecknoglobals // one template build per test binary

// templateErr records the template build failure (if any) shared
// by every later clone attempt in this process.
var templateErr error //nolint:gochecknoglobals // shared template outcome (see templateOnce)

// EnsureDSN makes CHRONOS_TEST_DATABASE_URL usable for integration
// tests (DECISIONS section 58 A5): a compose or CI service DSN is
// kept; otherwise one postgres:17-alpine container is started for
// the package and its DSN exported. It then builds the migrated
// template database (once per process) that TestDatabase clones
// from. Failure is fatal to the test binary — integration tests
// must never silently skip (this harness exists because M1.8's
// green run depended on an env var).
func EnsureDSN() func() {
	var container *postgres.PostgresContainer
	if os.Getenv("CHRONOS_TEST_DATABASE_URL") == "" {
		started, err := StartContainer()
		if err != nil {
			fmt.Fprintln(os.Stderr, "testdb:", err)
			os.Exit(1)
		}
		container = started
	}
	BuildTemplate()
	return func() {
		DropTemplate()
		if container != nil {
			TerminateContainer(container)
		}
	}
}

// StartContainer boots the per-package postgres:17-alpine
// testcontainer and exports its DSN.
func StartContainer() (*postgres.PostgresContainer, error) {
	ctx, cancel := context.WithTimeout(context.Background(), ContainerStartTimeout)
	defer cancel()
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
		return nil, fmt.Errorf("start postgres container: %w", err)
	}
	dsn, err := container.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		return nil, fmt.Errorf("connection string: %w", err)
	}
	if err := os.Setenv("CHRONOS_TEST_DATABASE_URL", dsn); err != nil {
		return nil, fmt.Errorf("set env: %w", err)
	}
	return container, nil
}

// TerminateContainer stops the testcontainer started by
// StartContainer.
func TerminateContainer(container *postgres.PostgresContainer) {
	ctx, cancel := context.WithTimeout(context.Background(), ContainerStopTimeout)
	defer cancel()
	if err := container.Terminate(ctx); err != nil {
		fmt.Fprintln(os.Stderr, "testdb: terminate container:", err)
	}
}

// BuildTemplate migrates an empty TemplateDBName database once per
// process. Idempotent: a pre-existing template (warm local server)
// is reused as-is because Migrate is a no-op at the latest version.
func BuildTemplate() {
	templateOnce.Do(BuildTemplateOnce)
}

// BuildTemplateOnce runs the template migration inside the once.
func BuildTemplateOnce() {
	ctx, cancel := context.WithTimeout(context.Background(), TemplateBuildTimeout)
	defer cancel()
	dsn := os.Getenv("CHRONOS_TEST_DATABASE_URL")
	if dsn == "" {
		templateErr = ErrNoTestDSN
		return
	}
	maintConn, err := ConnectMaintenance(ctx, dsn)
	if err != nil {
		templateErr = err
		return
	}
	defer CloseMaintenance(ctx, maintConn)
	templateErr = EnsureTemplate(ctx, maintConn, dsn)
}

// CloseMaintenance closes a maintenance connection, reporting
// failures on stderr (teardown paths have no *testing.T).
func CloseMaintenance(ctx context.Context, conn *pgx.Conn) {
	if err := conn.Close(ctx); err != nil {
		fmt.Fprintln(os.Stderr, "testdb: close maintenance:", err)
	}
}

// EnsureTemplate creates (if absent) and migrates TemplateDBName.
// Package test binaries run concurrently against one server, so
// creation races are expected: a duplicate-key error means a
// sibling binary won the race and the template now exists.
func EnsureTemplate(ctx context.Context, maint *pgx.Conn, dsn string) error {
	var exists bool
	err := maint.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM pg_database WHERE datname = $1)`, TemplateDBName).Scan(&exists)
	if err != nil {
		return fmt.Errorf("testdb: probe template: %w", err)
	}
	if !exists {
		if _, err := maint.Exec(ctx, `CREATE DATABASE "`+TemplateDBName+`"`); err != nil {
			if !strings.Contains(err.Error(), "duplicate key") && !strings.Contains(err.Error(), "already exists") {
				return fmt.Errorf("testdb: create template: %w", err)
			}
		}
	}
	templateDSN, err := DatabaseURLWithName(dsn, TemplateDBName)
	if err != nil {
		return err
	}
	if _, _, err := MigrateDSN(ctx, templateDSN); err != nil {
		return fmt.Errorf("testdb: migrate template: %w", err)
	}
	return nil
}

// MigrateDSN applies the embedded migration set to the database
// named by dsn and returns the resulting version. It exists so the
// template build shares the production migration runner.
func MigrateDSN(ctx context.Context, dsn string) (version uint, dirty bool, err error) {
	dbPool, err := pool.Open(ctx, pool.Options{
		DSN:             dsn,
		MaxConns:        TemplatePoolMaxConns,
		MinConns:        TemplatePoolMinConns,
		MaxConnLifetime: time.Hour,
		MaxConnIdleTime: DefaultPoolIdle,
		PingTimeout:     TemplatePingTimeout,
	})
	if err != nil {
		return 0, false, fmt.Errorf("testdb: open template pool: %w", err)
	}
	defer func() { _ = dbPool.Close() }()
	version, dirty, err = dbPool.Migrate(ctx)
	if err != nil {
		return 0, false, fmt.Errorf("testdb: migrate: %w", err)
	}
	return version, dirty, nil
}

// DropTemplate deliberately does NOT drop the shared template:
// sibling test binaries clone from it concurrently, and a
// leftover is harmless (BuildTemplate re-migrates as a no-op and
// clones only read). The template lives for the server's life;
// per-test clones are dropped by DropCloneOnCleanup.
func DropTemplate() {}

// DropDatabase terminates live backends and drops one database,
// reporting failures on stderr (teardown paths have no *testing.T;
// DropDatabaseT is the test-attributed counterpart).
func DropDatabase(ctx context.Context, conn *pgx.Conn, name string) {
	if _, err := conn.Exec(ctx, `SELECT pg_terminate_backend(pid) FROM pg_stat_activity WHERE datname = $1 AND pid <> pg_backend_pid()`, name); err != nil {
		fmt.Fprintf(os.Stderr, "testdb: terminate backends in %s: %v\n", name, err)
	}
	if _, err := conn.Exec(ctx, `DROP DATABASE "`+name+`" WITH (FORCE)`); err != nil {
		fmt.Fprintf(os.Stderr, "testdb: drop %s: %v\n", name, err)
	}
}

// TestDatabase clones the migrated template into a fresh per-test
// database and returns its DSN. The clone is dropped (after
// terminating any lingering backends) at test cleanup. Name is
// derived from the test name plus a microsecond stamp so parallel
// tests never collide (section 15 item 8).
func TestDatabase(t *testing.T) string {
	t.Helper()
	dsn := os.Getenv("CHRONOS_TEST_DATABASE_URL")
	if dsn == "" {
		t.Fatal("CHRONOS_TEST_DATABASE_URL not set (testdb harness bug)")
	}
	if templateErr != nil {
		t.Fatalf("testdb: template build failed: %v", templateErr)
	}
	name := CloneName(t)
	ctx := t.Context()
	maintConn, err := ConnectMaintenance(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := maintConn.Exec(ctx, `CREATE DATABASE "`+name+`" TEMPLATE "`+TemplateDBName+`"`); err != nil {
		CloseMaintenance(ctx, maintConn)
		t.Fatalf("testdb: clone template: %v", err)
	}
	t.Cleanup(DropCloneOnCleanup(t, maintConn, name))
	freshDSN, err := DatabaseURLWithName(dsn, name)
	if err != nil {
		t.Fatal(err)
	}
	return freshDSN
}

// DropCloneOnCleanup returns the t.Cleanup hook that drops one
// per-test clone (t.Context() is already canceled at cleanup, so
// it runs on a fresh bounded context).
func DropCloneOnCleanup(t *testing.T, maintConn *pgx.Conn, name string) func() {
	t.Helper()
	return func() {
		dropCtx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		DropDatabaseT(dropCtx, t, maintConn, name)
		if err := maintConn.Close(dropCtx); err != nil {
			t.Errorf("testdb: close maintenance conn: %v", err)
		}
	}
}

// DropDatabaseT drops one database, failing the owning test on
// error (cleanup-time counterpart of DropDatabase).
func DropDatabaseT(ctx context.Context, t *testing.T, conn *pgx.Conn, name string) {
	t.Helper()
	if _, err := conn.Exec(ctx, `SELECT pg_terminate_backend(pid) FROM pg_stat_activity WHERE datname = $1 AND pid <> pg_backend_pid()`, name); err != nil {
		t.Errorf("testdb: terminate backends in %s: %v", name, err)
	}
	if _, err := conn.Exec(ctx, `DROP DATABASE "`+name+`" WITH (FORCE)`); err != nil {
		t.Errorf("testdb: drop %s: %v", name, err)
	}
}

// FreshDatabase is the legacy empty-database helper kept for the
// scenarios that must prove behavior on a never-migrated database
// (schema version checks). Normal tests use TestDatabase.
func FreshDatabase(t *testing.T, dsn, prefix string) string {
	t.Helper()
	name := prefix + "_" + time.Now().Format("150405.000000")
	maintConn, err := ConnectMaintenance(t.Context(), dsn)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := maintConn.Exec(t.Context(), `CREATE DATABASE "`+name+`"`); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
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

// ConnectMaintenance opens a short-lived admin connection to the
// maintenance database named by dsn's server.
func ConnectMaintenance(ctx context.Context, dsn string) (*pgx.Conn, error) {
	maintDSN, err := DatabaseURLWithName(dsn, maintenanceDBName)
	if err != nil {
		return nil, err
	}
	conn, err := pgx.Connect(ctx, maintDSN)
	if err != nil {
		return nil, fmt.Errorf("testdb: connect maintenance: %w", err)
	}
	return conn, nil
}

// CloneName derives a legal Postgres identifier (max 63 bytes)
// from the sanitized test name plus a uniqueness stamp. Parallel
// tests share the same base name, so the stamp keeps them apart.
func CloneName(t *testing.T) string {
	base := SanitizeDBName(t.Name())
	stamp := time.Now().Format("150405.000000")
	name := "ct_" + base + "_" + stamp
	if len(name) > maxDBNameLen {
		name = name[:maxDBNameLen]
	}
	return name
}

var invalidDBChars = regexp.MustCompile(`[^a-z0-9_]`)

// SanitizeDBName lowercases and maps every illegal identifier byte
// to an underscore (Postgres identifiers are case-folded anyway;
// slash-separated subtest names need it most).
func SanitizeDBName(name string) string {
	name = strings.ToLower(strings.ReplaceAll(name, "/", "_"))
	name = invalidDBChars.ReplaceAllString(name, "_")
	name = strings.Trim(name, "_")
	if name == "" {
		return "test"
	}
	return name
}
