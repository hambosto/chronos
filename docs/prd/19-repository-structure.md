## 17. Repository Structure

The repository is organized as a small multi-module Go workspace. The two core Go modules are the private root module (`github.com/<owner>/chronos`, containing the server, CLI, API generation and embedded UI) and the public SDK module (`github.com/<owner>/chronos/sdk`), which has minimal dependencies and never imports server packages. Small satellite modules share the repository for runnable examples, the Kubernetes release controller, the framework adapter, the in-process server and optional SDK integrations; `go.work` ties all local modules together for development only and is never part of a published dependency graph.

Go workspace and module rules:

- The root module and the core SDK module are the only modules required to build the server and the standard Go SDK. Every optional integration under `sdk/integrations/**`, the in-process server at `sdk/local`, and the framework adapter at `sdk/integrations/adk` is a nested Go module with its own `go.mod` and `go.sum`, so optional third-party dependencies never enter the core SDK module graph. Their module paths mirror their directory paths (`github.com/<owner>/chronos/sdk/integrations/...`, `github.com/<owner>/chronos/sdk/local`, `github.com/<owner>/chronos/sdk/integrations/adk`), so public import paths stay stable.
- `sdk/local` composes the root server for the in-process API of section 9.4. It is the only SDK-side module allowed to import root-module packages, and it is never imported by the root module or the core SDK module.
- `examples` is a separate module with a local replace to `../sdk` for development; it is not published. `deploy/controller` is a separate process and module and never imports server `internal/` packages.
- Module versions are tagged per module using Go's multi-module convention: root-module tags are `vX.Y.Z`, core SDK tags are `sdk/vX.Y.Z`, and nested-module tags are `<module-directory>/vX.Y.Z` (for example `sdk/integrations/adk/vX.Y.Z` and `deploy/controller/vX.Y.Z`). `go.work` and `replace` directives are for local development only; published modules declare semantic-version requirements.

