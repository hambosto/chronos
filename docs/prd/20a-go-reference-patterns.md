## 18a. Go Reference Patterns (index)

**Canonical organization** (go.dev/blog/organizing-go-code, go.dev/blog/package-names, Dave Cheney *SOLID Go Design* / package-oriented design, Uber Go Style Guide): a package is one reason to change, named by what it provides in one word; a file is one concern — primary `<type>.go` (type + constructor), splits `<type>_<concern>.go` grouped by receiver and import set; interfaces are declared by the consumer as narrow domain-language ports, adapters implement and translate errors/types at the boundary, dependencies point inward to core slices, and `internal/bootstrap` (the composition root) is the only place that knows concrete types. A tiny single-reason file/package stays whole — splitting it would be ceremony, not SRP.

The canonical code is the compiled, lint-clean, tested sketches in `docs/design/sketches/` (change them only via a `docs/DECISIONS.md` entry; promote them into the real packages). This chapter is their **index**: the rule each pattern enforces plus the canonical sketch file(s) to copy from. It deliberately carries no Go excerpts of sketched patterns — a second hand-synced copy drifts (this chapter's excerpts previously drifted into a dead `classify`, a stale `RunAll`, and a non-compiling snippet). Artifacts with no sketch home stay here: the sqlc layout/`sqlc.yaml`/example SQL (§18a.6) and §18a.11 until the gateway sketch lands (M2). Section numbers §18a.1–§18a.11 are unchanged.

### 18a.1 Options struct constructor (client/worker shape)

Canonical: `client/client_options.go` (`Options`, `Validate`), `client/client.go` (`Client`, `New`, `Close`). The canonical `client.Options` field list is section 9.3.

- Configuration goes in an `Options` struct with per-field zero semantics documented at the field; `Validate()` is pure and reports the first invalid combination.
- `New(opts) (*T, error)` wraps validation failure with `%w`, performs no I/O and takes no `context.Context` when construction is lazy (connections establish on first use); a nil injected logger becomes `zap.NewNop()` inside the constructor, never a global.
- The constructed type is safe for concurrent use where its methods are.

### 18a.2 Errors: sentinel, typed, and mapping at the boundary

Canonical: `client/client.go` (sentinels + `ServerError` at top); `workflow/workflow_activity.go` (application-error family at top).

- Sentinels are package-prefixed lowercase (`errors.New("client: workflow already started")`); typed errors that wrap a cause expose `Unwrap` so `context.Canceled`/`context.DeadlineExceeded` stay detectable with `errors.Is`, and `Is` matching their class sentinel (e.g. `ErrServer`).
- Wire→Go translation is a call-site `switch` on the typed detail where the error is received (section 9.7). There is no `classify` helper: a free function with no production caller is dead code (§22). Cancellation errors are never reclassified; they pass through the unwrap unchanged.
- Workflow application errors keep fields unexported with accessors (`Type`, `IsNonRetryable`, `Category` — question-form boolean names, section 18.1), are built only through the constructor (never a struct literal outside the package), and the constructor maps the `ApplicationErrorUnknown` zero value to `ApplicationErrorNormal`.

### 18a.3 Consumer-defined interfaces, concrete returns

Canonical: `internal/execution/execution.go` (`ExecutionKey`, `Tx`, `ExecutionPersistence` port), `execution_state.go` (`State`, `Event`, `Command`), `execution_transition.go` (`TransitionFunc`).

- The port is declared by the consuming slice, in domain language, with only the methods that slice calls (§18.2); implementations live in the adapter packages and are wired by `internal/bootstrap`.
- `Tx` is the adapter-supplied, transaction-bound surface: the persistence adapter supplies it bound to the open transaction (§18a.6); the core never imports pgx or any driver type.
- Constructors return concrete types; interfaces are accepted as parameters, never returned (§18.2).

### 18a.4 Goroutine ownership: errgroup service lifecycle with graceful shutdown

Canonical: `internal/bootstrap/bootstrap.go` (`Service`, `RunAll` — promoted verbatim as `Run(ctx, services, grace)` per §17.1; `RunAll` is the only supervisor shape, never a second blocking `Run`). The `connectService` adapter shape below has no sketch yet (lands with the gateway, M2); its rules are normative pattern text.

- The spawning goroutine owns the child: one `errgroup` under a cancelable run context in `Run` (sketch `RunAll`); `context.Canceled` from a stopping service is filtered, other errors are name-wrapped.
- `grace` must be positive (validated); expiry cancels the run context (telling every service to stop) and returns a `context.DeadlineExceeded`-wrapping error for `main` to exit on — pools are never closed under still-running services. The join runs in a goroutine feeding a buffered channel so the owner always reaps it; every timer stops on every exit path.
- `connectService` adapts `http.Server` to the same lifecycle: the serve goroutine writes to a buffered error channel (it always exits), cancellation drains via `Shutdown` under `context.WithoutCancel` + the same configured grace bound (never a second hard-coded duration) with `Close` as fallback joined via `errors.Join`, and `http.ErrServerClosed` maps to nil. Cleanup never uses the cancelled context.

### 18a.5 Deterministic scheduler contract (workflow coroutines)

Canonical: `internal/coroutine/coroutine.go` (contract + invariants in its package comment — `doc.go` is banned, DECISIONS §67). Product home: `sdk/internal/coroutine` (section 9.2/9.5).

- Exactly one dispatcher goroutine; each workflow coroutine parks on its private unbuffered `resume` channel whenever not running, and the dispatcher's send is the happens-before edge that makes the single-runnable invariant race-free.
- A coroutine yields by sending `yield{kind}` on the shared `events` channel, then receiving from its `resume` channel. SDK primitives (futures, channels, selectors, timers, `Sleep`) are the only legal blocking points; blocking on a real channel, mutex or `time.Sleep` in workflow code is rejected by `chronos check` (§9.5).
- Fixed processing order (ready queue FIFO by spawn order; timer wakeups by (deadline, sequence)) makes interleaving deterministic for a given history. Panics are recovered in the coroutine wrapper, sent to the dispatcher as `panicked{v}`, and converted to a workflow-task failure — they never escape the goroutine.
- Teardown aborts every parked coroutine (each primitive's park select includes the task `done` channel), joins them with a `WaitGroup` (`Add(1)` before spawn, `Done` deferred in the wrapper) before returning; the ready slice is owned by the dispatcher alone (pre-`Run` spawns are setup-confined, in-task spawns arrive via `events`). `goleak` in tests proves zero survivors. Cancellation is a scope-close broadcast via `scope.Done()`.

`iter.Seq` coroutines were evaluated and rejected: pull iteration cannot express push-style blocking workflow code (`future.Get()` mid-expression) without rewriting user workflows into generator form. Explicit state machines were rejected for the same reason (DECISIONS §12).

### 18a.6 sqlc layout and transactions (no helper)

Layout (normative — authored SQL and generated Go never mix):

```text
internal/persistence/          contracts only: persistence.go (package doc + ErrNoRows/ErrNilContext/ErrVersionConflict sentinels at top), claim.go (queue claim vocabulary)
  sql/                        authored statements (this is where SQL is written)
    executions.sql            -- name: ClaimWorkflowTask :one
    queue_tasks.sql
    timer_tasks.sql
    catalog.sql
  query/                      sqlc-generated Go (package query) — never hand-edited; generated per-query files (query.go surface + query_<query>.go, e.g. query_claim.go)
  migrations/                 golang-migrate SQL (DDL + schema versions)
  repository/                 per-domain repositories + Bundle.Transact (the ONLY tx site)
    repository.go             Bundle + New + Repositories bundle
    repository_transact.go    Transact (the ONLY tx site)
    repository_<concern>.go   delegate methods on Repositories by concern (row/current/catalog/queue/stats/timer/history, 1:1 to domain repositories)
    queue/                    queue.go + queue_claim.go + queue_<concern>.go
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
        package: "query"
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

One `db_type` override covers only nullable *or* non-nullable columns, hence the pair for `uuid` (stdlib `uuid` has no `NullUUID`, so nullable maps to `*uuid.UUID`) — per the sqlc datatypes reference. Numeric and time overrides need no nullable pair: `emit_pointers_for_null_types: true` already maps nullable numeric/time columns to `*int16`/`*int32`/`*int64`/`*float32`/`*float64`/`*time.Time`. Nullable columns that are domain-non-nullable are `COALESCE`d in the authored SQL (values out, no pointers, no deref helpers — §18.7); computed timestamps still emit `pgtype.Timestamptz` under sqlc v1.31.1 even with the override, so they use epoch-nanosecond `bigint` or adapter-boundary translation.

The claim path converts generated row widths only via `safecast.Convert` (§18.2) — e.g. `Attempt` is `safecast.Convert[int](row.Attempt)` with the error wrapped, never `int(row.Attempt)`. Canonical sketches: `internal/persistence/query/query.go` (the generated surface sqlc emits with this config — `DBTX` stays confined to that generated package and is never a consumer port, §18.2; `New`, `WithTx`), `query/query_claim.go` (per-query generated file shape), `repository/repository.go` (`Bundle`, `New`, `Repositories` + Tx methods), `repository/repository_transact.go` (`Transact`), `repository/queue/` (`queue.go`, `queue_claim.go`).

- `Bundle.Transact` is the **only** transaction site: it opens one PostgreSQL transaction and fetches the transaction timestamp from the database (§18.6, DECISIONS §62/§63), binds the generated queries once with `WithTx`, hands `fn` a `Repositories` (Tx methods) delegating 1:1 to per-domain repositories sharing that one transaction, and commits only if `fn` returns nil. There is no standalone BeginTx/WithTx example and no persistence store wrapper, `ExecTx`, or retry helper — domain repositories never open transactions.
- Rollback is deferred under `context.WithoutCancel` (covers panic unwinding; rollback-after-commit is a deliberate no-op, excluded in §18.13). Adding a domain means one repository package + one `Repositories` field + (where the shared port needs it) one delegating method — never a new transaction site.

### 18a.7 Config and logging (no clock abstraction — section 18.6)

Canonical: `internal/configuration/configuration.go` (the whole tree: `Config`, `ServerConfig`, `PersistenceConfig`, `HistoryConfig`, `Validate`, sentinels at top); `internal/execution/execution_transition.go` (`TransitionFunc`).

- There is no `Clock` type: engine transitions read the database timestamp from the transaction surface (`Tx.Now()`, fetched once per transaction by `Bundle.Transact` — section 18.6, DECISIONS section 62/63); no `now` parameter exists on any port or service signature. Background loops use `time.Timer` in the owning package, and tests use `synctest` bubbles or real DB timers.
- `Config` is the one configuration tree, loaded once in `internal/configuration` (`viper.New()`; flags > env > file, section 12), wired by `internal/bootstrap`, and passed to constructors; nothing reads globals. `Validate` is pure — the loader substitutes environment-specific values (the dev DSN) before calling it, never the other way round. The DSN is a secret supplied via env/file only and never logged.
- Logging is `zap` with an injected logger (built once in bootstrap via `zap.Config.Build()`; `NewProductionOrDie` only in `main`) and fixed keys: `component`, `namespace`, `workflow_id`, `run_id` on the logger; `event_id`, `task_queue` on the event. Never log payload bytes, credentials, `authentication_context` values, or full DSNs.

### 18a.8 Generic typed facade over the dynamic core (SDK)

Canonical: `workflow/workflow_activity.go` (`ExecuteActivityAs` over `ExecuteActivity`, `Future[T]`, `Get`).

- The registry/replay core stays name-based (`any`); `ExecuteActivityAs[T]` is a same-package typed facade that converts the erased result fields — never an assertion cast of `Future[any]`.
- `Future[T]` is erased in storage and typed at `Get`: a stored error passes through, a nil value yields the zero `T`, and a comma-ok assertion failure yields a `TypeMismatch` `ApplicationError` (never a panic, §18.2). `Get` blocks by yielding to the scheduler, never on a real channel.

### 18a.9 Testing pattern (synctest/DB timers + goleak + table-driven)

Canonical proof: `goleak.VerifyTestMain` in `client/client_example_test.go`, `worker/worker_example_test.go`, `workflow/workflow_example_test.go`. The table-driven shape is normative pattern text (first exercised by product tests).

- Every package that starts goroutines verifies leaks in `TestMain` with `goleak.VerifyTestMain`, using exact-function ignores only (pgxpool `backgroundHealthCheck` first; whole-package ignores forbidden, `VerifyNone` forbidden under `t.Parallel` — §15/§18.11).
- Table-driven tests (`name`/`input`/`expected`), `t.Parallel()` on parent and subtests where §15 allows, helpers call `t.Helper()` first. Tests use `synctest` bubbles (pure unit tests) or real DB timers (conformance) — never `time.Sleep`, never a fake clock. Timing-sensitive suites run without `-race` (§15).

### 18a.10 Consumer-defined interface with a small test fake

Pattern text — no sketch fake yet; the first slice test lands its fake with the implementing task, hand-written to this shape.

- The consumer declares the narrow port (§18a.3); the test supplies a small struct fake implementing it — never a generated mock of a giant interface (§18.2), never testify/mock (§18.11).
- Failure injection is a field (`err error`) checked first; results are cloned on the way out (`slices.Clone`) — a fake never hands out its internal storage (§18.2).

### 18a.11 Connect server + mux setup

One stdlib `http.Server` serves everything: Connect RPCs (h2c via `http.Protocols` for cleartext gRPC clients) mounted on the mux, plus the stdlib non-RPC surface at `/` (embedded UI, SSE, admin, `/metrics`) — the Connect-native shape (connectrpc.com/docs/go/deployment), DECISIONS §89 (Gin removed; the mux alone owns routing). Long-poll and SSE handlers own deadlines via request context. The only second listener is loopback `pprof` (§13).

Source: pattern text per §18.8 — no gateway sketch yet (lands with M2), so this snippet is the only copy until then; when the sketch lands it becomes canonical and this section turns into an index entry like the others.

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

// Options configures NewConnectServer. Interceptors are passed to
// each generated handler in argument order (recovery ->
// logging/metrics -> authn -> authz -> ratelimit), first outermost;
// Register mounts the generated handlers on the mux.
type Options struct {
	Server       config.ServerConfig
	Interceptors []connect.Interceptor
	Register     func(*http.ServeMux)
	Ready        http.Handler
	Rest         http.Handler // stdlib non-RPC surface (UI/SSE/admin)
}

// NewConnectServer builds the single HTTP server: Connect RPCs, UI, SSE,
// admin and health share one mux on one listener. http.Protocols enables
// HTTP/1 + unencrypted HTTP/2 (h2c) for cleartext gRPC clients; TLS is
// configured by the caller. The loopback pprof listener is a separate
// small http.Server built the same way (section 13).
func NewConnectServer(opts Options) (*http.Server, error) {
	if opts.Server.RPCReadHeaderTimeout <= 0 || opts.Server.RPCIdleTimeout <= 0 {
		return nil, errors.New("gateway: rpc server timeouts must be positive")
	}
	if opts.Server.MaxMessageBytes <= 0 {
		return nil, errors.New("gateway: message size limit must be positive")
	}
	mux := http.NewServeMux()
	opts.Register(mux)
	mux.Handle("GET /health", http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) }))
	mux.Handle("GET /ready", opts.Ready) // readiness probe (DB ping), 503 until ready
	mux.Handle("/", otelhttp.NewMiddleware("chronos.http")(opts.Rest)) // stdlib surface behind otelhttp; Connect mounts outside it
	protocols := new(http.Protocols)
	protocols.SetHTTP1(true)
	protocols.SetUnencryptedHTTP2(true)
	return &http.Server{
		Addr:              opts.Server.Addr,
		Handler:           http.MaxBytesHandler(mux, opts.Server.MaxStreamBytes),
		Protocols:         protocols,
		ReadHeaderTimeout: opts.Server.RPCReadHeaderTimeout,
		IdleTimeout:       opts.Server.RPCIdleTimeout,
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
