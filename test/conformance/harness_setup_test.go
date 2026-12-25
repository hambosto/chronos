//go:build integration

package conformance_test

import (
	"cmp"
	"context"
	"os"
	"testing"
	"time"
	"uuid"

	"github.com/hambosto/chronos/internal/administration"
	"github.com/hambosto/chronos/internal/authentication"
	"github.com/hambosto/chronos/internal/bootstrap"
	"github.com/hambosto/chronos/internal/configuration"
)

// Harness is the shared conformance setup (section 15): one
// loaded config, one server, one registered namespace, one
// admin-scoped bearer key. Tests call Harness methods instead of
// copy-pasting the bootstrap sequence per file.
type Harness struct {
	t      *testing.T
	ctx    context.Context
	server *bootstrap.Server
	nsName string
	nsID   uuid.UUID
	plain  string
	suffix string
	addr   string
	dsn    string
}

// NewHarness boots a server against the test database and
// registers a uniquely named namespace. addr may be empty (the
// server's configured listener is unused by in-process tests).
func NewHarness(t *testing.T, addr string) *Harness {
	return NewHarnessWithTimeout(t, addr, 120*time.Second)
}

// NewHarnessWithTimeout is NewHarness with a custom context
// bound (the no-race latency gate outlives the 120s default).
func NewHarnessWithTimeout(t *testing.T, addr string, timeout time.Duration) *Harness {
	t.Helper()
	dsn := os.Getenv("CHRONOS_TEST_DATABASE_URL")
	if dsn == "" {
		t.Fatal("CHRONOS_TEST_DATABASE_URL not set (testdb harness bug)")
	}
	addr = cmp.Or(addr, ":0")
	cfg, err := configuration.Load(configuration.Options{Overrides: map[string]any{
		"persistence.dsn": dsn,
		"server.addr":     addr,
		"logging.level":   "error",
	}})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	t.Cleanup(cancel)
	server, err := bootstrap.NewServer(ctx, &cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := server.Close(); err != nil {
			t.Errorf("close server: %v", err)
		}
	})
	suffix := time.Now().Format("150405.000000")
	nsName := "conf-ns-" + suffix
	nsID, err := server.Administration().RegisterNamespace(ctx, administration.RegisterRequest{
		Name:             nsName,
		RetentionSeconds: 259200,
	})
	if err != nil {
		t.Fatalf("register namespace: %v", err)
	}
	_, plaintext, err := server.Authentication().Mint(ctx, authentication.MintRequest{
		Name:       "conf-" + suffix,
		Role:       authentication.RoleAdmin,
		Namespaces: []string{nsName},
	})
	if err != nil {
		t.Fatalf("mint api key: %v", err)
	}
	return &Harness{
		t:      t,
		ctx:    ctx,
		server: server,
		nsName: nsName,
		nsID:   nsID,
		plain:  plaintext,
		suffix: suffix,
		addr:   addr,
		dsn:    dsn,
	}
}

// Context returns the harness context (120s bound).
func (h *Harness) Context() context.Context { return h.ctx }

// Server returns the composed server.
func (h *Harness) Server() *bootstrap.Server { return h.server }

// NamespaceID returns the registered namespace ID.
func (h *Harness) NamespaceID() uuid.UUID { return h.nsID }

// Namespace returns the registered namespace name.
func (h *Harness) Namespace() string { return h.nsName }

// DSN returns the test database DSN (raw-seed tests only).
func (h *Harness) DSN() string { return h.dsn }

// Plaintext returns the admin-scoped bearer plaintext.
func (h *Harness) Plaintext() string { return h.plain }

// Suffix returns the unique per-run suffix.
func (h *Harness) Suffix() string { return h.suffix }
