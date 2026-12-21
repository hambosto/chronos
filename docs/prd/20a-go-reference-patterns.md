## 18a. Go Reference Patterns

Canonical, complete patterns for section 18. The compiled, lint-clean copies live in `docs/design/sketches/` (promote them into the real packages; change only via a `docs/DECISIONS.md` entry). Snippets here are the same shapes with bodies marked where the product implementation belongs.

### 18a.1 Options struct constructor (client/worker shape)

The snippet shows the load-bearing subset; the canonical client.Options field list is section 9.3 and the compiled shape is the sketch.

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
	ApplicationErrorUnknown ApplicationErrorCategory = iota // zero; constructors map it to Normal
	ApplicationErrorNormal
	ApplicationErrorExpected
)

// ApplicationError is a business failure returned by workflow code.
type ApplicationError struct {
	message       string
	errType       string
	isNonRetryable  bool
	nextRetryDelay time.Duration
	category      ApplicationErrorCategory
}

// NewApplicationError creates an ApplicationError (never a struct literal).
func NewApplicationError(message, errType string, opts ApplicationErrorOptions) *ApplicationError {
	return &ApplicationError{message: message, errType: errType, isNonRetryable: opts.NonRetryable, nextRetryDelay: opts.NextRetryDelay, category: category}
}

// ApplicationErrorOptions carries the optional ApplicationError fields.
type ApplicationErrorOptions struct {
	NonRetryable   bool
	NextRetryDelay time.Duration
	Category       ApplicationErrorCategory
}

func (e *ApplicationError) Error() string        { return e.message }
func (e *ApplicationError) Type() string          { return e.errType }
func (e *ApplicationError) IsNonRetryable() bool    { return e.isNonRetryable }
func (e *ApplicationError) Category() ApplicationErrorCategory { return e.category }
```

### 18a.3 Consumer-defined interfaces, concrete returns

```go
package execution

import (
	"context"
	"uuid"
)

// ExecutionPersistence is the execution slice's narrow view of persistence. It is declared
// here (by the consumer), not by the store package. Implementations
// live in internal/persistence and are wired by internal/bootstrap.
type ExecutionPersistence interface {
	// Apply runs one state-change transaction function with the expected
	// db_version (section 18.7). fn is transaction-pure.
	Apply(ctx context.Context, key ExecutionKey, expectedVersion int64, fn func(*Tx) error) error
}

// ExecutionKey identifies one execution row.
type ExecutionKey struct {
	NamespaceID uuid.UUID
	WorkflowID  string
	RunID       uuid.UUID
}

// Tx is the transaction-scoped write surface handed to fn.
type Tx struct{ /* pool tx, unexported by design */ }
```

### 18a.4 Goroutine ownership: errgroup service lifecycle with graceful shutdown

```go
package bootstrap

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"golang.org/x/sync/errgroup"
)

// Service is one long-lived component (gateway, dispatcher, a background
// loop). Run blocks until ctx is cancelled or a fatal error occurs.
type Service interface {
	Name() string
	Run(ctx context.Context) error
}

// RunAll supervises services under one errgroup. Shutdown order:
// cancel the group context (stops accepting and signals loops), then
// wait for drains inside the grace bound (section 14: 30s default).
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
	done := make(chan error, 1)
	go func() { done <- g.Wait() }()
	timer := time.NewTimer(grace)
	defer timer.Stop()
	select {
	case err := <-done:
		if err != nil {
			return fmt.Errorf("run services: %w", err)
		}
		return nil
	case <-timer.C:
		return fmt.Errorf("run services: drain exceeded %s grace: %w", grace, context.DeadlineExceeded)
	}
}

// connectService adapts the Connect http.Server to the Service lifecycle.
// Cancelling ctx drains via Shutdown under a bounded context, falling
// back to Close after the bound.
type connectService struct {
	srv   *http.Server
	grace time.Duration
}

func (s connectService) Name() string { return "gateway" }

func (s connectService) Run(ctx context.Context) error {
	errCh := make(chan error, 1) // buffered: the goroutine always exits
	go func() { errCh <- s.srv.ListenAndServe() }()
	select {
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), s.grace)
		defer cancel()
		if err := s.srv.Shutdown(shutdownCtx); err != nil {
			return fmt.Errorf("gateway shutdown: %w", errors.Join(err, s.srv.Close()))
		}
		return <-errCh
	case err := <-errCh:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return fmt.Errorf("gateway serve: %w", err)
	}
}

Rules illustrated: the spawning goroutine (errgroup) owns the child; the buffered error channel lets the server goroutine always exit; Connect drains with `http.Server.Shutdown` under the configured grace bound (`Close` on timeout — the same duration `RunAll` enforces, never a second hard-coded one); cleanup uses `WithoutCancel` + a fresh bounded timeout, never the cancelled ctx; every exit path stops the timer/server.

