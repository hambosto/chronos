//go:build integration

package conformance_test

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/hambosto/chronos/internal/authentication"
	"github.com/hambosto/chronos/internal/bootstrap"
	"github.com/hambosto/chronos/internal/configuration"
	"github.com/hambosto/chronos/test/testdb"
)

// TestConformance_N02_apikeys proves the API-key model: mint/verify,
// the full role+namespace matrix, revoked/expired rejection,
// system-role keys, and case-insensitive Bearer parsing (M1.4).
func TestConformance_N02_apikeys(t *testing.T) {
	dsn := os.Getenv("CHRONOS_TEST_DATABASE_URL")
	if dsn == "" {
		t.Fatal("CHRONOS_TEST_DATABASE_URL not set (testdb harness bug)")
	}
	// First-start bootstrap seeding (asserted at the end of this
	// test) is only provable on an EMPTY database: the suite shares
	// one DB and isolates by unique names, but the seeded
	// bootstrap-admin key is the oldest row and falls off the
	// newest-first List page (ListKeysLimit) once the suite mints
	// >100 keys. Boot this scenario against a fresh per-test
	// database instead (dropped at cleanup, after server close).
	dsn = testdb.FreshDatabase(t, dsn, "chronos_n02")
	now := time.Now() // unique-suffix timestamp only; stamps come from DB (DECISIONS section 62)
	suffix := now.Format("150405.000000")
	cfg, err := configuration.Load(configuration.Options{Overrides: map[string]any{
		"persistence.dsn": dsn,
		"server.addr":     ":0",
		"logging.level":   "error",
	}})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 60*time.Second)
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
	authenticationService := server.Authentication()
	if authenticationService == nil {
		t.Fatal("server has no authentication service")
	}

	readerKey, readerPlain, err := authenticationService.Mint(ctx, authentication.MintRequest{
		Name:       "reader-" + suffix,
		Role:       authentication.RoleReader,
		Namespaces: []string{"team-a"},
	})
	if err != nil {
		t.Fatalf("mint reader: %v", err)
	}
	verified, err := authenticationService.Verify(ctx, readerPlain)
	if err != nil {
		t.Fatalf("verify reader: %v", err)
	}
	if verified.Name != readerKey.Name || verified.Role != authentication.RoleReader {
		t.Errorf("verified = %+v", verified)
	}
	// Case-insensitive Bearer scheme verifies too.
	if _, err := authenticationService.Verify(ctx, "bearer "+readerPlain); err != nil {
		t.Errorf("lowercase bearer verify: %v", err)
	}
	// Role/namespace matrix (section 7.13 hierarchy).
	matrix := []struct {
		keyRole, wantRole string
		allowed           bool
	}{
		{
			authentication.RoleReader,
			authentication.RoleReader,
			true,
		},
		{
			authentication.RoleReader,
			authentication.RoleWriter,
			false,
		},
		{
			authentication.RoleWriter,
			authentication.RoleReader,
			true,
		},
		{
			authentication.RoleWriter,
			authentication.RoleWriter,
			true,
		},
		{
			authentication.RoleWriter,
			authentication.RoleOperator,
			false,
		},
		{
			authentication.RoleOperator,
			authentication.RoleWriter,
			true,
		},
		{
			authentication.RoleOperator,
			authentication.RoleAdmin,
			false,
		},
		{
			authentication.RoleAdmin,
			authentication.RoleOperator,
			true,
		},
		{
			authentication.RoleAdmin,
			authentication.RoleAdmin,
			true,
		},
		{
			authentication.RoleWorker,
			authentication.RoleWorker,
			true,
		},
		{
			authentication.RoleWorker,
			authentication.RoleReader,
			false,
		},
		{
			authentication.RoleReader,
			authentication.RoleWorker,
			false,
		},
	}
	for _, tc := range matrix {
		key := authentication.Key{
			Role:       tc.keyRole,
			Namespaces: []string{"team-a"},
		}
		if got := key.Allows("team-a", tc.wantRole); got != tc.allowed {
			t.Errorf("%s allows %s = %v, want %v", tc.keyRole, tc.wantRole, got, tc.allowed)
		}
		if key.Allows("team-b", tc.wantRole) {
			t.Errorf("%s scoped to team-a must not allow team-b/%s", tc.keyRole, tc.wantRole)
		}
	}
	if !verified.Allows("team-a", authentication.RoleReader) {
		t.Error("reader must allow reader in team-a")
	}
	if verified.Allows("team-b", authentication.RoleReader) {
		t.Error("team-a scoped key must not allow team-b")
	}
	// System key allows every namespace and reports the system role.
	_, sysPlain, err := authenticationService.Mint(ctx, authentication.MintRequest{
		Name:       "sys-" + suffix,
		Role:       authentication.RoleAdmin,
		Namespaces: []string{authentication.SystemNamespace},
	})
	if err != nil {
		t.Fatalf("mint system: %v", err)
	}
	sysKey, err := authenticationService.Verify(ctx, sysPlain)
	if err != nil {
		t.Fatalf("verify system: %v", err)
	}
	if !sysKey.Allows("anything", authentication.RoleAdmin) {
		t.Error("system admin must allow any namespace")
	}
	if !sysKey.HasSystemRole() {
		t.Error("system key must report system role")
	}
	// Expired keys are rejected: negative TTL mints already-expired.
	_, expiredPlain, err := authenticationService.Mint(ctx, authentication.MintRequest{
		Name:       "expired-" + suffix,
		Role:       authentication.RoleReader,
		Namespaces: []string{"team-a"},
		TTLSeconds: -3600,
	})
	if err != nil {
		t.Fatalf("mint expired: %v", err)
	}
	if _, err := authenticationService.Verify(ctx, expiredPlain); !errors.Is(err, authentication.ErrKeyExpired) {
		t.Errorf("expired err = %v, want ErrKeyExpired", err)
	}
	// Revoked keys are rejected with the revoked sentinel.
	if err := authenticationService.Revoke(ctx, readerKey.Name); err != nil {
		t.Fatalf("revoke: %v", err)
	}
	if _, err := authenticationService.Verify(ctx, readerPlain); !errors.Is(err, authentication.ErrKeyRevoked) {
		t.Errorf("revoked err = %v, want ErrKeyRevoked", err)
	}
	// Wrong plaintext is rejected with the invalid sentinel.
	if _, err := authenticationService.Verify(ctx, "not-a-real-key"); !errors.Is(err, authentication.ErrInvalidKey) {
		t.Errorf("bogus err = %v, want ErrInvalidKey", err)
	}
	// Invalid role is rejected at mint.
	if _, _, err := authenticationService.Mint(ctx, authentication.MintRequest{
		Name: "bad-" + suffix,
		Role: "superuser",
	}); !errors.Is(err, authentication.ErrInvalidRole) {
		t.Errorf("invalid role err = %v, want ErrInvalidRole", err)
	}
	// Minted keys carry the standard shape: an identifiable stem,
	// a public handle, and a 256-bit secret suffix (section 91).
	if !strings.HasPrefix(readerPlain, authentication.KeyPrefix) || !strings.Contains(readerPlain, ".") {
		t.Errorf("minted key = %q, want %s<public-id>.<secret> shape", readerPlain, authentication.KeyPrefix)
	}
	if handle, _, found := strings.Cut(readerPlain, "."); !found || handle != readerKey.Prefix {
		t.Errorf("minted key handle = %q, want stored prefix %q", handle, readerKey.Prefix)
	}
	// Malformed credentials are rejected before any lookup.
	if _, err := authenticationService.Verify(ctx, "chr_missing-dot-secret"); !errors.Is(err, authentication.ErrInvalidKey) {
		t.Errorf("malformed err = %v, want ErrInvalidKey", err)
	}
	// Bootstrap admin key exists on first start (section 8).
	keys, err := authenticationService.List(ctx)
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
