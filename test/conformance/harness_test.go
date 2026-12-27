//go:build integration

package conformance_test

import (
	"context"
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
)

// TestConformance_Harness_health proves the harness boots a real server
// against PostgreSQL and the Connect health contract answers over JSON
// (M0.7 sample row; parity rows proper land with their milestones).
func TestConformance_Harness_health(t *testing.T) {
	t.Parallel()
	// Shared-container exception (section 15): one compose Postgres via
	// env, so no t.Parallel.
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
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	server, err := bootstrap.NewServer(ctx, &cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := server.Close(); err != nil {
			t.Errorf("close server: %v", err)
		}
	}()
	// The verifier is live (M1.4): mint a real key for the header.
	now := time.Now() // unique-suffix timestamp only; stamps come from DB (DECISIONS section 62)
	_, plain, err := server.Authentication().Mint(ctx, authentication.MintRequest{
		Name:       "harness-" + now.Format("150405.000000000"),
		Role:       authentication.RoleAdmin,
		Namespaces: []string{authentication.SystemNamespace},
	})
	if err != nil {
		t.Fatalf("mint key: %v", err)
	}
	ts := httptest.NewServer(server.Handler())
	defer ts.Close()
	if !server.Ready() {
		t.Fatal("server not ready after NewServer")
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
	defer resp.Body.Close() //nolint:errcheck // test cleanup
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("health status = %d, want 200; body=%s", resp.StatusCode, body)
	}
}
