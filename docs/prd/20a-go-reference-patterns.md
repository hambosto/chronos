## 18a. Go Reference Patterns

Canonical, complete patterns for section 18. The compiled, lint-clean copies live in `docs/design/sketches/` (promote them into the real packages; change only via a `docs/DECISIONS.md` entry). Snippets here are the same shapes with bodies marked where the product implementation belongs.

### 18a.1 Options struct constructor (client/worker shape)

```go
package client

import (
	"errors"
	"fmt"
	"go.uber.org/zap"
	"time"
)

// Options configures a Client. The zero value is valid; each field's
// zero semantics are documented at the field.
type Options struct {
	Namespace string
	Logger    *zap.Logger // nil means zap.NewNop()
	RPCTimeout time.Duration // 0 means the default cap (section 9.3)
	// DisableWorkerEnvironmentInfo disables reporting once-per-worker
	// environment info on the first heartbeat.
	DisableWorkerEnvironmentInfo bool
}

// Validate reports the first invalid field combination.
func (o Options) Validate() error {
	if o.RPCTimeout < 0 {
		return errors.New("client: RPCTimeout must not be negative")
	}
	return nil
}

// New constructs a Client. It performs no network I/O (the connection
// is lazy), so it takes no context.Context.
func New(opts Options) (*Client, error) {
	if err := opts.Validate(); err != nil {
		return nil, fmt.Errorf("client options: %w", err)
	}
	logger := opts.Logger
	if logger == nil {
		logger = zap.NewNop()
	}
	return &Client{opts: opts, logger: logger}, nil
}

// Client is a Chronos client. The receiver name is always c.
type Client struct {
	opts   Options
	logger *zap.Logger
}
```

### 18a.2 Errors: sentinel, typed, and mapping at the boundary

```go
package client

import (
	"context"
	"errors"
	"fmt"
)

// ErrWorkflowAlreadyStarted is returned (wrapped) when a start collides
// with a running execution and Options.ErrorWhenAlreadyStarted is set.
var ErrWorkflowAlreadyStarted = errors.New("workflow already started")

// ErrStaleTaskToken rejects completions from a superseded task attempt.
var ErrStaleTaskToken = errors.New("stale task token")

// ServerError carries a wire error detail that has no typed Go form.
// It unwraps to the underlying cause so context.Canceled and
// context.DeadlineExceeded stay detectable with errors.Is.
type ServerError struct {
	Code   string
	Detail string
	err    error
}

func (e *ServerError) Error() string {
	return fmt.Sprintf("server error %s (%s): %v", e.Code, e.Detail, e.err)
}

func (e *ServerError) Unwrap() error { return e.err }

// Is reports true for ErrServer, so callers can branch on the class
// without string matching.
var ErrServer = errors.New("server error")

func (e *ServerError) Is(target error) bool { return target == ErrServer }

// classify is the single wire->Go translation point (section 9.7).
func classify(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
		return err // cancellation is never reclassified
	}
	// detail := wireDetailOf(err) // boundary code reads the typed detail
	// switch detail { case "StaleTaskToken": return fmt.Errorf("%w: %w", ErrStaleTaskToken, err) }
	return &ServerError{Code: "Internal", err: err}
}

var _ = classify
```

Workflow application errors keep fields unexported with accessors:

```go
package workflow

import "time"

// ApplicationErrorCategory classifies an ApplicationError for metrics.
type ApplicationErrorCategory int

const (
	ApplicationErrorNormal ApplicationErrorCategory = iota
	ApplicationErrorExpected
)

// ApplicationError is a business failure returned by workflow code.
type ApplicationError struct {
	message       string
	errType       string
	nonRetryable  bool
	nextRetryDelay time.Duration
	category      ApplicationErrorCategory
}

// NewApplicationError creates an ApplicationError (never a struct literal).
func NewApplicationError(message, errType string, opts ApplicationErrorOptions) *ApplicationError {
	return &ApplicationError{message: message, errType: errType, nonRetryable: opts.NonRetryable, category: opts.Category}
}

// ApplicationErrorOptions carries the optional ApplicationError fields.
type ApplicationErrorOptions struct {
	NonRetryable   bool
	NextRetryDelay time.Duration
	Category       ApplicationErrorCategory
}

func (e *ApplicationError) Error() string        { return e.message }
func (e *ApplicationError) Type() string          { return e.errType }
func (e *ApplicationError) NonRetryable() bool    { return e.nonRetryable }
func (e *ApplicationError) Category() ApplicationErrorCategory { return e.category }
```

