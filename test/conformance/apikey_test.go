//go:build integration

package conformance_test

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/hambosto/chronos/internal/authentication"
	"github.com/hambosto/chronos/internal/bootstrap"
	"github.com/hambosto/chronos/internal/configuration"
)

// TestConformance_N02_apikeys proves the API-key model: mint/verify,
// role+namespace matrix, revoked rejection, system-role keys (M1.4).
func TestConformance_N02_apikeys(t *testing.T) {
	dsn := os.Getenv("CHRONOS_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("CHRONOS_TEST_DATABASE_URL not set")
	}
	cfg, err := configuration.Load(configuration.Options{Overrides: map[string]any{
		"persistence.dsn": dsn,
		"server.addr":     ":0",
		"logging.level":   "error",
	}})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	server, err := bootstrap.NewServer(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	auth := server.Authentication()
	if auth == nil {
		t.Fatal("server has no authentication service")
	}
	now := time.Now() // test seed timestamp (DECISIONS section 60)
	suffix := now.Format("150405.000000")

	readerKey, readerPlain, err := auth.Mint(ctx, now, "reader-"+suffix, authentication.RoleReader, []string{"team-a"})
	if err != nil {
		t.Fatalf("mint reader: %v", err)
	}
	verified, err := auth.Verify(ctx, now, readerPlain)
	if err != nil {
		t.Fatalf("verify reader: %v", err)
	}
	if verified.Name != readerKey.Name || verified.Role != authentication.RoleReader {
		t.Errorf("verified = %+v", verified)
	}
	// Role/namespace matrix.
	if !verified.Allows("team-a", authentication.RoleReader) {
		t.Error("reader must allow reader in team-a")
	}
	if verified.Allows("team-a", authentication.RoleWriter) {
		t.Error("reader must not allow writer")
	}
	if verified.Allows("team-b", authentication.RoleReader) {
		t.Error("team-a scoped key must not allow team-b")
	}
	// System key allows every namespace.
	_, sysPlain, err := auth.Mint(ctx, now, "sys-"+suffix, authentication.RoleAdmin, []string{authentication.SystemNamespace})
	if err != nil {
		t.Fatalf("mint system: %v", err)
	}
	sysKey, err := auth.Verify(ctx, now, sysPlain)
	if err != nil {
		t.Fatalf("verify system: %v", err)
	}
	if !sysKey.Allows("anything", authentication.RoleAdmin) {
		t.Error("system admin must allow any namespace")
	}
	if !sysKey.HasSystemRole() {
		t.Error("system key must report system role")
	}
	// Revoked keys are rejected.
	if err := auth.Revoke(ctx, now, readerKey.Name); err != nil {
		t.Fatalf("revoke: %v", err)
	}
	if _, err := auth.Verify(ctx, now, readerPlain); err == nil {
		t.Error("revoked key must not verify")
	}
	// Wrong plaintext is rejected.
	if _, err := auth.Verify(ctx, now, "not-a-real-key"); err == nil {
		t.Error("bogus key must not verify")
	}
	// Invalid role is rejected at mint.
	if _, _, err := auth.Mint(ctx, now, "bad-"+suffix, "superuser", nil); err == nil {
		t.Error("invalid role must be rejected")
	}
	// Bootstrap admin key exists on first start (section 8).
	keys, err := auth.List(ctx, now)
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	foundBootstrap := false
	for _, k := range keys {
		if k.Name == "bootstrap-admin" {
			foundBootstrap = true
		}
	}
	if !foundBootstrap {
		t.Error("bootstrap-admin key missing after first start")
	}
}