```
chronos/
├── go.work                       # local dev only: root, ./sdk, nested sdk modules, ./examples, ./deploy/controller
├── go.mod  go.sum                # module github.com/<owner>/chronos (server, CLI, embedded UI)
├── sqlc.yaml                     # sqlc configuration for typed queries under internal/store/postgres/queries
├── cmd/
│   └── chronos/                  # tiny main.go: parse process args, call internal/app.Run, return exit code
├── api/
│   ├── buf.yaml  buf.gen.yaml    # protobuf lint/breaking/codegen configuration
│   └── chronos/v1/               # .proto contracts (public API, internal admin and event types)
├── gen/
│   └── chronos/v1/               # committed generated Go bindings; never edited by hand
├── internal/                     # private server and CLI implementation; not importable by users
│   ├── app/                      # composition root: construct adapters, wire dependencies, own lifecycle via errgroup
│   ├── cli/                      # command tree, flags, output writers, completion; delegates to app services/diag
│   ├── admin/                    # admin/operator application operations (cluster, restore, refresh tasks)
│   ├── diag/                     # T37 chronos admin db diagnostics and PostgreSQL schema lifecycle commands
│   ├── gateway/                  # ConnectRPC/HTTP transport adapters, middleware, request decoding
│   │   ├── auth/                 # authentication middleware and API key/claims handling
│   │   ├── limits/               # request and poll rate-limit adapters
│   │   └── ui/                   # serves the embedded web build through web.FS
│   ├── engine/                   # deterministic workflow state machine; no transport or database drivers
│   │   ├── state/                # mutable execution state rebuilt from history
│   │   ├── transition/           # event/command validation and state transitions
│   │   └── verify/               # history replay and state-rebuild checkers for tests
│   ├── dispatcher/               # task queues, pollers, affinity routing, priority and fairness
│   ├── backgrounds/              # idempotent background loops and built-in system workers
│   │   ├── timers/  outbox/      # timer firing and transactional outbox delivery
│   │   ├── retention/  archival/ # retention sweeps and history/catalog archival
│   │   ├── schedules/  scanners/ # schedule processing and invariant/scanner workers
│   │   └── webhooks/  replication/ # callback delivery and multi-cluster replication tasks
│   ├── catalog/                  # filter language: lexer, parser, typed AST and validation
│   ├── store/
│   │   └── postgres/             # pgx + sqlc adapter, RunInTx retry helper, queries/, migrations/, catalog SQL
│   ├── auth/                     # authenticators, authorizers, claim mapping and namespace permissions
│   ├── config/                   # env/flag/file loading, precedence, defaults and validation
│   ├── settings/                 # dynamic configuration keys, constraints, reload and validation
│   ├── telemetry/                # structured logging, metrics, tracing and health/readiness hooks
│   ├── principal/                # principal extraction and attribution
│   ├── rules/                    # activity rule storage, validation, matching and force scan
│   ├── virtual/                  # virtual clock offsets, fast-forward, transition events and propagation
│   ├── alerts/                   # alert rule evaluation and delivery
│   ├── jobs/  groups/  approvals/  declarative/  releases/  bridge/  archival/  quotas/
│   ├── offload/                  # payload offload drivers, references and garbage collection
│   ├── provision/                # on-demand worker providers, scaler and controller instances
│   ├── registry/                 # worker registry, worker settings and heartbeat state
│   ├── streams/                  # live-stream subscriptions, cursors and SSE encoding
│   ├── restore/                  # namespace restore records, job workflow and refresh activity
│   ├── sessions/                 # session worker admission, bindings, queue drain and placement
│   ├── completion/               # workflow task pagination buffers, limits and typed buffer-lost errors
│   ├── heartbeat/                # early workflow task heartbeat rollout and dispatch policy
│   ├── control/                  # worker control queue commands and results
│   ├── queue/                    # task queue configuration and fairness weight overrides
│   └── compat/                     # T10-only wire compatibility adapter; reference names allowed only here
├── sdk/                          # module github.com/<owner>/chronos/sdk; public API only
│   ├── go.mod  go.sum
│   ├── client/  worker/  workflow/  activity/  testsuite/  interceptor/  converter/
│   ├── approval/  jobs/  connectors/  lint/
│   ├── bridge/  session/  streams/  offload/  virtualtime/  agent/
│   ├── local/                    # nested module: in-process server API (T16); may compose the root module
│   ├── integrations/
│   │   ├── otel/  agents/        # nested modules
│   │   ├── secrets/aws/  observability/datadog/  # nested modules
│   │   ├── config/env/  system/  metrics/tally/  tracing/open/  # nested modules
│   │   ├── check/                # nested module: checker adapter behind chronos check
│   │   ├── offload/s3/  offload/gcs/  # nested modules
│   │   ├── lambda/  cloud/       # nested modules: serverless worker adapters
│   │   └── adk/                  # nested module: framework adapter (T34, own version line)
│   └── internal/                 # replay engine, deterministic scheduler and wire bindings/conversion
├── typescript/                   # TypeScript SDK (Tier 2); python/, java/ and other SDKs follow in Tier 3
├── web/                          # Vite React app; embed.go owns //go:embed dist and exposes an embed.FS
├── config/                       # local development server configuration files (default ./config/development.yaml)
├── test/
│   ├── architecture/             # import-boundary and dependency-direction tests
│   ├── conformance/              # scenarios named by parity row ID
│   ├── torture/                  # chaos and torture harness
│   └── e2e/                      # Playwright browser tests
├── bench/
├── examples/                     # separate module with a replace directive to ../sdk
├── testdata/histories/           # recorded replay corpus
├── scripts/
│   ├── check-naming.sh           # enforces allowed reference-name locations
│   ├── (no sync script — the PRD is docs/prd/*.md, no generated mirror)
│   └── parity/                   # inventory, reference-table and verification entry points
├── deploy/
│   ├── Dockerfile  docker-compose.yml  grafana/  fly.toml or render.yaml
│   └── controller/               # separate Go module: Kubernetes release controller
│                                 # reconciles Release, BuildResourceTemplate, Connection and ClusterConnection
├── docs/
│   ├── prd/                      # numbered PRD chapters; source of truth for specifications
│   ├── parity/                   # pinned source manifest, 19 inventory CSVs and tooling
│   ├── ARCHITECTURE  DECISIONS  GUARANTEES  PARITY  PARITY_AUDIT  BENCHMARKS
│   └── api/  img/
├── .github/workflows/            # ci.yml, release.yml, nightly.yml
├── flake.nix  Makefile  .golangci.yml  .editorconfig  .gitignore
└── LICENSE (MIT)  README.md  CONTRIBUTING.md  SECURITY.md  CHANGELOG.md
```