### 18a.3 Consumer-defined interfaces, concrete returns

```go
package engine

import "context"

// ExecutionPersistence is engine's narrow view of persistence. It is declared
// here (by the consumer), not by the store package. Implementations
// live in internal/persistence/postgres and are wired by internal/bootstrap.
type ExecutionPersistence interface {
	// Apply runs one state-change transaction function with the expected
	// db_version (section 18.7). fn is transaction-pure.
	Apply(ctx context.Context, key ExecutionKey, expectedVersion int64, fn func(*Tx) error) error
}

// ExecutionKey identifies one execution row.
type ExecutionKey struct {
	NamespaceID string
	WorkflowID  string
	RunID       string
}

// Tx is the transaction-scoped write surface handed to fn.
type Tx struct{ /* pool tx, unexported by design */ }
```

### 18a.4 Goroutine ownership: errgroup service lifecycle with graceful shutdown

```go
package app

import (
	"context"
	"errors"
	"fmt"
	"net"
	"time"

	"github.com/gofiber/fiber/v3"
	"golang.org/x/sync/errgroup"
	"google.golang.org/grpc"
)

// Service is one long-lived component (gateway, dispatcher, a background
// loop). Run blocks until ctx is cancelled or a fatal error occurs.
type Service interface {
	Name() string
	Run(ctx context.Context) error
}

// RunAll supervises services under one errgroup. Shutdown order:
// cancel the group context (stops accepting and signals loops), then
// wait for drains inside a bounded grace context (section 14: 30s).
func RunAll(ctx context.Context, services []Service, grace time.Duration) error {
	g, ctx := errgroup.WithContext(ctx)
	for _, svc := range services {
		g.Go(func() error {
			if err := svc.Run(ctx); err != nil && !errors.Is(err, context.Canceled) {
				return fmt.Errorf("%s: %w", svc.Name(), err)
			}
			return nil
		})
	}
	err := g.Wait()
	if err == nil {
		return nil
	}
	// Drain bound: services were told to stop via ctx cancellation;
	// any service still running past grace is reported, not leaked silently.
	_ = grace
	return fmt.Errorf("run services: %w", err)
}

// grpcService adapts a grpc.Server to the Service lifecycle. Cancelling
// ctx drains via GracefulStop, falling back to Stop after the bound.
type grpcService struct {
	srv *grpc.Server
	lis net.Listener
}

func (s grpcService) Name() string { return "gateway" }

func (s grpcService) Run(ctx context.Context) error {
	errCh := make(chan error, 1) // buffered: the goroutine never blocks on send
	go func() { errCh <- s.srv.Serve(s.lis) }()
	select {
	case <-ctx.Done():
		stopped := make(chan struct{})
		go func() { s.srv.GracefulStop(); close(stopped) }()
		timer := time.NewTimer(30 * time.Second)
		defer timer.Stop()
		select {
		case <-stopped:
		case <-timer.C:
			s.srv.Stop()
		}
		return <-errCh
	case err := <-errCh:
		return fmt.Errorf("gateway serve: %w", err)
	}
}

// fiberService adapts a Fiber app (UI/SSE/admin/JSON) the same way.
type fiberService struct {
	app  *fiber.App
	addr string
}

func (s fiberService) Name() string { return "web" }

func (s fiberService) Run(ctx context.Context) error {
	errCh := make(chan error, 1)
	go func() { errCh <- s.app.Listen(s.addr) }()
	select {
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
		defer cancel()
		if err := s.app.ShutdownWithContext(shutdownCtx); err != nil {
			return fmt.Errorf("web shutdown: %w", err)
		}
		return <-errCh
	case err := <-errCh:
		if err != nil {
			return fmt.Errorf("web serve: %w", err)
		}
		return nil
	}
}
```

