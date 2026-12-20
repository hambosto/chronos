## 17. Repository Structure

The repository is organized as a small multi-module Go workspace. The core Go modules are the private root module (`github.com/hambosto/chronos`, containing the server, CLI and embedded UI), the generated-bindings module `api/` (`github.com/hambosto/chronos/api`, committed `buf generate` output depending only on protobuf/Connect runtimes — imported by both server and SDK so neither imports the other's module), and the public SDK module (`github.com/hambosto/chronos/sdk`), which has minimal dependencies and never imports server packages. Small satellite modules share the repository for runnable examples, the Kubernetes release controller, the framework adapter, the in-process server and optional SDK integrations; `go.work` ties all local modules together for development only and is never part of a published dependency graph.

Go workspace and module rules:

- The root, `api` and core SDK modules are the only modules required to build the server and the standard Go SDK. `api/` contains generated Go only (plus its `go.mod`/`go.sum`), never hand-written code or server/SDK imports; root and SDK depend on it by published version, with `go.work` replacing it locally. Every optional integration under `sdk/integrations/**`, the in-process server at `sdk/local`, and the framework adapter at `sdk/integrations/adk` is a nested Go module with its own `go.mod` and `go.sum`, so optional third-party dependencies never enter the core SDK module graph. Their module paths mirror their directory paths (`github.com/hambosto/chronos/sdk/integrations/...`, `github.com/hambosto/chronos/sdk/local`, `github.com/hambosto/chronos/sdk/integrations/adk`), so public import paths stay stable.
- `sdk/local` composes the root server for the in-process API of section 9.4. It is the only SDK-side module allowed to import root-module packages, and it is never imported by the root module or the core SDK module.
- `examples` is a separate module with a local replace to `../sdk` for development; it is not published. `deploy/controller` is a separate process and module and never imports server `internal/` packages.
- No release tags are cut for any module (rolling release, section 19): there are no `vX.Y.Z`-style module tags (`api/v*`, `sdk/v*` and nested-module tags are retired). Local development uses `go.work` plus local `replace`; consuming a published module means pinning a commit pseudo-version (`go get github.com/hambosto/chronos/sdk@<commit>`), and rolling builds identify themselves by VCS revision (`runtime/debug.ReadBuildInfo`), never a semver.

```
chronos/
├── go.work                       # local dev only (gitignored): root, ./api, ./sdk, nested sdk modules, ./examples, ./deploy/controller
├── go.mod  go.sum                # module github.com/hambosto/chronos (server, CLI, embedded UI)
├── buf.yaml  buf.gen.yaml  # buf v2 workspace: module proto/, lint STANDARD / breaking FILE (no external deps)
├── sqlc.yaml                     # sqlc v2 config (run from root): authored SQL in internal/persistence/postgres/sql/, generated Go in .../queries/
├── cmd/
│   └── chronos/                  # tiny main.go: parse args, call bootstrap.Run, return exit code (no logic)
├── proto/
│   └── chronos/                  # authored .proto only (package chronos; directory matches package; public API, admin and event types)
├── api/                          # own Go module github.com/hambosto/chronos/api: generated Go only, committed
│   ├── go.mod  go.sum
│   └── chronos/                  # buf generate output (protoc-gen-go/-connect-go, managed mode); never hand-edited
├── internal/                       # private server implementation; slices own their state machines end to end
│   ├── bootstrap/                  # composition root ONLY concrete wiring: pool, adapters, errgroup supervision, shutdown
│   ├── configuration/              # Viper (per-instance) loading into one struct tree: flag > env > file, Validate(), secrets handling (no globals)
│   ├── observability/              # zap logger construction, Prometheus registry, OTel setup, readiness probes (injected everywhere)
│   ├── authentication/             # credentials: API keys, JWT/OIDC, mTLS (ports declared by consumers)
│   ├── authorization/              # roles, permissions, claim mapping, namespace access
│   ├── attribution/                # principal attribution values (pure shaping, no I/O)
│   ├── execution/          # pure TransitionFunc(now,state,cmds); files: transition.go, rebuild.go, verify.go (tests)
│   ├── dispatch/               # actor-owned queues (waiter registry), SKIP LOCKED claims, affinity, priority/fairness, queue config
│   ├── scheduling/                 # schedules: spec/action/policies values + per-row claim-fire actor (no leader election)
│   ├── deadline/                   # durable timers/timeouts/retries: per-row claim-apply-delete actor (version-guarded, DB time only)
│   ├── delivery/                   # outbox delivery loops: lease + delete-after-commit (children/signals/callbacks/webhooks)
│   ├── catalog/                    # catalog rows + filter lexer/parser/AST -> parameterized SQL; strongly consistent
│   ├── settings/       # dynamic-config keys/scopes/defaults, reload actor, most-specific resolution
│   ├── registry/             # worker presence, versioned heartbeat state machine, session options
│   ├── control/              # per-worker control queue commands/results + worker settings delivery
│   ├── release/                    # current/ramping routing values, drainage refresh actor, owner rules
│   ├── bridge/                     # endpoint registry, call state machines, circuit-breaker owner (mutex-guarded probe claim)
│   ├── session/              # admission modes (sealed), binding state, dead-worker drain actor
│   ├── completion/       # pagination buffers (bounded maps, admission ratios), typed buffer-lost errors
│   ├── rules/               # filter/predicate matching (pure) + force-scan actor
│   ├── virtual/                # product virtual-time (W29): skew values + transition-event emission (not a clock)
│   ├── jobs/                   # fast-path state machine (SKIP LOCKED, lease, dead-letter)
│   ├── concurrency/           # keyed caps/buckets over dispatch order
│   ├── approval/                   # decision state machine (signal-recorded)
│   ├── declarative/        # definition values + interpreter step loop (pure per step)
│   ├── archiving/                  # per-namespace archive actor + retention sweeps
│   ├── quota/                      # transactional counters + window resets
│   ├── alerting/                   # evaluator actor (30s DB-time tick) + outbox delivery
│   ├── offload/             # driver ports (consumer-declared), claim GC actor, codec pipeline
│   ├── provisioning/               # scaler/provider actors (bounded, permit-before-spawn)
│   ├── restore/           # restore record + refresh job actor (page-checkpointed)
│   ├── stream/                 # workflow-state log values + SSE encoder actor
│   ├── administration/             # cluster/namespace operations (consumer ports; wired by bootstrap)
│   ├── diagnostics/                # T37: read-mostly operator tooling, schema lifecycle (PostgreSQL only)
│   ├── persistence/
│   │   └── postgres/               # pg adapter: sqlc-generated Queries (sql/ authored, queries/ generated), migrations/ DDL; transactions at call sites via WithTx
│   ├── gateway/                    # transport ONLY: files authentication.go, ratelimiting.go, webinterface.go, health.go
│   ├── command/                # transport ONLY: command tree, flags, formatting, completion (consumer interfaces)
│   └── wire/          # T10-only wire translation (reference names allowed only here; no state machines)
├── sdk/                          # module github.com/hambosto/chronos/sdk; public API only
│   ├── go.mod  go.sum
│   ├── client/                   # lazy New(Options) (*Client,error); handle types; wire->Go error mapping boundary
│   ├── worker/                   # New(client,queue,Options) (*Worker,error); poll loops owned; Run(ctx)/Stop()
│   ├── workflow/                 # workflow.Context primitives; dynamic core + generic facades (ExecuteActivityAs[T])
│   ├── activity/                 # heartbeat/info/ErrCompletionPending surface
│   ├── testsuite/                # in-process test environments (synctest bubbles / DB timers per §18.6)
│   ├── interceptor/  converter/  # chain/payload ports (consumer-declared shapes)
│   ├── approval/  jobs/  connectors/  lint/   # X01/X04/X13/X09 public surfaces
│   ├── bridge/  session/  streams/  offload/  virtual/  agent/  # T13-T36/A14/W26/D02/W29/X16 surfaces
│   ├── proxy/                    # leaf package: http.Handler (Connect) over the workflow-service proxy (only SDK pkg importing api/)
│   ├── local/                    # nested module: in-process server (functional options allowed here only)
│   ├── integrations/             # nested modules (otel, agents, secrets/aws, observability/datadog, config/env, system, metrics/tally, tracing/open, check, offload/s3|gcs, lambda, cloud, adk)
│   └── internal/                 # replay engine, single-dispatcher scheduler, wire conversion (never public)
├── typescript/                   # TypeScript SDK (Tier 2); python/, java/ follow in Tier 3
├── web/                          # Vite React app; embed.go owns //go:embed dist next to the assets it serves
├── config/                       # local dev config examples only (not embedded or a runtime default; runtime config is internal/configuration)
├── test/                         # architecture/ (import-boundary tests), conformance/ (by row ID), torture/, e2e/
├── bench/                        # scenario runners invoked by `chronos bench` (CLI only; no HTTP load endpoint)
├── examples/                     # separate module (replace to ../sdk for dev only; never published)
├── testdata/histories/           # recorded replay corpus (+ testdata/fuzz corpora)
├── scripts/                      # check-naming.sh; setup.ps1/setup.sh (@latest tool installs, no Nix); parity/ (README only — implementations in docs/parity/tools/)
├── deploy/                       # Dockerfile, docker-compose.yml, grafana/, fly.toml/render.yaml; controller/ (own module)
├── docs/                         # prd/ (spec source of truth), parity/, api/, img/, ARCHITECTURE DECISIONS GUARANTEES PARITY PARITY_AUDIT BENCHMARKS
├── .github/workflows/            # ci.yml, release.yml, nightly.yml
├── Makefile  .golangci.yml  .goreleaser.yaml  renovate.json  .editorconfig  .gitignore
└── LICENSE (MIT)  README.md  CONTRIBUTING.md  SECURITY.md
```

### 17.1 Module and package responsibilities

- **Composition root (`internal/bootstrap`)** is the only package that constructs concrete infrastructure: pgx pool, PostgreSQL adapter, gateway servers, background workers, embedded UI and CLI wiring. It owns startup ordering, readiness, signal handling, `errgroup` supervision and graceful shutdown; no other package keeps process-wide mutable state or constructs network listeners.
- **CLI (`cmd/chronos`, `internal/command`)** is a thin process entry point and a transport-style adapter. `cmd/chronos` imports only `internal/bootstrap`; `internal/command` contains command declarations, flag validation, human/JSON formatting and shell completion and calls application packages. It does not contain workflow state transitions or SQL. `chronos check` is the only CLI feature allowed to depend on the analyzer packages `sdk/lint` and `sdk/integrations/check`.
- **Diagnostic administration (`internal/diagnostics`, T37)** implements the operator-only `chronos admin db` command behavior: history import/show/describe/rebuild/replicate/delete, refresh-tasks, bridge-state scan, shard/history-host/membership/task-queue diagnostics, dead-letter queue operations, schedule migration/audit/status, delegated batch, release state describe, catalog list/count, payload/task decoding and PostgreSQL schema setup/update/create/drop. It requires system/admin authorization, confirms destructive actions unless `--yes`, redacts secrets from logs, and supports only PostgreSQL. `internal/administration` holds ordinary admin/operator application operations used by the API and CLI.
- **Transport adapters (`internal/gateway`, `internal/stream`, `internal/wire`)** decode and validate transport input, authenticate/authorize, translate to domain calls and encode responses/streams. They depend on domain interfaces, never on concrete persistence or execution internals. `internal/wire` is the only product package allowed to contain reference-platform wire names and is used only by T10 compatibility adapters.
- **Code flow (every request/task follows the same pipeline):** gateway validates + authenticates → engine pure transition (`TransitionFunc(now, state, cmds)` — `now` is the database timestamp, there is no clock parameter) decides events/commands → a call-site transaction (`BeginTx`+`WithTx`) applies them in one Read Committed transaction (canonical lock order §4.2, `pg_notify` inside) → dispatcher claims via `SKIP LOCKED` (LISTEN wakeup + sweep fallback) → worker SDK scheduler (single dispatcher goroutine, §18a.5) replays and collects commands → loop. No step reads application wall-clock; IDs are UUIDv7 values generated at the edges and carried on inputs.
- **Slices (`internal/execution`, `internal/dispatch`, `internal/scheduling`, `internal/deadline`, `internal/delivery`, `internal/catalog`, `internal/settings`, `internal/registry`, `internal/control`, `internal/release`, `internal/bridge`, `internal/session`, `internal/completion`, `internal/rules`, `internal/virtual`, `internal/jobs`, `internal/concurrency`, `internal/approval`, `internal/declarative`, `internal/archiving`, `internal/quota`, `internal/alerting`, `internal/offload`, `internal/provisioning`, `internal/restore`, `internal/stream`)** each own one state machine end to end: pure transition values in, events/commands out, persistence behind consumer-declared ports. Time enters only as database timestamps on inputs (no clock package, §18.6); IDs are stdlib `uuid.UUID` (UUIDv7) values minted with `uuid.NewV7()` directly at the edges by the owning package — there is no Chronos `uuid` package (§18.2). Every slice accepts `context.Context` first, spawns no goroutine it does not own, and is testable without HTTP or a database (fake ports in tests, §18a.10).
- **Persistence adapter (`internal/persistence/postgres`)** owns pgx, sqlc queries from `sqlc.yaml`, embedded migrations, catalog SQL binding (generated queries only) and the transaction rules (§18.7, §18a.6). Consumer slices declare the narrow ports they need (declared in the consuming package, §18.2); `internal/persistence/postgres` implements them and is imported concretely only by `internal/bootstrap` and the schema-lifecycle path in `internal/diagnostics`. Migrations are embedded from `internal/persistence/postgres/migrations`.
- **Actor loops (inside their owning slice, wired by `internal/bootstrap`)** — timers, outbox, schedules, retention/archival, scanners, webhooks, replication, jobs reaper, registry eviction, restore refresh, on-demand scaler, alert evaluator, offload GC — each loop is a single-owner actor: claim-and-apply per row in one call-site transaction, bounded concurrency (permits before spawning, results by index), context-cancellable waits (`time.Timer` stopped on every exit path; DB timers for durable waits), and telemetry through the injected logger/registry. There is no shared background>framework package; loops never import transport packages.
- **Public SDK (`sdk/`)** exports only documented packages; `sdk/internal` holds replay, deterministic scheduling and wire-conversion code that is not part of the public contract. SDK packages use idiomatic Go (`context.Context` first, `Options` structs — functional options only for `local.Start` — typed errors with `errors.Is`/`errors.As`, no panics in public API except the documented `MustX` family, runnable doc examples) and never import `internal/` or the root module. Optional integration packages under `integrations/**` are nested modules that depend only on the core public SDK and their optional third-party dependencies; `sdk/internal` is not part of their contract. `sdk/integrations/adk` is a nested module with its own `go.mod` (no version line — rolling release, section 19). `sdk/local` is a nested module that composes the root server for T16; it may import root-module packages but is never imported by the root module or core SDK module. `typescript/` and later Tier 3 SDKs (`python/`, `java/` and others) are independent packages with their own toolchains and must speak only the public API protocol.
- **Web UI (`web/`, `internal/gateway` (webinterface.go))** builds static assets with Vite into `web/dist`; `web/embed.go` is the sole owner of `//go:embed dist` and exports an `embed.FS`. The gateway UI adapter serves that filesystem; it owns no assets and keeps the local example workbench development-only.
- **Release controller (`deploy/controller`)** is a separate Go module and process. It consumes the public release/build API and Kubernetes APIs; it never imports server `internal/` packages. Its resources, worker-group reconciliation, rollout strategies, rollback/sunset policy, status conditions and ownership behavior follow section 7.25.
- **Parity tooling (`docs/parity/`, `scripts/parity/`)** is documentation and developer tooling only. Source pins and generated inventories live in `docs/parity/`; the canonical tools are `docs/parity/tools/*` (called directly) and reproduce/verify them without becoming runtime dependencies of the server or SDK.

### 17.2 Dependency rules

The rules below are enforced by `depguard` in `.golangci.yml` (§18.13) and import tests under `test/architecture/`. Dependencies point inward: transport depends on slice ports, slices depend on ports/values only, and only the composition root depends on concrete implementations. Cross-module edges are explicit and acyclic; the machine-checkable graph is `docs/audit/dependency-graph.md`.

| Package | May depend on | Must not depend on |
| --- | --- | --- |
| `cmd/chronos` | `internal/bootstrap` only | other `internal/*`, `sdk`, generated or database packages |
| `internal/bootstrap` | all `internal/*` application/adapter packages, `api`, `web` | `sdk` (including nested modules), package-level global state |
| `internal/command` | service interfaces it declares itself and that `internal/bootstrap` implements/adapts, `internal/administration`, `internal/diagnostics`, output/format helpers; `sdk/lint` and `sdk/integrations/check` for `chronos check` only | `internal/persistence/postgres` directly, execution internals, SQL drivers, other `sdk` packages |
| `internal/diagnostics` | `internal/administration` interfaces, schema-lifecycle helpers, `internal/persistence/postgres` only for PostgreSQL schema setup/update/create/drop | `internal/gateway`, actor loops, `sdk` |
| `internal/gateway`, `internal/stream` | domain interfaces, `internal/authentication`, `observability`, `api`, `web.FS` | `internal/persistence/postgres`, actor loops, `sdk`, concrete execution state |
| `internal/execution` (+`transition`/`state`) | consumer-owned store ports, pure helpers, `api` event/command values (no clock package) | `gateway`, `command`, actor loops, `internal/persistence/postgres`, `web`, `sdk`, pgx/sqlc/SQL, `sync`/goroutines |
| feature slices | consumer-declared ports (in the consuming package), other slices in acyclic order (DB timestamps as values; no clock package) | transport, CLI, driver, `sdk`, globals, goroutines they do not own |
| `internal/persistence/postgres` | pgx, sqlc queries, embedded migrations, consumer-declared port types | `gateway`, `command`, actor loops, `web`, `sdk`, presentation logic |
| actor loops (in owning slice) | slice ports, `observability` (waits via DB timers/`time.Timer` in the owning loop only) | `gateway`, `command`, `internal/persistence/postgres` |
| `internal/wire` | `api`, gateway/domain contracts | engine mutation, stores, backgrounds, product-facing APIs |
| core `sdk/**` module | standard library, the `api` module (only `sdk/proxy` and `sdk/internal` import it; never in public signatures), `connectrpc.com/connect/v2` (only in the `sdk/proxy` leaf), `sdk/internal`, optional extension deps only in nested integration modules | root module, `internal/**`, server, database or gateway packages |
| `sdk/local` nested module | core public SDK packages and root-module server/configuration/observability packages needed for in-process composition | being imported by the root module or core SDK module; presentation logic |
| `sdk/integrations/**` nested modules | core public SDK packages, their own optional third-party dependencies | root module, `internal/**`, other optional integration modules |
| `sdk/integrations/adk` nested module | core public SDK packages, agent framework dependencies | root module, `internal/**` |
| `deploy/controller` | `api`/public API clients, Kubernetes libraries | root module `internal/**` |
| `examples` | public SDK packages | root module `internal/**` |
| `test/**` | any package under test as appropriate | production behavior changes or hidden global state |

Additional rules: no import cycles; no generic dumping-ground packages such as `utils`, `common`, `helpers`, `types`, `interfaces` or `models`; no `init()` side effects beyond registration of generated schemas; (the generated-code exemption of section 18.2 — hand-written `init()` registration/binding is banned, recorded deviation from the cli/viper skills); no global mutable singletons, service locators or dependency-injection frameworks; constructors accept explicit dependencies and narrow interfaces, and interfaces are declared by the consumer that uses them. Nested modules are excluded from the parent module automatically by Go and are listed in `go.work` only for local development. `go work sync` is a local-development convenience only: workspace-rewritten satellite `go.mod` files are never committed as published module truth, and CI builds every module standalone with `GOWORK=off` (section 19). Never hand-edit `go.mod` or `go.sum`: add, upgrade or remove dependencies with `go get`, install tools only with `go install package@latest` (never `go get -tool` — no tool directives in any `go.mod`), manage workspace files with `go work use|sync|edit`, and run `go mod tidy`; commit the generated module changes.

### 17.3 Idiomatic Go and lifecycle conventions

- Use standard Go project layout: commands under `cmd/`, private code under `internal/`, public reusable code only in the SDK modules, and `testdata/` for fixtures. Do not add a root `pkg/` directory unless a package is deliberately supported as a public Go library.
- Keep packages cohesive by full concern name (`execution`, `release`, `session`, `bridge`) rather than by technical layer (`handlers`, `services`, `models`); package names are short, lower-case and describe what the package provides. Every package has a package comment in `doc.go`; every exported identifier has a Go doc comment; non-obvious behavior has examples or tests.
- Accept `context.Context` as the first parameter and propagate cancellation through every store call, queue poll, long-poll, background loop and provider invocation. Never store a context in a struct; use `errgroup` with bounded concurrency and ensure every goroutine has an owner and termination condition.
- Return errors with context using `fmt.Errorf("...: %w", err)`; define typed/sentinel errors where callers classify failures; never use panic for control flow. Logging is structured with `zap` (injected `*zap.Logger`, never globals) and never logs payload bodies, credentials or raw secrets.
- Make time and identity deterministic at the edges: server time is database `now()` only, workflow time is event-carried replay time, and IDs are UUIDv7 values generated at the edges — there is no system-clock package or injected Clock interface (section 18.6). Use UTC timestamps in persistence and keep replay paths free of wall-clock, network and randomness dependencies.
- Generated code is isolated and committed. Protobuf (Buf v2 — one workspace at the repository root): `buf.yaml` declares the single module rooted at `proto/` (directory matches `package chronos` — unversioned, no v1/v2 packages) and the lint (STANDARD) / breaking (FILE) policy — there are no external proto dependencies (no `google.api.http` annotations: Connect serves JSON natively, so no googleapis dependency and no `buf.lock` unless a BSR dependency is ever added). `.proto` files carry no language file options: `buf.gen.yaml` managed mode sets `go_package_prefix` to `github.com/hambosto/chronos/api`; `buf generate` runs the two local plugins (`protoc-gen-go`, `protoc-gen-connect-go`, installed with `go install …@latest` into `$(go env GOPATH)/bin` on `PATH`) with `paths=source_relative` into the `api` module — messages in `api/chronos/` (package `chronos`), Connect handlers/clients in the sibling `api/chronos/chronosconnect/` package, per the `protoc-gen-connect-go` layout. `make generate` removes `api/chronos/` before running buf (buf `clean` stays false — `api/` also holds `go.mod`); CI fails on any generated diff or untracked generated file, and runs `buf lint` + `buf breaking` (FILE) against the previous `main` revision. Additional languages (TypeScript in Tier 2, Python/Java in Tier 3) append plugins to the same `buf.gen.yaml` with their own `out:` roots — the `.proto` sources stay language-neutral. Authored SQL lives in `internal/persistence/postgres/sql/*.sql` and its generated Go in `internal/persistence/postgres/queries/` (package `queries`) under the root `sqlc.yaml` (v2) — hand-written Go contains no SQL text (§18.7).
- Tests live next to the code in `_test.go` files; package tests use the external `_test` package where they exercise public behavior, with table-driven tests and subtests. Cross-package conformance scenarios live under `test/conformance/` named by parity row ID, chaos harnesses under `test/torture/`, browser flows under `test/e2e/`, and dependency rules under `test/architecture/`. Race/fuzz/property tests run in `make test`/CI as required by section 15, and the architecture test enforces module boundaries including the nested-module rules above.
- Build, lint and generation are reproducible through the `Makefile` and `scripts/setup` (Windows PowerShell + POSIX shell; no Nix): `make generate`, `make test`, `make lint`, `make conformance`, `make torture`, `make bench`; the canonical lint configuration is the root `.golangci.yml` materialized once from section 18.13 (the `docs/design/golangci.yml` sketch is pre-implementation only. CI specifics (section 19 workflows, to be materialized as `.github/workflows/ci.yml`, `release.yml`, `nightly.yml`): every action pinned to a major version (`@vN`); per-job least-privilege `permissions:`; Go matrix `["1.27", "stable"]` with `fail-fast: false`; unit tests run `-shuffle=on` (tests are order-independent, section 15) under `-race -count=1`; the integration suite runs with `-tags=integration`. Docker images are built but never pushed on PRs (`push: false`) and are Trivy-scanned with SBOM/provenance (section 19). CodeQL is deliberately omitted — `gosec` via golangci-lint is the SAST leg (section 18.13); coverage has no external service (the section 15 gate runs in CI itself); AI-driven PR review in CI is deferred by decision, not yet adopted. and is superseded, never a second CI input), validated with `golangci-lint config verify`. CI additionally runs `go fix -diff ./...` per module and fails on any pending modernization diff (§18.7) — run `go fix ./...` after every Go version bump and commit the result. `scripts/check-naming.sh` runs in CI and before commits. The PRD is `docs/prd/*.md` (source of truth); there is no generated mirror file.