### 18a.5 Deterministic scheduler contract (workflow coroutines)

The SDK scheduler (`sdk/internal/coroutine`) has exactly one dispatcher goroutine. Invariants:

- Each workflow coroutine runs on its own goroutine but is **parked** on its private `resume chan struct{}` (unbuffered) whenever it is not running. Only the dispatcher ever sends on it — that send is the happens-before edge that makes the single-runnable invariant race-free (Memory Model).
- A coroutine yields by sending a `yield{kind}` message on the shared `events` channel and then receiving from its `resume` channel. SDK primitives (futures, channels, selectors, timers, `Sleep`) are the only legal blocking points; workflow code never blocks on a real channel, mutex or `time.Sleep` (enforced by `chronos check`, section 9.5).
- The dispatcher processes events in a fixed order (ready queue FIFO by spawn order; timer wakeups by (deadline, sequence)), so interleaving is deterministic for a given history.
- Panics are recovered in the coroutine wrapper and sent to the dispatcher as `panicked{v}`; the dispatcher converts them to a workflow-task failure. They never escape the goroutine.
- Task teardown (completion, failure, cancellation): the dispatcher aborts every parked coroutine — each primitive's park select includes the task `done` channel, so coroutines unwind to the wrapper, report `done`, and the scheduler joins them with a `WaitGroup` before returning. `WaitGroup.Add(1)` happens before each spawn (never inside the coroutine), with `Done` deferred in the wrapper. The dispatcher's ready slice is owned by the dispatcher goroutine alone: pre-`Run` spawns are confined to setup, and spawns during a task arrive only via the shared `events` channel — never by concurrent direct `Spawn` calls. `goleak` in tests proves zero survivors.
- Cancellation is a scope close broadcast: primitives select on `scope.Done()` while parked, so a cancelled coroutine wakes, runs deferred cleanup (e.g. compensation plans), and yields `done`.

`iter.Seq` coroutines were evaluated and rejected: pull iteration cannot express push-style blocking workflow code (`future.Get()` in the middle of user code) without rewriting user workflows into generator form. Explicit state machines were rejected for the same reason (DECISIONS §12).

### 18a.6 sqlc layout and transactions (no helper)

Layout (normative — authored SQL and generated Go never mix):

```text
internal/persistence/          contracts only: doc.go (layout), history.go (HistoryStore/Tx ports), config.go, errors.go
  sql/                        authored statements (this is where SQL is written)
    executions.sql            -- name: ClaimWorkflowTask :one
    queue_tasks.sql
    timer_tasks.sql
    catalog.sql
  query/                      sqlc-generated Go (package query) — never hand-edited
  migrations/                 golang-migrate SQL (DDL + schema versions)
  repository/                 per-domain repositories + Bundle.Transact (the ONLY tx site)
    repository.go             Bundle + Repositories bundle + bundleTx adapter
    queue/                    task_queue.go + task_queue_claim.go + task_queue_<concern>.go
    history/  execution/  …   one package per domain, created by its implementing task
  pool/                       pool.go + wakeup.go only (no query, no Transact)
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
    schema: "internal/persistence/migrations"
    queries: "internal/persistence/sql"
    gen:
      go:
        package: "queries"
        out: "internal/persistence/query"
        sql_package: "pgx/v5"
        emit_interface: false
        emit_prepared_queries: false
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
package query

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// DBTX is the pgx surface sqlc generates against (sql_package: pgx/v5):
// conditional members appear only when used — CopyFrom with :copyfrom,
// SendBatch with :batch* annotations. DBTX stays confined to this generated package and is never a consumer port (section 18.2).
type DBTX interface {
	Exec(ctx context.Context, sql string, arguments ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// Queries is the sqlc-generated query set.
type Queries struct{ db DBTX }

// New constructs the generated query set over a pool or transaction.
func New(db DBTX) *Queries { return &Queries{db: db} }

// WithTx returns a copy bound to tx (pgx implicit statement cache:
// emit_prepared_queries stays false — never Prepare by hand).
func (q *Queries) WithTx(tx pgx.Tx) *Queries { return &Queries{db: tx} }
```

Call-site transaction (the whole flow — begin, bind, run, commit/rollback):

```go
tx, err := pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.ReadCommitted})
if err != nil {
	return fmt.Errorf("begin tx: %w", err)
}
defer tx.Rollback(context.WithoutCancel(ctx)) //nolint:errcheck // bounded cleanup under the request ctx's values (section 18.3); no-op error after Commit; also covers panic unwinding
qtx := q.WithTx(tx)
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
package execution

import "time"

// TransitionFunc is the pure-core shape (section 18.6): database now()
// arrives as a plain value, there is no Clock parameter.
type TransitionFunc func(now time.Time, s State, cmds []Command) (State, []Event, error)
```