Rules illustrated: the spawning goroutine (errgroup) owns the child; the buffered error channel lets the server goroutine always exit; gRPC drains with `GracefulStop` falling back to `Stop` on a timer, Fiber drains with `ShutdownWithContext`; both use `WithoutCancel` + a fresh bounded timeout, never the cancelled ctx; every exit path stops the timer/server.

### 18a.5 Deterministic scheduler contract (workflow coroutines)

The SDK scheduler (`sdk/internal/coroutine`) has exactly one dispatcher goroutine. Invariants:

- Each workflow coroutine runs on its own goroutine but is **parked** on its private `resume chan struct{}` (unbuffered) whenever it is not running. Only the dispatcher ever sends on it — that send is the happens-before edge that makes the single-runnable invariant race-free (Memory Model).
- A coroutine yields by sending a `yield{kind}` message on the shared `events` channel and then receiving from its `resume` channel. SDK primitives (futures, channels, selectors, timers, `Sleep`) are the only legal blocking points; workflow code never blocks on a real channel, mutex or `time.Sleep` (enforced by `chronos check`, section 9.5).
- The dispatcher processes events in a fixed order (ready queue FIFO by spawn order; timer wakeups by (deadline, sequence)), so interleaving is deterministic for a given history.
- Panics are recovered in the coroutine wrapper and sent to the dispatcher as `panicked{v}`; the dispatcher converts them to a workflow-task failure. They never escape the goroutine.
- Task teardown (completion, failure, cancellation): the dispatcher aborts every parked coroutine — each primitive's park select includes the task `done` channel, so coroutines unwind to the wrapper, report `done`, and the scheduler joins them with a `WaitGroup` before returning. `goleak` in tests proves zero survivors.
- Cancellation is a scope close broadcast: primitives select on `scope.Done()` while parked, so a cancelled coroutine wakes, runs deferred cleanup (e.g. compensation plans), and yields `done`.

`iter.Seq` coroutines were evaluated and rejected: pull iteration cannot express push-style blocking workflow code (`future.Get()` in the middle of user code) without rewriting user workflows into generator form. Explicit state machines were rejected for the same reason (DECISIONS §12).

### 18a.6 sqlc layout and transactions (no helper)

Layout (normative — authored SQL and generated Go never mix):

```text
internal/persistence/postgres/
  sql/            authored statements (this is where SQL is written)
    executions.sql        -- name: ClaimWorkflowTask :one  (FOR UPDATE SKIP LOCKED ...)
    queue_tasks.sql
    timer_tasks.sql
    catalog.sql
  queries/        sqlc-generated Go (package queries) — never hand-edited
  migrations/     golang-migrate SQL (DDL + schema versions)
```

Example authored statement (`sql/queue_tasks.sql`):

```sql
-- name: ClaimWorkflowTask :many
SELECT * FROM queue_tasks
WHERE namespace_id = $1 AND queue = $2 AND kind = 'workflow'
  AND visible_at <= now()
ORDER BY priority DESC, vtime, visible_at, id
FOR UPDATE SKIP LOCKED
LIMIT $3;
```

`sqlc.yaml` (normative excerpt — builtin types only, no `pgtype.*` in generated code):

```yaml
version: "2"
sql:
  - engine: "postgresql"
    schema: "internal/persistence/postgres/migrations"
    queries: "internal/persistence/postgres/sql"
    gen:
      go:
        package: "queries"
        out: "internal/persistence/postgres/queries"
        sql_package: "pgx/v5"
        emit_pointers_for_null_types: true
        overrides:
          - db_type: "uuid"
            go_type: "uuid.UUID"
          - db_type: "uuid"
            nullable: true
            go_type:
              import: "uuid"
              type: "UUID"
              pointer: true
          # Integers: pinned widths, no pgtype.Int*, no sql.NullInt*.
          - db_type: "int2"
            go_type: "int16"
          - db_type: "int4"
            go_type: "int32"
          - db_type: "int8"
            go_type: "int64"
          # Time: every date/time column is time.Time (nullable -> *time.Time).
          - db_type: "pg_catalog.timestamptz"
            go_type: "time.Time"
          - db_type: "pg_catalog.timestamp"
            go_type: "time.Time"
          - db_type: "pg_catalog.date"
            go_type: "time.Time"
          # Floats. numeric/decimal/money are forbidden unless overridden here.
          - db_type: "float4"
            go_type: "float32"
          - db_type: "float8"
            go_type: "float64"
```

