## 18. Go Engineering Standards

These rules are normative for all Go code (server, SDK, controller, examples, sketches). They change no product behavior; where a rule touches behavior-adjacent ground (timeouts, pool sizes) the numbers remain the existing config/Appendix A values. Full compilable patterns are in section 18a (`20a-go-reference-patterns.md`); the compiled proof is `docs/design/sketches/`. Lint enforcement is the normative table in section 18.13 (materialized as `.golangci.yml`).

### 18.1 Packages, modules and naming

- **Layout** (section 17): commands thin under `cmd/`, private code under `internal/`, public code only in the SDK modules. No `pkg/`, and no dumping-ground packages named `utils`, `common`, `helpers`, `types`, `models`, `interfaces` or `base` (CodeReview). One composition root (`internal/bootstrap`); feature packages named by responsibility, not by layer. Every package has a `doc.go` package comment; every exported identifier has a doc comment that is a full sentence starting with the identifier name (CodeReview).
- **Package names:** short, lowercase, singular, no underscores, no stutter (`package.Type` reads well: `engine.Engine` ok, `engine.EngineService` not). Rename on import only to avoid a collision, preferring to rename the local package.
- **Initialisms** are always all-upper or all-lower, never mixed: `ID`, `URL`, `HTTP`, `HTTPS`, `SQL`, `JSON`, `XML`, `API`, `SDK`, `RPC`, `TLS`, `UUID` (CodeReview). So `SDKName`, `userID`, `CompleteActivityByID`, `ReplayWorkflowHistoryFromJSONFile`. Generated protobuf code is exempt; the SDK mapping `ById`→`ByID`, `ApiKey`→`APIKey` is stated in section 9.7. Simple accessors have no `Get` prefix (`Info(ctx)`, `ID()`, `RunID()`); RPC names keep their wire spelling (`GetWorkflowSettings` is a proto method, not a Go accessor).
- **Receivers:** one or two letters, consistent per type (`c` Client, `w` Worker, `f` Future); never `self`/`this`/`me`. Pointer receivers for types with mutexes or mutation, consistently for all methods (CodeReview).
- **Errors:** sentinels are `ErrX`; error types are `XError` or a noun type implementing `error` (`ApplicationError`, `QueryError`). Error strings are lowercase, no trailing punctuation.
- **Generated code** in the `api` module (`api/chronos/`) and sqlc output (`queries/`) is committed, header-marked, never hand-edited; CI fails on any `make generate` diff or untracked generated file (section 17.3).

### 18.2 Interfaces and construction

- **Interfaces are defined by the consumer**, in the consumer's package, only when a second implementation, a boundary, or a test seam needs one (CodeReview). Accept interfaces, return concrete types. No giant persistence interface: each consumer declares the narrow port it calls (e.g. engine's `ExecutionPersistence`, dispatcher's `TaskSource`); `internal/persistence` holds no shared ports package. The engine core is pure: deterministic functions on values, no I/O, no `time.Now`, no goroutines; I/O lives at the edges (gateway, persistence adapter, backgrounds).
- **No unnecessary helpers.** Do not create helper functions, wrapper types, generic utilities, or pass-through layers that only forward calls, rename a stdlib/generated method, or exist "for later" (CodeReview: keep it simple; Go Proverbs: clear is better than clever). Before adding any helper, wrapper, adapter, or abstraction, check in order: (1) stdlib (`errors.Join`, `maps.Keys`, `slices.Contains`, `strings.Cut`, … — `go fix` modernizers will apply these for you), (2) generated code (sqlc `Queries` methods, protobuf bindings), (3) existing code in the same package. Inline single-use helpers at the call site; a helper earns its existence only with ≥2 real callers sharing one non-trivial invariant (e.g. the canonical patterns in §18a — outside them, duplication beats indirection). Delete helpers that become single-use after refactors; `unused`/`deadcode` in CI must stay clean. This rule is why §18.7 has no persistence store wrapper and no generic transaction helper: sqlc's `WithTx` is the whole mechanism.
- **Constructors:** `New(deps, opts)` with required dependencies as parameters and an `Options` struct for optional configuration (canonical example in 18a). Constructors that validate return `(T, error)`; the only panicking public API is the documented `MustX` family. Zero values are useful where reasonable; no package-level mutable state, no `init()` side effects, no global loggers/clients, no DI framework — hand wiring in `internal/bootstrap`. Functional options (`type Option func(*options)`) are used only where options are composable overlays on a constructor with no required arguments (only `local.Start` in the SDK).
- **Generics** only at the SDK boundary where they remove real duplication (typed facades over the dynamic core, section 9.7); never in engine/store internals. Public APIs avoid `any`/`interface{}` except the documented dynamic registry core.