```go
package configuration

import (
	"errors"
	"time"
)

// Config is the one configuration tree. It is loaded once in
// internal/configuration (viper.New(); flags > env > file, section 12),
// wired by internal/bootstrap, and passed to constructors; nothing
// reads globals.
type Config struct {
	Server  ServerConfig
	Persistence PersistenceConfig
	History HistoryConfig
}

type ServerConfig struct {
	Addr                 string // main listener: Connect RPCs + UI/SSE/admin on one mux (section 18.8)
	AdminAddr            string // loopback listener for pprof only; empty disables it (section 13)
	RPCReadHeaderTimeout time.Duration // required positive (section 8)
	RPCIdleTimeout       time.Duration // required positive
	MaxMessageBytes      int           // required positive; Appendix A caps (connecthttp.WithReadMaxBytes)
	MaxStreamBytes       int64         // required positive; outer http.MaxBytesHandler cap
	ShutdownGrace        time.Duration
}

type PersistenceConfig struct {
	DSN               string // from env/file only; never logged
	MaxConns          int32
	MinConns          int32
	MinIdleConns      int32
	MaxConnLifetime   time.Duration
	MaxConnIdleTime   time.Duration
	PingTimeout       time.Duration
}

type HistoryConfig struct {
	MaxPageSize int
}

// Validate is pure: the loader substitutes environment-specific
// values (the dev DSN) before calling it, never the other way round.
func (c Config) Validate() error {
	if c.Server.Addr == "" {
		return errors.New("config: server addr is required")
	}
	if c.Server.RPCReadHeaderTimeout <= 0 || c.Server.RPCIdleTimeout <= 0 || c.Server.MaxMessageBytes <= 0 {
		return errors.New("config: server rpc timeouts/message limit must be positive (section 8)")
	}
	if c.Server.MaxStreamBytes <= 0 {
		return errors.New("config: server max stream bytes must be positive (section 8)")
	}
	poolInvalid := c.Persistence.MaxConns <= 0 ||
		c.Persistence.MinConns < 0 ||
		c.Persistence.MinIdleConns < 0 ||
		c.Persistence.MinIdleConns > c.Persistence.MinConns ||
		c.Persistence.MinConns > c.Persistence.MaxConns
	if poolInvalid {
		return errors.New("config: persistence pool sizes invalid (min idle <= min <= max, max > 0)")
	}
	if c.Persistence.MaxConnLifetime <= 0 || c.Persistence.MaxConnIdleTime <= 0 || c.Persistence.PingTimeout <= 0 {
		return errors.New("config: persistence connection lifetime/idle/ping timeout must be positive (section 18.7)")
	}
	if c.Server.ShutdownGrace <= 0 {
		return errors.New("config: server shutdown grace must be positive (section 14)")
	}
	if c.Persistence.DSN == "" {
		return errors.New("config: persistence dsn is required (secret via env/file only)")
	}
	return nil
}
```

Logging is `zap` with an injected logger (built once in bootstrap via `zap.Config.Build()` — `NewProductionOrDie` only in `main`) and fixed keys:

```go
logger := baseLogger.With(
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
	return ExecuteActivity(ctx, activity, args...).(Future[T])
}

// Future is one in-flight async result, erased in storage and typed
// at Get (the sketch in docs/design/sketches/workflow is canonical).
type Future[T any] struct {
	value any
	err   error
}

// Get blocks (by yielding to the scheduler) until the result is ready.
func (f Future[T]) Get(ctx Context) (T, error) {
	var zero T
	if f.err != nil {
		return zero, f.err
	}
	if f.value == nil {
		return zero, nil
	}
	typed, ok := f.value.(T)
	if !ok {
		return zero, &ApplicationError{message: "activity result type mismatch", errType: "TypeMismatch"}
	}
	return typed, nil
}
```

### 18a.9 Testing pattern (synctest/DB timers + goleak + table-driven)

```go
package execution // internal unit test: backoff is unexported; black-box conformance tests stay external (section 15)

import (
	"testing"
	"time"

	"go.uber.org/goleak"
)

func TestMain(m *testing.M) {
	goleak.VerifyTestMain(m,
		goleak.IgnoreAnyFunction("github.com/jackc/pgx/v5/pgxpool.(*Pool).backgroundHealthCheck"), // exact-function only; VerifyNone is forbidden under t.Parallel
	)
}

func TestBackoff(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		input    time.Duration
		expected time.Duration
	}{
		{name: "one second", input: time.Second, expected: time.Second},
		{name: "two seconds", input: 2 * time.Second, expected: 4 * time.Second},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := backoff(tt.input); got != tt.expected {
				t.Errorf("backoff(%v) = %v; want %v", tt.input, got, tt.expected)
			}
		})
	}
}
```