One `db_type` override covers only nullable *or* non-nullable columns, hence the pair for `uuid` (stdlib `uuid` has no `NullUUID`, so nullable maps to `*uuid.UUID`) — per the sqlc datatypes reference. Numeric and time overrides need no nullable pair: `emit_pointers_for_null_types: true` already maps nullable numeric/time columns to `*int16`/`*int32`/`*int64`/`*float32`/`*float64`/`*time.Time`. The surface below is exactly what sqlc emits with that config. There is no persistence store wrapper, no `ExecTx`, and no retry helper — transactions are inline at the call site:

```go
package queries

import (
	"context"
	"database/sql"
)

// DBTX is the database surface sqlc generates against.
type DBTX interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
	PrepareContext(ctx context.Context, query string) (*sql.Stmt, error)
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// Queries is the sqlc-generated query set.
type Queries struct{ db DBTX }

// New constructs the generated query set over a pool or transaction.
func New(db DBTX) *Queries { return &Queries{db: db} }

// WithTx returns a copy bound to tx.
func (q *Queries) WithTx(tx *sql.Tx) *Queries { return &Queries{db: tx} }
```

Call-site transaction (the whole flow — begin, bind, run, commit/rollback):

```go
tx, err := pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.ReadCommitted})
if err != nil {
	return fmt.Errorf("begin tx: %w", err)
}
defer tx.Rollback(ctx) //nolint:errcheck // no-op error after Commit; also covers panic unwinding
qtx := queries.WithTx(tx)
if err := fn(qtx); err != nil {
	return fmt.Errorf("tx work: %w", err)
}
if err := tx.Commit(ctx); err != nil {
	return fmt.Errorf("commit tx: %w", err)
}
```

### 18a.7 Config and logging (no clock abstraction — section 18.6)

There is no `Clock` type in Chronos: engine transitions take the database timestamp as a plain `time.Time` input (`now` parameter of `TransitionFunc`), background loops use `time.Timer` in the owning package, and tests use `synctest` bubbles or real DB timers. The config/logging shapes follow.

```go
package engine

import "time"

// TransitionFunc is the pure-core shape (section 18.6): database now()
// arrives as a plain value, there is no Clock parameter.
type TransitionFunc func(now time.Time, s State, cmds []Command) (State, []Event, error)
```

```go
package config

import (
	"errors"
	"fmt"
	"os"
	"time"
)

// Config is the one configuration tree. It is built once in
// internal/bootstrap (flags > env > file, section 12) and passed to
// constructors; nothing reads globals.
type Config struct {
	Server  ServerConfig
	Persistence PersistenceConfig
	History HistoryConfig
}

type ServerConfig struct {
	GRPCAddr          string // gRPC listener (section 18.8)
	HTTPAddr          string // Fiber listener (UI/SSE/admin/JSON)
	MaxRecvMsgSize    int    // required positive; Appendix A caps, never library defaults
	MaxSendMsgSize    int    // required positive; Appendix A caps
	MaxConcurrentStreams int // required positive; server stream bound (section 18.8)
	ConnectionTimeout time.Duration // required positive
	ReadTimeout       time.Duration // Fiber; required positive (section 8)
	WriteTimeout      time.Duration // Fiber; required positive
	IdleTimeout       time.Duration // Fiber; required positive
	BodyLimit         int           // Fiber BodyLimit; required positive (Appendix A caps)
	ShutdownGrace     time.Duration
}

type PersistenceConfig struct {
	DSN          string // from env/file only; never logged
	MaxConns     int32
	MinConns     int32
	AcquireTimeout time.Duration
}

type HistoryConfig struct {
	MaxPageSize int
}

func (c Config) Validate() error {
	if c.Server.GRPCAddr == "" {
		return errors.New("config: server.grpcAddr is required")
	}
	if c.Server.MaxRecvMsgSize <= 0 || c.Server.MaxSendMsgSize <= 0 || c.Server.MaxConcurrentStreams <= 0 {
		return errors.New("config: server message sizes/streams must be positive")
	}
	if c.Server.ReadTimeout <= 0 || c.Server.WriteTimeout <= 0 || c.Server.IdleTimeout <= 0 || c.Server.BodyLimit <= 0 {
		return errors.New("config: server fiber timeouts/bodyLimit must be positive (section 8)")
	}
	if c.Persistence.MaxConns <= 0 {
		return fmt.Errorf("config: persistence.maxConns must be positive, got %d", c.Persistence.MaxConns)
	}
	if os.Getenv("CHRONOS_DEV") == "" && c.Persistence.DSN == "" {
		return errors.New("config: persistence DSN is required (secret via env/file only)")
	}
	return nil
}
```