### 18.3 Context

- `context.Context` is the first parameter of every blocking or fallible exported function, is propagated to every blocking call, and is **never stored in a struct** (CodeReview, ContextPkg). The one distinction: workflow-internal code takes `workflow.Context`, which is not a `context.Context` (section 9.7).
- Deadlines are set at boundaries (RPC handlers, store calls, outbound HTTP); `context.WithoutCancel` is for bounded cleanup only (e.g. releasing a lease during shutdown), never for new work. Long polls and SSE streams select on `ctx.Done()`. Cancellation causes use `context.WithCancelCause`/`context.Cause`; sentinel causes (`activity.ErrPaused`) are wrapped, never string-matched.

### 18.4 Errors

- Wrap with context and `%w` (`fmt.Errorf("claim task: %w", err)`); never log-and-return the same error; never discard errors with `_`. Classify with `errors.Is`/`errors.As`, never string matching. Sentinel vs typed: sentinels (`ErrStaleTaskToken`) when callers branch on identity; typed structs (`*QueryError`) when they need fields. Multi-error joins use `errors.Join` (shutdown paths). Public errors map to wire codes/details only at the gateway (section 9.7 table); internal errors never leak payloads or secrets. Retryable vs permanent is decided at the boundary that owns the retry (store helper, dispatcher, SDK client) and encoded once. Panics are for programmer errors in `main`/tests and recovered workflow code only — the `MustX` exception aside, public APIs return errors (CodeReview).

### 18.5 Concurrency and lifecycle

- Every goroutine has an owner (`errgroup` or an explicit lifecycle type with `Close`/`Stop`), a stop condition and an error path (canonical example in 18a.4). Channels: owner/sender closes, direction is typed in signatures, buffer sizes are justified at the declaration. Concurrency is bounded everywhere: worker pools, semaphore acquired **before** spawning, `errgroup.SetLimit`; backpressure instead of unbounded queues; parallel results are collected by index, never by completion order (determinism). Shared state prefers confinement/message passing; mutexes guard small critical sections with the invariant documented at the type; atomics only for counters/flags/snapshots. Lock ordering is canonical (section 4.2). Timers use `time.Timer`/`AfterFunc` with `Stop` on every exit path — no leaked tickers. Actor loops inside their owning slice follow the same rule: claim-and-apply per row in one call-site transaction (`BeginTx` + `WithTx`), single owner per shared map (dispatch waiter registry, speculative-task mailbox, poller-group manager, circuit breaker), contexts derived from the service context, excess best-effort work dropped or coalesced rather than queued unboundedly. The deterministic workflow scheduler contract is section 18a.5 (single dispatcher goroutine, per-coroutine resume channels, abort-and-join teardown).
- Shutdown order (section 4.2): stop accepting → drain (existing 30s bound) → close pools/listeners. `-race` and `goleak` are CI gates (section 15).

### 18.6 Time

