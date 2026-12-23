package bootstrap_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/hambosto/chronos/internal/authentication"
	"github.com/hambosto/chronos/internal/bootstrap"
	"github.com/hambosto/chronos/internal/configuration"
	"github.com/hambosto/chronos/test/testdb"
	"go.uber.org/goleak"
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

func TestRunValidation(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	if err := bootstrap.Run(ctx, nil, 0); !errors.Is(err, bootstrap.ErrGraceMustBePositive) {
		t.Errorf("zero grace err = %v, want ErrGraceMustBePositive", err)
	}
	if err := bootstrap.Run(ctx, []bootstrap.Service{nil}, 30*time.Second); !errors.Is(err, bootstrap.ErrNilService) {
		t.Errorf("nil service err = %v, want ErrNilService", err)
	}
	// Empty/nil service list returns nil immediately, even on cancelled ctx.
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if err := bootstrap.Run(cancelled, nil, 30*time.Second); err != nil {
		t.Errorf("empty list on cancelled ctx err = %v, want nil", err)
	}
}

func TestRunServiceLifecycle(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	// One-line service fakes inline: no private named struct types
	// (section 18.2): the run function literal is passed directly to
	// the exported Service port via an anonymous struct literal is
	// also banned (private struct ban covers anonymous? No — anonymous
	// struct{...} literals are allowed; named private types are not.)
	if err := bootstrap.Run(ctx, []bootstrap.Service{GoodService{}}, 30*time.Second); err != nil {
		t.Errorf("Run err = %v, want nil", err)
	}
	var nilCtx context.Context
	if err := bootstrap.Run(nilCtx, []bootstrap.Service{GoodService{}}, 30*time.Second); !errors.Is(err, bootstrap.ErrNilContext) {
		t.Errorf("nil ctx err = %v, want ErrNilContext", err)
	}
}

func TestNewServerInvalidConfig(t *testing.T) {
	t.Parallel()
	cfg, err := configuration.Load(configuration.Options{Overrides: map[string]any{
		"persistence.dsn": "postgres://chronos:chronos@localhost:5432/chronos?sslmode=disable",
	}})
	if err != nil {
		t.Fatal(err)
	}
	cfg.Server.Addr = ""
	if _, err := bootstrap.NewServer(context.Background(), cfg); !errors.Is(err, bootstrap.ErrConfigInvalid) {
		t.Errorf("err = %v, want ErrConfigInvalid", err)
	}
}

func TestNewServerInvalidRole(t *testing.T) {
	t.Parallel()
	cfg, err := configuration.Load(configuration.Options{Overrides: map[string]any{
		"persistence.dsn": "postgres://chronos:chronos@localhost:5432/chronos?sslmode=disable",
	}})
	if err != nil {
		t.Fatal(err)
	}
	cfg.Server.Services = []string{"bogus"}
	// Configuration validation rejects the unknown role first; the
	// constructor role check is defense-in-depth behind it.
	if _, err := bootstrap.NewServer(context.Background(), cfg); !errors.Is(err, bootstrap.ErrConfigInvalid) {
		t.Errorf("err = %v, want ErrConfigInvalid", err)
	}
}

func TestNewServerUnreachableDB(t *testing.T) {
	t.Parallel()
	cfg, err := configuration.Load(configuration.Options{Overrides: map[string]any{
		"persistence.dsn": "postgres://chronos:chronos@localhost:5432/chronos?sslmode=disable",
	}})
	if err != nil {
		t.Fatal(err)
	}
	cfg.Persistence.DSN = "postgres://chronos:chronos@127.0.0.1:1/chronos?sslmode=disable"
	cfg.Persistence.PingTimeout = 2 * time.Second
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_, err = bootstrap.NewServer(ctx, cfg)
	if !errors.Is(err, bootstrap.ErrDatabaseUnavailable) {
		t.Errorf("err = %v, want ErrDatabaseUnavailable", err)
	}
	if err != nil && strings.Contains(err.Error(), "chronos:chronos@") {
		t.Errorf("error must not contain DSN credentials: %v", err)
	}
}

func TestServerHandlerWithPool(t *testing.T) {
	// DB-backed: shared compose Postgres via env, so no t.Parallel
	// (section 15 shared-container exception).
	dsn := os.Getenv("CHRONOS_TEST_DATABASE_URL")
	if dsn == "" {
		t.Fatal("CHRONOS_TEST_DATABASE_URL not set (testdb harness bug)")
	}
	cfg, err := configuration.Load(configuration.Options{Overrides: map[string]any{
		"persistence.dsn": dsn,
		"server.addr":     ":0",
		"logging.level":   "error",
	}})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	server, err := bootstrap.NewServer(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	// The verifier is live (M1.4): mint a real key for the header.
	now := time.Now() // unique-suffix timestamp only; stamps come from DB (DECISIONS section 62)
	_, plain, err := server.Authentication().Mint(ctx, authentication.MintRequest{
		Name: "bootstrap-" + now.Format("150405.000000000"),
		Role: authentication.RoleAdmin, Namespaces: []string{authentication.SystemNamespace},
	})
	if err != nil {
		t.Fatalf("mint key: %v", err)
	}
	ts := httptest.NewServer(server.Handler())
	defer ts.Close()
	for _, path := range []string{"/health", "/ready"} {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, ts.URL+path, nil)
		if err != nil {
			t.Fatal(err)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		if resp.StatusCode != http.StatusOK {
			t.Errorf("%s status = %d, want 200", path, resp.StatusCode)
		}
		if _, err := io.Copy(io.Discard, resp.Body); err != nil {
			t.Fatal(err)
		}
		if err := resp.Body.Close(); err != nil {
			t.Fatal(err)
		}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, ts.URL+"/chronos.HealthService/Check", strings.NewReader(`{"service":""}`))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+plain)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Errorf("connect health status = %d, want 200", resp.StatusCode)
	}
	if _, err := io.Copy(io.Discard, resp.Body); err != nil {
		t.Fatal(err)
	}
	if err := resp.Body.Close(); err != nil {
		t.Fatal(err)
	}
	if !server.Ready() {
		t.Error("server must report ready after successful NewServer")
	}
	// Run with a cancellable ctx exercises the drain path.
	runCtx, runCancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- server.Run(runCtx) }()
	runCancel()
	select {
	case err := <-done:
		if err != nil {
			t.Errorf("Run err = %v, want nil", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("Run did not return after cancel")
	}
}

// GoodService is the exported test fake for the bootstrap Service port.
type GoodService struct{}

// Name returns the service name.
func (GoodService) Name() string { return "good" }

// Run returns immediately.
func (GoodService) Run(context.Context) error { return nil }