Logging is `zap` with an injected logger and fixed keys:

```go
logger := zap.NewProductionOrDie().With(
	zap.String("component", "dispatcher"),
	zap.String("namespace", namespaceID),
	zap.String("workflow_id", workflowID),
	zap.String("run_id", runID),
)
logger.Info("task claimed", zap.Int64("event_id", eventID), zap.String("task_queue", queue))
```

Never log payload bytes, credentials, `auth_context` values, or full DSNs.

### 18a.8 Generic typed facade over the dynamic core (SDK)

```go
package workflow

// ExecuteActivityAs is the typed facade over ExecuteActivity. The
// registry/replay core stays name-based (any); this wrapper only adds
// compile-time argument/result checking at the call site.
func ExecuteActivityAs[T any](ctx Context, activity any, args ...any) Future[T] {
	return Future[T]{future: ExecuteActivity(ctx, activity, args...)}
}

// Future is one in-flight async result.
type Future[T any] struct{ future Future }

// Get blocks (by yielding to the scheduler) until the result is ready.
func (f Future[T]) Get(ctx Context) (T, error) {
	var zero T
	v, err := f.future.Get(ctx)
	if err != nil {
		return zero, err
	}
	if v == nil {
		return zero, nil
	}
	typed, ok := v.(T)
	if !ok {
		return zero, &ApplicationError{message: "activity result type mismatch", errType: "TypeMismatch"}
	}
	return typed, nil
}
```

### 18a.9 Testing pattern (synctest/DB timers + goleak + table-driven)

```go
package engine_test

import (
	"testing"
	"time"

	"go.uber.org/goleak"
)

func TestMain(m *testing.M) {
	goleak.VerifyTestMain(m,
		goleak.IgnoreAnyFunction("github.com/jackc/pgx/v5/pgxpool.(*Pool).backgroundHealthCheck"),
	)
}

func TestBackoff(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		in   time.Duration
		want time.Duration
	}{
		{name: "first", in: time.Second, want: time.Second},
		{name: "second", in: 2 * time.Second, want: 4 * time.Second},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := backoff(tt.in); got != tt.want {
				t.Errorf("backoff(%v) = %v; want %v", tt.in, got, tt.want)
			}
		})
	}
}
```

Helpers call `t.Helper()` first; tests use `synctest` bubbles (pure unit tests) or real DB timers (conformance), never `time.Sleep` and never a fake clock; timing-sensitive suites run without `-race` (section 15).

### 18a.10 Consumer-defined interface with a small test fake

The consumer declares the narrow port; the test supplies a struct fake — never a generated mock of a giant interface (section 18.2).

```go
package engine

import "context"

// TaskSource is dispatcher's narrow view of the queue (consumer-defined).
type TaskSource interface {
	Claim(ctx context.Context, queue string, limit int) ([]Task, error)
}

// Task is one claimed unit of work.
type Task struct {
	ID      string
	Payload []byte
}

package engine_test

import (
	"context"
	"testing"

	"chronos/internal/execution"
)

// fakeSource is a hand-written test fake for engine.TaskSource.
type fakeSource struct {
	tasks []engine.Task
	err   error
}

func (f *fakeSource) Claim(ctx context.Context, queue string, limit int) ([]engine.Task, error) {
	if f.err != nil {
		return nil, f.err
	}
	return f.tasks, nil
}

func TestClaim(t *testing.T) {
	t.Parallel()
	src := &fakeSource{tasks: []engine.Task{{ID: "t1"}}}
	got, err := src.Claim(t.Context(), "orders", 1)
	if err != nil {
		t.Fatalf("Claim: %v", err)
	}
	if len(got) != 1 || got[0].ID != "t1" {
		t.Errorf("Claim = %+v; want one task t1", got)
	}
}
```

