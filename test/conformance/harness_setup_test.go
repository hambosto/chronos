//go:build integration

package conformance_test

import (
	"cmp"
	"context"
	"net"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/hambosto/chronos/internal/administration"
	"github.com/hambosto/chronos/internal/authentication"
	"github.com/hambosto/chronos/internal/bootstrap"
	"github.com/hambosto/chronos/internal/configuration"
	"github.com/hambosto/chronos/sdk/client"
	"github.com/hambosto/chronos/test/testawait"
	"github.com/hambosto/chronos/test/testctx"
	"github.com/hambosto/chronos/test/testdb"
)

// Harness is the shared conformance setup (section 15): one
// loaded config, one server, one registered namespace, one
// admin-scoped bearer key. Tests call Harness methods instead of
// copy-pasting the bootstrap sequence per file.
type Harness struct {
	t      *testing.T
	ctx    context.Context
	server *bootstrap.Server
	client *client.Client
	nsName string
	nsID   uuid.UUID
	plain  string
	suffix string
	addr   string
	dsn    string
	taskQ  string
}

// NewHarness boots a server against a per-test template clone
// (section 15 item 8) and registers a uniquely named namespace.
// addr may be empty (the server's configured listener is unused
// by in-process tests). Tests calling NewHarness must call
// t.Parallel() first (upstream parallel-suite discipline): the
// clone, namespace, and listener are all per-test.
func NewHarness(t *testing.T, addr string) *Harness {
	return NewHarnessWithTimeout(t, addr, 0)
}

// NewHarnessWithTimeout is NewHarness with a custom context
// bound (the no-race latency gate outlives the default). Zero
// uses the testctx default (90s, capped at 2 minutes).
func NewHarnessWithTimeout(t *testing.T, addr string, timeout time.Duration) *Harness {
	t.Helper()
	dsn := testdb.TestDatabase(t)
	addr = cmp.Or(addr, ":0")
	cfg, err := configuration.Load(configuration.Options{Overrides: map[string]any{
		"persistence.dsn":       dsn,
		"persistence.max_conns": int32(4),
		"persistence.min_conns": int32(1),
		"server.addr":           addr,
		"logging.level":         "error",
	}})
	if err != nil {
		t.Fatal(err)
	}
	var ctx context.Context
	if timeout > 0 {
		ctx = testctx.For(t, testctx.WithTimeout(timeout))
	} else {
		ctx = testctx.For(t)
	}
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
	nsName := "conf-" + SanitizeSuffix(t.Name()) + "-" + suffix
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
	h := &Harness{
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
	if addr != ":0" && addr != "" {
		h.client = h.BuildClient(t, addr, nsName, plaintext)
	}
	return h
}

// buildClient constructs the per-test SDK client (lazy: no I/O
// until first RPC).
func (h *Harness) BuildClient(t *testing.T, addr, nsName, plain string) *client.Client {
	t.Helper()
	cl, err := client.New(client.Options{
		Host:      addr,
		Namespace: nsName,
		APIKey:    plain,
		Identity:  "conf-" + SanitizeSuffix(t.Name()),
	})
	if err != nil {
		t.Fatalf("client New: %v", err)
	}
	t.Cleanup(func() { _ = cl.Close() })
	return cl
}

// Client returns the per-test SDK client (nil for in-process-only
// harnesses built with addr ":0").
func (h *Harness) Client() *client.Client { return h.client }

// TaskQueue returns a per-test unique task-queue name.
func (h *Harness) TaskQueue() string {
	if h.taskQ == "" {
		h.taskQ = "tq-" + SanitizeSuffix(h.t.Name())
	}
	return h.taskQ
}

// Await polls fn until it passes or the default timeout expires
// (testawait.Require). Use instead of fixed sleeps and one-shot
// blocking Gets.
func (h *Harness) Await(fn func(*testawait.T)) {
	h.t.Helper()
	testawait.Require(h.ctx, h.t, fn, 60*time.Second, 100*time.Millisecond)
}

// AwaitHistoryStatus polls describe until status matches want
// (or fails the test on timeout).
func (h *Harness) AwaitHistoryStatus(id, want string) string {
	h.t.Helper()
	var got string
	testawait.Require(h.ctx, h.t, func(at *testawait.T) {
		cl := h.client
		if cl == nil {
			at.Fatalf("AwaitHistoryStatus: no client (harness addr :0)")
			return
		}
		desc, err := cl.DescribeWorkflow(at.Context(), id)
		if err != nil {
			at.Fatalf("describe %s: %v", id, err)
			return
		}
		got = desc.Status
		if got != want {
			at.Fatalf("status = %q, want %q", got, want)
		}
	}, 60*time.Second, 100*time.Millisecond)
	return got
}

// Describe polls until describe succeeds, returning the result.
func (h *Harness) Describe(id string) client.WorkflowExecutionDescription {
	h.t.Helper()
	var desc client.WorkflowExecutionDescription
	testawait.Require(h.ctx, h.t, func(at *testawait.T) {
		var err error
		desc, err = h.client.DescribeWorkflow(at.Context(), id)
		if err != nil {
			at.Fatalf("describe %s: %v", id, err)
		}
	}, 60*time.Second, 100*time.Millisecond)
	return desc
}

// History polls until history is non-empty.
func (h *Harness) History(id string) []client.HistoryEvent {
	h.t.Helper()
	var events []client.HistoryEvent
	testawait.Require(h.ctx, h.t, func(at *testawait.T) {
		var err error
		events, err = h.client.GetHistory(at.Context(), id)
		if err != nil {
			at.Fatalf("history %s: %v", id, err)
			return
		}
		if len(events) == 0 {
			at.Fatalf("history %s: empty", id)
		}
	}, 60*time.Second, 100*time.Millisecond)
	return events
}

// SanitizeSuffix maps a test name to a DNS/identifier-safe suffix.

func SanitizeSuffix(s string) string {
	s = strings.ToLower(strings.ReplaceAll(s, "/", "-"))
	var b strings.Builder
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9', r == '-':
			b.WriteRune(r)
		default:
			b.WriteRune('-')
		}
	}
	out := strings.Trim(b.String(), "-")
	if len(out) > 40 {
		out = out[:40]
	}
	if out == "" {
		out = "test"
	}
	return out
}

// WaitListening polls addr until the server accepts a TCP
// connection (replaces dial-probe sleep loops).
func (h *Harness) WaitListening(addr string) {
	h.t.Helper()
	testawait.Require(h.ctx, h.t, func(at *testawait.T) {
		conn, err := DialTCP(at.Context(), addr)
		if err != nil {
			at.Fatalf("dial %s: %v", addr, err)
			return
		}
		if err := conn.Close(); err != nil {
			at.Fatalf("close probe: %v", err)
		}
	}, 30*time.Second, 100*time.Millisecond)
}

// WaitTCP is WaitListening without the receiver (restart tests
// probe a raw address before a client exists).
func WaitTCP(t *testing.T, ctx context.Context, addr string) {
	t.Helper()
	testawait.Require(ctx, t, func(at *testawait.T) {
		conn, err := DialTCP(at.Context(), addr)
		if err != nil {
			at.Fatalf("dial %s: %v", addr, err)
			return
		}
		if err := conn.Close(); err != nil {
			at.Fatalf("close probe: %v", err)
		}
	}, 30*time.Second, 100*time.Millisecond)
}

// DialTCP dials addr with the await attempt context.
func DialTCP(ctx context.Context, addr string) (net.Conn, error) {
	var d net.Dialer
	return d.DialContext(ctx, "tcp", addr)
}

// Context returns the harness context (bounded by testctx).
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