- **No system-clock abstraction.** Chronos has no `clock` package and no injected `Clock` interface: server time is database time (`now()`/`clock_timestamp()` inside SQL — section 6 already mandates this for every lease/timer comparison), workflow time is event-carried replay time (`workflow.Now(ctx)` reads the current event's timestamp), and background loops that must wait use `time.Timer`/`time.AfterFunc` in the loop-owning package only (with `Stop` on every exit path). Timers, leases and retries therefore need no fake clock and no `Clock` interface anywhere. IDs are stdlib `uuid.NewV7()` values (section 6) generated directly at the edges by the owning package (there is no Chronos `uuid` wrapper package, §18.2) and carried on inputs — never derived from a clock in engine/domain code. Tests: pure in-process scheduler/backoff tests use `testing/synctest` bubbles (no DB/network/`t.Parallel` inside a bubble); everything involving timers/leases runs against real Postgres in conformance. No `time.Sleep` in tests; `time.Now` is forbidden in engine/domain packages (enforced by `forbidigo` in 18.13).

### 18.7 Database access

- Native pgx only, no ORM. **sqlc generates all SQL access** — there is no hand-written SQL anywhere in Go code:
  - Authored statements live in `internal/persistence/postgres/sql/*.sql` (one file per slice concern: `executions.sql`, `queue_tasks.sql`, `timer_tasks.sql`, `catalog.sql`, …), each statement annotated (`-- name: ClaimTask :many`) so sqlc emits a typed method + params struct on `Queries`.
  - Generated Go lives in `internal/persistence/postgres/queries/` (package `queries`), committed and never hand-edited; `make generate` must produce no diff.
  - **Builtin types only (sqlc overrides, normative):** `sqlc.yaml` sets `sql_package: pgx/v5` and `emit_pointers_for_null_types: true`, and overrides every pgx-specific type to a builtin/stdlib type so generated code never leaks `pgtype.*`: `uuid` → stdlib `uuid.UUID` (nullable → `*uuid.UUID`, the two-override pattern from the sqlc datatypes reference — Go 1.27 stdlib `uuid` has no `NullUUID`), all date/time columns pinned to **`time.Time`** — `pg_catalog.timestamptz`, `pg_catalog.timestamp`, `pg_catalog.date` → `time.Time` (nullable → `*time.Time` via `emit_pointers_for_null_types`; never `pgtype.Timestamptz`/`pgtype.Timestamp`/`sql.NullTime`), `text`/`varchar` → `string` (nullable → `*string`), integers pinned per width — `smallint`/`int2` → `int16`, `integer`/`int4`/`serial` → `int32`, `bigint`/`int8`/`bigserial` → `int64` (nullable → `*int16`/`*int32`/`*int64` via `emit_pointers_for_null_types`), floats pinned — `real`/`float4` → `float32`, `double precision`/`float8` → `float64` (nullable → `*float32`/`*float64`); `numeric`/`decimal`/`money` are forbidden column types unless a slice adds an explicit `db_type` override to a builtin Go type and records it in `docs/DECISIONS.md` (never the sqlc/pgx default `pgtype.Numeric`), `jsonb`/`json` → `[]byte` (or a slice-typed override only where a named struct is genuinely needed), arrays → Go slices. Any new column type must be checked against this list; a generated `pgtype.*` or `sql.Null*` type appearing in `queries/` is a review blocker — add an override instead of accepting the default.
  - Hand-written Go in `internal/persistence/postgres` is limited to migrations, LISTEN/advisory-lock helpers, and slice adapters that call generated methods. Modernization is mandatory, not optional (AI-authored code drifts to older idioms — Go blog, “Using go fix to modernize Go code”, 2026-02-17): every Go version bump and every CI run executes `go fix ./...` (rewritten in Go 1.26: `any`, `forvar`, `minmax`, `rangeint`, `stringscut`, `errorsastype`, `atomictypes`, `newexpr`, `mapsloop`, `slicescontains`, and newer analyzers as they ship); the resulting diff must be committed or CI fails on a dirty tree. Preview with `go fix -diff ./...`; list analyzers with `go tool fix help`. Generated files are skipped by `go fix` by design — fix the generator/overrides instead. There is no persistence store wrapper, no transaction helper, and no retry machinery (user decision, 2026-12-19, following the sqlc transactions tutorial): construct `Queries` once over the pool, and bind transactions with the generated `WithTx(tx)` at the call site. Forbidden in hand-written Go: SQL string literals, `fmt.Sprintf` SQL building, `pool.Exec`/`tx.Exec` with literal SQL, `pgx.Batch` with literal SQL, `COPY` with literal SQL. Dynamic values are bound as typed sqlc params; the catalog filter compiles to a **generated** query shape (§7.11) — never concatenated SQL text.
  - Every generated method carries a context with a timeout at the call site.
- **Transactions (no helper, canonical form in 18a.6):** construct `q := queries.New(pool)` once. At the call site: `tx, err := pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.ReadCommitted})`, `defer tx.Rollback(ctx)`, `qtx := q.WithTx(tx)` (the sqlc-generated method — never a hand-constructed second `Queries`), run generated methods, `tx.Commit(ctx)`. Transactional work is pure by construction: generated methods only, no SQL text, no external effects inside the transaction (`pg_notify` is itself a generated query — §7.1 — so delivery stays at-commit and safe; handoffs, metrics and RPCs happen once, after commit); composite work reuses the one transaction's `qtx` — never acquire a second pooled connection mid-transaction. Errors wrap with `%w`; serialization failures (`40001`) and deadlocks (`40P01`, plus `55P03` with `lock_timeout`) surface to the caller, who owns any retry of the whole unit of work. Bulk/batch shapes are generated sqlc statements (`:batch` annotations); bulk loads use `COPY` via a generated method, never literal SQL in Go.
- **Pool:** `pgxpool` sized from config with a documented per-replica budget against PostgreSQL `max_connections` (replicas × pool ≤ budget, recorded in `docs/DECISIONS.md` when changed); acquire timeouts set; connection lifetime/idle limits set. One dedicated non-pooled connection per `LISTEN` subscriber and per session-advisory-lock holder. Advisory locks: session-level only on those dedicated connections, `pg_try_advisory_lock`, fail-closed on loss; correctness for task/timer/outbox claims comes from `FOR UPDATE SKIP LOCKED` inside the claim transaction (G-001). Migrations run under a session advisory lock on a dedicated connection; zero-downtime rules (additive-first, `lock_timeout` on DDL) live with the migration files.

### 18.8 HTTP, RPC and API

- **gRPC owns RPCs** (`google.golang.org/grpc`): `grpc.NewServer` with chained unary+stream interceptors in this order — recovery → logging/metrics/tracing (zap + OTel) → authentication → authorization → rate limiting → handler (grpc.io interceptors guide: order is significant; recovery/logging closest to the network, auth closest to the handler). Register `grpc_health_v1` (liveness/readiness via `Check`/`Watch`, `NOT_SERVING` on shutdown) and reflection in dev only. Server options from config, validated at startup: `MaxRecvMsgSize`/`MaxSendMsgSize` (from Appendix A caps, never library defaults), `ConnectionTimeout`, keepalive `ServerParameters` + enforcement policy (coordinate with clients: no keepalive-without-calls pinging below ~1 minute — grpc.io keepalive guide). Clients use `grpc.NewClient` (never deprecated `Dial`) with chained interceptors, `WithTransportCredentials`, keepalive client params, and explicit per-call deadlines — always; deadline propagation is automatic in Go (grpc.io deadlines guide). Reuse channels/stubs; pool channels only when stream limits queue RPCs (grpc.io performance guide). Shutdown: `GracefulStop()` with a timer falling back to `Stop()` (grpc.io graceful-shutdown guide). Errors: canonical `codes.*` only, details via `status.WithDetails`; never invent codes (grpc.io status-codes guide). Generated generic streaming code (`protoc-gen-go-grpc`, generics on by default) — register via `RegisterXxxServer`.
- **Fiber owns HTTP** (UI, SSE, admin, JSON transcoding): Fiber v3 on fasthttp is HTTP/1.1-only and **cannot serve gRPC** — gRPC gets its own listener; no `ServeHTTP` sharing, no cmux/gmux multiplexing (§17.3). Mount the grpc-gateway `runtime.ServeMux` as a *leaf* `http.Handler` via Fiber's adaptor (adapted handlers terminate the chain and get no `fiber.Ctx` — so gRPC interceptors are the single auth/logic boundary for both entries; never duplicate auth in Fiber middleware expecting it to cover JSON). Fiber config explicit from config: `ReadTimeout`/`WriteTimeout`/`IdleTimeout`, `BodyLimit` (Appendix A caps; adaptor enforces it → 413), `Immutable: true` unless a handler copies retained strings/body values (fasthttp recycles buffers — values valid only inside the handler; async work takes `c.Context()` inside the handler and copies what it retains), deadlines derived from `c.Context()` (never from `fiber.Ctx`, which never cancels), panic recovery via Fiber `recover` middleware at the gateway boundary, request IDs/trace context propagated to every outbound call. Shutdown via `ShutdownWithContext` within the §4.2 order.
- Protobuf (placement per section 17.3): standard `protoc` only (no Buf). Authored `.proto` in `proto/` with directory matching `package`; each file carries its `go_package` option in-file (`.../api/chronos;chronos`); `google/api/{annotations,http}.proto` fetched as a sha256-pinned googleapis tarball into gitignored `.tools/` by `make generate` (never vendored or committed); `make generate` stages the pinned plugins and runs `protoc -I proto -I .tools/googleapis/<commit>` with `paths=source_relative`. There is no proto linter or breaking checker in the toolchain — compilation plus `.proto`-diff review is the gate: opaque cursor pagination; `request_id` idempotency on mutations; reserved field numbers forever, removed fields `reserved`, never reuse a number (section 8).

### 18.9 Configuration, logging, observability

- **Config:** one struct tree (`internal/configuration`) with defaults applied in one `Validate()`-able constructor; precedence flag > env > file (sections 9.4/12); no global config access — the tree is passed to constructors. Secrets come from env/file only, never logged, never in `cmdline` examples; API keys are generated with `crypto/rand` (≥256-bit), stored SHA-256-hashed (safe only because input entropy is high — stated at the hashing site), compared in constant time.
- **Logging:** `go.uber.org/zap` with an injected `*zap.Logger` (build once in `internal/bootstrap` via `zap.NewProduction`/`zap.Config`; nil only in tests via `zap.NewNop()`); structured fields from the fixed vocabulary (`namespace`, `workflow_id`, `run_id`, `task_queue`, `event_id`, plus component fields in `internal/observability`); levels per section 13; payloads, credentials and raw secrets are never logged. `zap` globals (`zap.L()`) are forbidden in product code — pass the logger.
- **Metrics/traces:** names/labels per Appendix I with bounded cardinality (no workflow/run IDs as labels); instrumentation at boundaries via middleware/interceptors, not scattered through engine logic. `pprof` per section 13 (loopback, admin-authenticated, off by default).

### 18.10 Performance and resources

- Hot paths (claim, poll, completion apply, replay, filter parse) carry benchmarks with `-benchmem` per section 16; allocation discipline (no reflection or `fmt` in hot loops, preallocation where sizes are known) is enforced by benchmark evidence, not taste. Caches (workflow cache, completion buffers) are memory-bounded with eviction and counted in process limits. `debug.SetMemoryLimit` from the container limit and container-aware `GOMAXPROCS` are set in `internal/bootstrap` (section 14). PGO is evaluated from captured profiles at release time, never guessed.

### 18.11 Testing

Table-driven tests with subtests, `t.Parallel()` where the section 15 rules allow, `t.Helper()` in helpers, `t.Cleanup`, `t.Context(t)` in Go 1.27 tests, golden files in `testdata/`, external `_test` packages for public behavior. Fuzz targets and property tests per section 15 item 14; deterministic time per section 18.6 (`synctest` bubbles for pure unit tests; real DB timers in conformance; no fake clock). Testcontainers: one container per package, one schema per test, `CHRONOS_TEST_DATABASE_URL` shortcut (section 15). `make test` = `-race -count=1` unit tests; `goleak` in `TestMain` with the pgx/http ignore list; coverage gate per section 15 item 11. Public SDK packages ship runnable `Example` functions compiled in CI.

### 18.12 Build, release, security

- Modules: never hand-edit `go.mod`/`go.sum`/`go.work` — `go get`, `go get -tool`, `go work use|sync|edit`, `go mod tidy` (sections 2/17). CI builds every module standalone with `GOWORK=off`. `CGO_ENABLED=0`, `-trimpath`, every rolling build identified by VCS revision from `runtime/debug.ReadBuildInfo` (no version numbers or tags anywhere, section 19), reproducible GoReleaser snapshot builds with SBOM; `govulncheck` + license check in CI. API-diff gate: `apidiff` per module against the parent `main` revision in CI (rolling release has no tags to diff against); deprecations carry `// Deprecated:` and are removed only after the next tier gate passes, with all in-repo callers migrated first.
- **Security:** `crypto/rand` for secrets, constant-time comparisons, no custom crypto; all SQL parameterized; Markdown/HTML sanitized at render; outbound HTTP through the shared SSRF-validating transport (section 14); expression/filter evaluation bounded in time, memory and steps; secrets referenced, never embedded in payloads, logs or errors.

### 18.13 Lint configuration (specification artifact)

The enforced configuration is normative text in this chapter: the implementation agent materializes it once as the root `.golangci.yml` (golangci-lint v2, validated with `golangci-lint config verify`); that root file is canonical from implementation on — the `docs/design/golangci.yml` sketch is pre-implementation only and superseded, never a second source. No config file ships with this specification.

| Linter | Why enabled | Settings that matter |
| --- | --- | --- |
| `gofumpt`, `goimports` (formatters) | Repo style; import grouping stdlib-first | `gofumpt` extra rules; `goimports` local prefix excluded |
| `govet` | printf/struct-tag/shadow mistakes | default analyzer set |
| `staticcheck` | Standard `SA`/`QF`/`ST`/`U` checks | default |
| `errcheck` | Unchecked errors lose data silently | `check-blank: true`; only `tx.Rollback` deferred after commit is exempt, with a `//nolint` reason |
| `errorlint` | `%w` wrapping; `Is`/`As` instead of `==`/string match | default |
| `revive` | Exported naming/comments, receivers, package comments | rules: exported, package-comments, var-naming with initialisms `[ID, URL, HTTP, HTTPS, SQL, JSON, XML, API, SDK, RPC, TLS, UUID]`, receiver-naming, indent-error-flow |
| `gocritic` | Diagnostic/style bug patterns beyond staticcheck | default |
| `gosec` | Security audit (crypto, SQL, perms, weak rand) | exclude `G401` (SHA-256 API-key hashing is safe only because keys are high-entropy — stated at the hashing site, §18.9) and `G101` (DSN field names); generated code excluded |
| `depguard` | Encodes the §17.2 dependency graph | deny rules: server → `sdk/**`; core SDK → root `internal/**` and `api/**` (except `sdk/proxy`/`sdk/internal`, never in public signatures); any package named `utils`/`common`/`helpers`/`types` |
| `forbidigo` | Banned calls at review time | forbid `fmt.Print*` (use injected `*zap.Logger`), `zap.L()`/`zap.S()` globals, `time.Now`/`time.Sleep` in engine/domain packages and tests (use DB `now()`, DB timers, or `synctest` bubbles), `panic` outside `main`/tests/`MustX` files |
| `contextcheck`, `noctx` | Context propagated, never dropped; HTTP requests carry ctx | default |
| `bodyclose`, `sqlclosecheck`, `rowserrcheck` | Response bodies and rows always closed; `rows.Err()` checked | default |
| `exhaustive` | Switches over enums are total | check `switch` and `mapliteral`; the `api` generated module excluded |
| `paralleltest`, `tparallel` | Tests declare parallelism correctly | per-path exclusions where §15 rules forbid it (shared containers, synctest bubbles) |
| `misspell`, `unparam`, `ineffassign`, `unused` | Spelling, dead parameters/values/code | default; sketches/tests excluded per §15 |

Per-path exclusions: `api/chronos/**` (generated protobuf — exhaustive/style cannot be hand-fixed), `internal/wire/**` (wire spellings), migrations (SQL data), generated sqlc output. Makefile targets (`make lint` over every module with the same config) run this table verbatim.

```yaml
# Excerpt of the normative configuration (materialize as .golangci.yml).
version: "2"
linters:
  default: none
  enable: [errcheck, govet, staticcheck, ineffassign, unused, revive,
           gocritic, errorlint, contextcheck, noctx, bodyclose,
           sqlclosecheck, rowserrcheck, exhaustive, paralleltest,
           tparallel, misspell, unparam, gosec, depguard, forbidigo]
  settings:
    errcheck: { check-blank: true }
    forbidigo:
      forbid:
        - { pattern: 'fmt\.Print.*', msg: "use the injected *zap.Logger" }
        - { pattern: 'zap\.(L|S)\(', msg: "use the injected *zap.Logger, never globals" }
        - { pattern: '\btime\.Now\b', msg: "use database now() or event-carried time" }
        - { pattern: '\btime\.Sleep\b', msg: "use DB timers, context, or synctest bubbles" }
    depguard:
      rules:
        sdk-must-not-import-server:
          deny:
            - { pkg: 'github.com/hambosto/chronos/internal/**', desc: "core SDK never imports server internals" }
            - { pkg: 'github.com/hambosto/chronos/api/**', desc: "api types confined to sdk/proxy and sdk/internal (section 9.7)" }
formatters:
  enable: [gofumpt, goimports]
```

### 18.14 Review checklist

1. Does the change keep history/catalog/tasks/timers/outbox in one transaction with expected `db_version`?
2. Does every new goroutine have an owner, stop path, bound and error return? Channel closed by sender?
3. Context first, never stored; deadlines at boundaries; `WithoutCancel` only for bounded cleanup?
4. Errors wrapped with `%w` and classified by `Is`/`As`? No panic outside tests/`main`/`MustX`?
5. Interfaces consumer-defined and narrow; constructor returns `(T, error)` on validation failure? Any new helper/wrapper/abstraction — stdlib or generated equivalent checked first, ≥2 callers or one documented invariant, otherwise inlined/deleted (§18.2)?
6. SQL only via generated `Queries` methods (no SQL text in hand-written Go), context-timed, canonical lock order, transactions via `WithTx` at the call site?
7. Names: initialisms, no `Get` accessors, no stutter, receivers short and consistent?
8. Tests: table-driven, `t.Helper`, deterministic time per section 18.6, `goleak`-clean, conformance row named?
9. No payloads/secrets logged; outbound URLs through the SSRF transport; no new unbounded cache/queue?
10. `make generate` produces no diff (including untracked generated files); `go mod tidy` clean; naming check passes; any `.proto` diff reviewed for reused field numbers, unreserved removals and wire-incompatible changes (protoc-only toolchain, section 8)?

---