### 17.1 Module and package responsibilities

- **Composition root (`internal/app`)** is the only package that constructs concrete infrastructure: pgx pool, PostgreSQL adapter, gateway servers, background workers, embedded UI and CLI wiring. It owns startup ordering, readiness, signal handling, `errgroup` supervision and graceful shutdown; no other package keeps process-wide mutable state or constructs network listeners.
- **CLI (`cmd/chronos`, `internal/cli`)** is a thin process entry point and a transport-style adapter. `cmd/chronos` imports only `internal/app`; `internal/cli` contains command declarations, flag validation, human/JSON formatting and shell completion and calls application packages. It does not contain workflow state transitions or SQL. `chronos check` is the only CLI feature allowed to depend on the analyzer packages `sdk/lint` and `sdk/integrations/check`.
- **Diagnostic administration (`internal/diag`, T37)** implements the operator-only `chronos admin db` command behavior: history import/show/describe/rebuild/replicate/delete, refresh-tasks, bridge-state scan, shard/history-host/membership/task-queue diagnostics, dead-letter queue operations, schedule migration/audit/status, delegated batch, release state describe, catalog list/count, payload/task decoding and PostgreSQL schema setup/update/create/drop. It requires system/admin authorization, confirms destructive actions unless `--yes`, redacts secrets from logs, and supports only PostgreSQL. `internal/admin` holds ordinary admin/operator application operations used by the API and CLI.
- **Transport adapters (`internal/gateway`, `internal/streams`, `internal/compat`)** decode and validate transport input, authenticate/authorize, translate to domain calls and encode responses/streams. They depend on domain interfaces, never on concrete persistence or engine internals. `internal/compat` is the only product package allowed to contain reference-platform wire names and is used only by T10 compatibility adapters.
- **Domain packages (`internal/engine` and feature packages such as `catalog`, `rules`, `virtual`, `releases`, `bridge`, `alerts`, `offload`, `provision`, `registry`, `sessions`, `completion`, `heartbeat`, `control`, `restore`, `queue`, `principal`, `jobs`, `groups`, `approvals`, `declarative`, `archival`, `quotas`)** contain deterministic business rules and state-machine logic. They use injected ID/queue ports (time enters only as database timestamps on inputs — there is no clock package, section 18.6), accept `context.Context` first, and remain testable without HTTP, a database or a running server. Every state change is applied by one transaction function with expected `db_version`; the decision logic lives in the engine, while SQL execution lives in the persistence adapter.
- **Persistence adapter (`internal/store`, `internal/store/postgres`)** owns pgx, sqlc-generated queries generated from `sqlc.yaml`, embedded migrations, catalog SQL binding and `RunInTx` retry behavior. Consumer packages declare the narrow store ports they need; `store/postgres` implements them (there is no shared `store` ports package; each consumer declares the narrow interface it uses — G-010) and is imported concretely only by `internal/app` and the schema-lifecycle path in `internal/diag`. Migrations are embedded from `internal/store/postgres/migrations`.
- **Background workers (`internal/backgrounds`)** compose domain operations with task queues and store ports using leases and context cancellation. They are idempotent, bounded, observable through the telemetry package and never import transport packages. Feature-specific loops (such as the jobs reaper, worker registry eviction, restore refresh, on-demand scaler, alert evaluator and offload garbage collection) stay with their owning domain package and are wired by `internal/backgrounds` or `internal/app`.
- **Public SDK (`sdk/`)** exports only documented packages; `sdk/internal` holds replay, deterministic scheduling and wire-conversion code that is not part of the public contract. SDK packages use idiomatic Go (`context.Context` first, `Options` structs — functional options only for `local.Start` — typed errors with `errors.Is`/`errors.As`, no panics in public API except the documented `MustX` family, runnable doc examples) and never import `internal/` or the root module. Optional integration packages under `integrations/**` are nested modules that depend only on the core public SDK and their optional third-party dependencies; `sdk/internal` is not part of their contract. `sdk/integrations/adk` is a nested module with its own version line. `sdk/local` is a nested module that composes the root server for T16; it may import root-module packages but is never imported by the root module or core SDK module. `typescript/` and later Tier 3 SDKs (`python/`, `java/` and others) are independent packages with their own toolchains and must speak only the public API protocol.
- **Web UI (`web/`, `internal/gateway/ui`)** builds static assets with Vite into `web/dist`; `web/embed.go` is the sole owner of `//go:embed dist` and exports an `embed.FS`. The gateway UI adapter serves that filesystem; it owns no assets and keeps the local example workbench development-only.
- **Release controller (`deploy/controller`)** is a separate Go module and process. It consumes the public release/build API and Kubernetes APIs; it never imports server `internal/` packages. Its resources, worker-group reconciliation, rollout strategies, rollback/sunset policy, status conditions and ownership behavior follow section 7.25.
- **Parity tooling (`docs/parity/`, `scripts/parity/`)** is documentation and developer tooling only. Source pins and generated inventories live in `docs/parity/`; wrappers under `scripts/parity/` reproduce and verify them without becoming runtime dependencies of the server or SDK.