Helpers call `t.Helper()` first; tests use `synctest` bubbles (pure unit tests) or real DB timers (conformance), never `time.Sleep` and never a fake clock; timing-sensitive suites run without `-race` (section 15).

### 18a.10 Consumer-defined interface with a small test fake

The consumer declares the narrow port; the test supplies a struct fake — never a generated mock of a giant interface (section 18.2).

```go
package execution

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

package execution_test

import (
	"context"
	"slices"
	"testing"

	"chronos/internal/execution"
)

// fakeSource is a hand-written test fake for execution.TaskSource.
type fakeSource struct {
	tasks []execution.Task
	err   error
}

func (f *fakeSource) Claim(ctx context.Context, queue string, limit int) ([]execution.Task, error) {
	if f.err != nil {
		return nil, f.err
	}
	return slices.Clone(f.tasks), nil // never hand out internal storage (section 18.2)
}

func TestClaim(t *testing.T) {
	t.Parallel()
	src := &fakeSource{tasks: []execution.Task{{ID: "t1"}}}
	got, err := src.Claim(t.Context(), "orders", 1)
	if err != nil {
		t.Fatalf("Claim: %v", err)
	}
	if len(got) != 1 || got[0].ID != "t1" {
		t.Errorf("Claim = %+v; want one task t1", got)
	}
}
```

### 18a.11 Connect server + mux setup

One stdlib `http.Server` serves everything: Connect RPCs (h2c via `http.Protocols` for cleartext gRPC clients) mounted on the mux, plus a Gin engine at `/` for the embedded UI, SSE and admin handlers — the Connect-native shape (connectrpc.com/docs/go/deployment) with Gin deleting hand-written JSON boilerplate on the non-RPC surface only. Long-poll and SSE handlers own deadlines via request context. The only second listener is loopback `pprof` (§13).

```go
package gateway

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connecthttp"
	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
)

// NewConnectServer builds the single HTTP server: Connect RPCs, UI, SSE,
// admin and health share one mux on one listener. Interceptors passed to
// connect.NewServer fire in argument order (recovery -> logging/metrics ->
// authn -> authz -> ratelimit), first outermost; generated
// RegisterXxxHandler calls register on the server; grpchealth/v2 registers
// via grpchealth.Register(server, checker) and grpcreflect/v2 (dev only)
// via grpcreflect.Register(server). http.Protocols enables HTTP/1 +
// unencrypted HTTP/2 (h2c) for cleartext gRPC clients; TLS is configured
// by the caller. The loopback pprof listener is a separate small
// http.Server built the same way (section 13).
func NewConnectServer(
	cfg config.ServerConfig,
	interceptors []connect.ServerInterceptor,
	register func(*connect.Server),
	readyHandler,
	rest http.Handler,
) (*http.Server, error) {
	if cfg.RPCReadHeaderTimeout <= 0 || cfg.RPCIdleTimeout <= 0 {
		return nil, errors.New("gateway: RPC server timeouts must be positive")
	}
	if cfg.MaxMessageBytes <= 0 {
		return nil, errors.New("gateway: message size limit must be positive")
	}
	server := connect.NewServer(interceptors...)
	register(server)
	mux := http.NewServeMux()
	connecthttp.Mount(mux, server, connecthttp.WithReadMaxBytes(cfg.MaxMessageBytes))
	mux.Handle("GET /health", http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) }))
	mux.Handle("GET /ready", readyHandler) // readiness probe (DB ping), 503 until ready
	mux.Handle("/", otelhttp.NewMiddleware("chronos.http")(rest)) // Gin engine behind otelhttp; Connect mounts outside it
	protocols := new(http.Protocols)
	protocols.SetHTTP1(true)
	protocols.SetUnencryptedHTTP2(true)
	return &http.Server{
		Addr:              cfg.Addr,
		Handler:           http.MaxBytesHandler(mux, cfg.MaxStreamBytes),
		Protocols:         protocols,
		ReadHeaderTimeout: cfg.RPCReadHeaderTimeout,
		IdleTimeout:       cfg.RPCIdleTimeout,
	}, nil
}

// ShutdownConnect marks health unserving, then drains under a bounded
// context derived from the service context (never the cancelled ctx).
func ShutdownConnect(ctx context.Context, srv *http.Server, checker grpchealth.Checker, grace time.Duration) error {
	checker.SetStatus("", grpchealth.StatusNotServing)
	shutdownCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), grace)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("connect shutdown: %w", errors.Join(err, srv.Close()))
	}
	return nil
}
```

---