### 18a.11 HTTP server timeout setup

gRPC and Fiber run on separate listeners (Fiber/fasthttp cannot serve HTTP/2). The gRPC server owns RPCs with chained interceptors; Fiber owns HTTP (UI/SSE/admin/JSON transcoding) with explicit timeouts. Long-poll and SSE handlers derive deadlines from `c.Context()` — never from `fiber.Ctx` itself, which never cancels.

```go
package gateway

import (
	"context"
	"errors"
	"fmt"
	"net"
	"time"

	"github.com/gofiber/fiber/v3"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/keepalive"
)

// NewGRPCServer builds the gRPC server: recovery -> logging/metrics ->
// authn -> authz -> ratelimit -> handler, explicit sizes and keepalive.
func NewGRPCServer(cfg config.ServerConfig, recoverPB, logPB, authPB, limitPB, handlerPB grpc.StreamInterceptor, unaryRecover, unaryLog, unaryAuth, unaryLimit grpc.UnaryInterceptor, register func(*grpc.Server)) (*grpc.Server, net.Listener, error) {
	if cfg.MaxRecvMsgSize <= 0 || cfg.MaxSendMsgSize <= 0 {
		return nil, nil, errors.New("gateway: message sizes must be positive")
	}
	lis, err := net.Listen("tcp", cfg.GRPCAddr)
	if err != nil {
		return nil, nil, fmt.Errorf("listen grpc: %w", err)
	}
	srv := grpc.NewServer(
		grpc.MaxRecvMsgSize(cfg.MaxRecvMsgSize),
		grpc.MaxSendMsgSize(cfg.MaxSendMsgSize),
		grpc.MaxConcurrentStreams(cfg.MaxConcurrentStreams),
		grpc.ConnectionTimeout(cfg.ConnectionTimeout),
		grpc.KeepaliveParams(keepalive.ServerParameters{Time: time.Minute, Timeout: 20 * time.Second}),
		grpc.KeepaliveEnforcementPolicy(keepalive.EnforcementPolicy{MinTime: 5 * time.Minute, PermitWithoutStream: false}), // grpc.io keepalive guide default
		grpc.ChainUnaryInterceptor(unaryRecover, unaryLog, unaryAuth, unaryLimit),
		grpc.ChainStreamInterceptor(recoverPB, logPB, authPB, limitPB),
	)
	register(srv) // generated RegisterXxxServer calls; reflection dev-only.
	return srv, lis, nil
}

// GracefulStop drains in-flight RPCs, falling back to Stop on timeout.
func GracefulStop(srv *grpc.Server, timeout time.Duration) {
	stopped := make(chan struct{})
	go func() { srv.GracefulStop(); close(stopped) }()
	select {
	case <-stopped:
	case <-time.After(timeout):
		srv.Stop()
	}
}

// NewFiberApp builds the HTTP app. gatewayHTTP is the grpc-gateway mux
// adapted to a fiber.Handler (adaptor.HTTPHandler(mux) by the caller);
// gRPC interceptors remain the single auth boundary.
func NewFiberApp(cfg config.ServerConfig, gatewayHTTP fiber.Handler) (*fiber.App, error) {
	if cfg.ReadTimeout <= 0 || cfg.WriteTimeout <= 0 || cfg.IdleTimeout <= 0 {
		return nil, errors.New("gateway: fiber timeouts must be positive")
	}
	app := fiber.New(fiber.Config{
		Immutable:        true,
		ReadTimeout:      cfg.ReadTimeout,
		WriteTimeout:     cfg.WriteTimeout,
		IdleTimeout:      cfg.IdleTimeout,
		BodyLimit:        cfg.BodyLimit,
		DisableStartupMessage: true,
	})
	app.All("/chronos.*", gatewayHTTP) // adapted gateway mux (adaptor)
	app.Get("/health", func(c fiber.Ctx) error { return c.SendStatus(fiber.StatusOK) })
	return app, nil
}

var _ = insecure.NewCredentials // client side: grpc.NewClient(addr, grpc.WithTransportCredentials(...))
var _ = context.Background
```

---