### 17.2 Dependency rules

The rules below are enforced by `depguard` in `.golangci.yml` and import tests under `test/architecture/`. Dependencies point inward: transport/adapters depend on domain ports, domain depends on abstractions, and only the composition root depends on concrete implementations. Cross-module edges are explicit and acyclic.

| Package | May depend on | Must not depend on |
| --- | --- | --- |
| `cmd/chronos` | `internal/app` only | other `internal/*`, `sdk`, generated or database packages |
| `internal/app` | all `internal/*` application/adapter packages, `gen`, `web` | `sdk` (including nested modules), package-level global state |
| `internal/cli` | service interfaces it declares itself and that `internal/app` implements/adapts, `internal/admin`, `internal/diag`, output/format helpers; `sdk/lint` and `sdk/integrations/check` for `chronos check` only | `internal/store/postgres` directly, engine internals, SQL drivers, other `sdk` packages |
| `internal/diag` | `internal/admin` interfaces, schema-lifecycle helpers, `internal/store/postgres` only for PostgreSQL schema setup/update/create/drop | `internal/gateway`, `internal/backgrounds`, `sdk` |
| `internal/gateway`, `internal/streams` | domain interfaces, `internal/auth`, `telemetry`, `gen`, `web.FS` | `store/postgres`, `backgrounds`, `sdk`, concrete engine state |
| `internal/engine` | `clock`, consumer-owned store ports, pure helpers, `gen` event/command value types | `gateway`, `cli`, `backgrounds`, `store/postgres`, `web`, `sdk`, pgx/sqlc/SQL |
| feature domain packages | `clock`, consumer-declared store port interfaces (declared in the consuming package), other domain packages in an acyclic order | transport, CLI, database driver, `sdk`, global singletons |
| `internal/store/postgres` | pgx, sqlc queries, embedded migrations, `store` types and consumer-declared port types | `gateway`, `cli`, `backgrounds`, `web`, `sdk`, presentation logic |
| `internal/backgrounds` | domain packages, store ports, `clock`, `telemetry` | `gateway`, `cli`, `store/postgres` |
| `internal/compat` | `gen`, gateway/domain contracts | engine mutation, stores, backgrounds, product-facing APIs |
| core `sdk/**` module | standard library, minimal protobuf/wire dependencies, `sdk/internal`, optional extension deps only in nested integration modules | root module, `internal/**`, server, database or gateway packages |
| `sdk/local` nested module | core public SDK packages and root-module server/config/telemetry packages needed for in-process composition | being imported by the root module or core SDK module; presentation logic |
| `sdk/integrations/**` nested modules | core public SDK packages, their own optional third-party dependencies | root module, `internal/**`, other optional integration modules |
| `sdk/integrations/adk` nested module | core public SDK packages, agent framework dependencies | root module, `internal/**` |
| `deploy/controller` | generated/public API clients, Kubernetes libraries | root module `internal/**` |
| `examples` | public SDK packages | root module `internal/**` |
| `test/**` | any package under test as appropriate | production behavior changes or hidden global state |

Additional rules: no import cycles; no generic dumping-ground packages such as `utils`, `common`, `helpers`, `types`, `interfaces` or `models`; no `init()` side effects beyond registration of generated schemas; no global mutable singletons, service locators or dependency-injection frameworks; constructors accept explicit dependencies and narrow interfaces, and interfaces are declared by the consumer that uses them. Nested modules are excluded from the parent module automatically by Go and are listed in `go.work` only for local development. `go work sync` is a local-development convenience only: workspace-rewritten satellite `go.mod` files are never committed as published module truth, and CI builds every module standalone with `GOWORK=off` (section 19). Never hand-edit `go.mod` or `go.sum`: add, upgrade or remove dependencies with `go get`, pin tools with `go get -tool package@version`, manage workspace files with `go work use|sync|edit`, and run `go mod tidy`; commit the generated module changes.

### 17.3 Idiomatic Go and lifecycle conventions

- Use standard Go project layout: commands under `cmd/`, private code under `internal/`, public reusable code only in the SDK modules, and `testdata/` for fixtures. Do not add a root `pkg/` directory unless a package is deliberately supported as a public Go library.
- Keep packages cohesive by feature (`engine`, `releases`, `sessions`, `bridge`) rather than by technical layer (`handlers`, `services`, `models`); package names are short, lower-case and describe what the package provides. Every package has a package comment in `doc.go`; every exported identifier has a Go doc comment; non-obvious behavior has examples or tests.
- Accept `context.Context` as the first parameter and propagate cancellation through every store call, queue poll, long-poll, background loop and provider invocation. Never store a context in a struct; use `errgroup` with bounded concurrency and ensure every goroutine has an owner and termination condition.
- Return errors with context using `fmt.Errorf("...: %w", err)`; define typed/sentinel errors where callers classify failures; never use panic for control flow. Logging is structured with `slog` and never logs payload bodies, credentials or raw secrets.
- Make time and identity deterministic at the edges: server time is database `now()` only, workflow time is event-carried replay time, and IDs are UUIDv7 values generated at the edges — there is no system-clock package or injected Clock interface (section 18.6). Use UTC timestamps in persistence and keep replay paths free of wall-clock, network and randomness dependencies.
- Generated code is isolated: protobuf output under `gen/chronos/v1/` is produced by `buf generate` from `api/` and sqlc output lives under `internal/store/postgres/queries/`; generated files are committed, marked as generated, never hand-edited and checked by CI (`make generate` produces no diff). Protobuf changes pass `buf lint` and `buf breaking` against the previous released tag.
- Tests live next to the code in `_test.go` files; package tests use the external `_test` package where they exercise public behavior, with table-driven tests and subtests. Cross-package conformance scenarios live under `test/conformance/` named by parity row ID, chaos harnesses under `test/torture/`, browser flows under `test/e2e/`, and dependency rules under `test/architecture/`. Race/fuzz/property tests run in `make test`/CI as required by section 15, and the architecture test enforces module boundaries including the nested-module rules above.
- Build, lint and generation are reproducible through `Makefile` and the Nix flake: `make generate`, `make test`, `make lint`, `make conformance`, `make torture`, `make bench`; the canonical lint configuration is `docs/design/golangci.yml` (section 18.1), validated with `golangci-lint config verify`. `scripts/check-naming.sh` runs in CI and before commits. The PRD is `docs/prd/*.md` (source of truth); there is no generated mirror file.
