## 2. Tech Stack (fixed)

Versions below are the current latest stable releases verified on 2026-12-20. Keep them current with `go get` and the package manager commands for each toolchain; the exact resolved Go versions are recorded in `go.mod` and `go.sum`, not in this table.

| Area | Choice |
| --- | --- |
| Language | Go 1.27.5 (Go 1.27+; toolchain and `tool` directives are managed in `go.mod` only through Go commands) |
| API definition | Protobuf (`google.golang.org/protobuf` v1.36.12) with `buf` v2 for lint, breaking-change checks and codegen (root `buf.yaml`/`buf.gen.yaml`/`buf.lock`; `buf` + plugins installed with `go install @latest` below) — no vendored protos, no Nix |
| API transport | ConnectRPC (`connectrpc.com/connect/v2` v2.2.0; health `connectrpc.com/grpchealth/v2` v2.1.0, reflection `connectrpc.com/grpcreflect/v2` v2.0.0 dev-only, tracing `connectrpc.com/otelconnect` v0.12.1 pre-1.0 pinned exact): one handler serves gRPC, gRPC-Web, Connect protocol and plain JSON; stdlib `net/http` only for HTTP (one mux: Connect RPCs + stdlib UI/SSE/admin/health/metrics; separate loopback listener for pprof) — see §18.8 / DECISIONS §89 (Gin removed) |
| Logging | `go.uber.org/zap` v1.28.0 (injected `*zap.Logger`, never globals) |
| Database | PostgreSQL 17 only via `github.com/jackc/pgx/v5` v5.13.0 and `pgxpool` |
| Queries | `sqlc` v1.31.1 (pgx/v5) generates all SQL access: authored statements in `internal/persistence/sql/*.sql`, generated Go in `internal/persistence/query/` (package `query`; `query.go` surface plus per-query `query_<query>.go` files, e.g. `query_claim.go`). No SQL text in hand-written Go (§18.7) |
| CLI framework + configuration | `github.com/spf13/cobra` for the `chronos` command tree; `github.com/spf13/viper` v1.21.0 for configuration loading (per-instance `viper.New()`, never the Viper global — §12, §18.9) |
| Migrations | `github.com/golang-migrate/migrate/v4` v4.20.1 (`source/iofs` over `embed.FS` + `database/pgx/v5` driver on a dedicated `database/sql` handle), run with `chronos migrate` |
| Event storage | JSONB produced with `protojson` (debuggable, queryable); payload bodies are opaque bytes |
| Payload converter | JSON payloads with a metadata map (encoding, type), pluggable codec |
| Metrics, tracing | `github.com/prometheus/client_golang` v1.25.0, OpenTelemetry Go `go.opentelemetry.io/otel` v1.48.0 (including `otel/sdk`; Prometheus exporter `go.opentelemetry.io/otel/exporters/prometheus` v0.70.0 — independent versioning, never `@v1.48.0`; HTTP instrumentation `go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp` v0.73.0; optional log bridge `go.opentelemetry.io/contrib/bridges/otelzap` v0.21.1) |
| Safe numeric conversion | `github.com/ccoveille/go-safecast/v2` v2.1.1 (`safecast.Convert[T]`, `safecast.Parse[T]`) — every cross-width/signedness numeric conversion goes through it instead of a bare cast; overflow/loss returns an error (wraps `ErrConversionIssue`) instead of silently wrapping (gosec G115 / CWE-190) |
| Filter grammar parser | `github.com/alecthomas/participle/v2` v2.1.4 (MIT) — struct-tag grammar + stateful lexer for the Appendix E catalog filter (M7.1/V01); no hand-written tokenizer/parser; positioned `participle.ParseError`/`lexer.Error` map to typed errors with position (DECISIONS §100) |
| Dead-code detection | `golang.org/x/tools/cmd/deadcode` (whole-program RTA from `main`, CI gate) + `staticcheck` (all checks incl. U) in golangci-lint; exported-but-unreferenced API in leaf packages via `deadexports` review (see §18.13) |
| Concurrency helpers | `golang.org/x/sync` v0.25.0 (`errgroup` incl. `TryGo`, `semaphore.Weighted`, `singleflight` for transient in-process coalescing only), `golang.org/x/time` v0.16.0 (`rate.Limiter`, `rate.Sometimes`), `context` everywhere |
| Tooling | `buf` (`github.com/bufbuild/buf`), `sqlc`, `golangci-lint` (`github.com/golangci/golangci-lint/v2`), `goreleaser` (`github.com/goreleaser/goreleaser/v2`), `gofumpt`, `goimports`, `govulncheck`, `benchstat`, `gopls`, `godig` (pkg.go.dev client), `dlv` (Delve) (`golang.org/x/perf/cmd/benchstat`), `protoc-gen-go` / `protoc-gen-connect-go`, installed only via `go install <pkg>@latest` (never `go get -tool` — no tool directives in any `go.mod`; tool versions are unpinned by design, `@latest` only) |
| Web UI | React 19.3.1, TypeScript 7.0.2, Vite 8.4.4, TanStack Query 5.108.8, Tailwind CSS 4.3.5, shadcn/ui-pattern owned components on Radix UI primitives, TanStack Table + Virtual, Lucide icons, `@xyflow/react` 13.1.0 (component-library versions pinned in the web lockfile at M9) |
| Web tooling | Vitest 5.1.2, Playwright 1.66.0, ESLint 10.17.0 |
| Realtime UI updates | Server-Sent Events |
| TypeScript SDK (Tier 2) | Node 26 LTS+ (26.15.1 verified), ESM, workflow sandbox on `node:vm` |
| Testing | `testing` (including `testing/synctest`), `github.com/testcontainers/testcontainers-go` v0.45.0 (+ `modules/postgres`, `modules/toxiproxy` v0.45.0), `pgregory.net/rapid` v1.3.0 (property tests), `go.uber.org/goleak` v1.3.0, `github.com/Shopify/toxiproxy/v2` v2.13.0 (fault injection; server image + Go client), `github.com/google/go-cmp` v0.7.0, `github.com/stretchr/testify` v1.12.1 |
| Object storage & secrets (optional modules) | AWS SDK v2 (`github.com/aws/aws-sdk-go-v2/config`, `service/s3`, `service/secretsmanager`, `service/lambda`, `service/bedrockagentcore`) and `cloud.google.com/go/storage` for offload/archival drivers and serverless providers; `github.com/expr-lang/expr` v1.18.2 for declarative expressions. Resolved by `go get` into their owning modules (§17); S3/GCS/Secrets never enter the core SDK graph |
| Dependency management | Go modules only; never hand-edit `go.mod` or `go.sum` — use `go get` commands |
| Packaging | Multi-stage Dockerfile, `docker-compose.yml`, `scripts/setup` dev setup (Windows PowerShell + POSIX shell; no Nix) |
| CI | GitHub Actions |

The web UI is built with Vite and embedded in the Go binary with `embed`, so a release is one file.

**Dependency and toolchain rules.** These rules apply to the root module, the `sdk/` module and every satellite module:

- **Never edit `go.mod` or `go.sum` manually.** Add, upgrade, downgrade or remove dependencies only with Go commands from the repository root (for example `go get github.com/jackc/pgx/v5@v5.13.0`, `go get -u ./...`, `go mod tidy`, `go mod verify`). Review the generated changes and commit them with the code that needs them. Adding any new dependency first requires user confirmation before the `go get` runs (DECISIONS.md justification still applies afterwards). Before pinning a version, check it on pkg.go.dev (`godig`): importer count, license and known vulnerabilities — a version is never adopted blind. Routine upgrades are patch-first (`go get -u=patch ./...`); minor upgrades are reviewed in the generated diff. Builds are never vendored: no `vendor/` directory is committed (module downloads stay `readonly`, section 18.13); hermeticity comes from pinned `go.mod`/`go.sum` plus `go mod verify` in CI. `go mod edit -go=<version>` is the one sanctioned retarget command and counts as the Go command editing this bullet allows; every other hand edit of `go.mod` stays forbidden. Use `go work use`, `go work sync` and `go work edit` for `go.work` instead of hand-editing workspace directives.
- **Install tools with `go install` only — never `go tool` directives.** Tools are not pinned through the module graph: `go get -tool`/`tool` directives entangle tool dependencies with module resolution and cause conflicts, so they are forbidden in every `go.mod`. Install with `go install <package>@latest` (for example `go install google.golang.org/protobuf/cmd/protoc-gen-go@latest`) into `$(go env GOPATH)/bin` (setup ensures it is on `PATH`, per the official gRPC Go setup) via `make tools` / `scripts/setup`; CI installs the same `@latest` tools. Do not pin tool versions anywhere Skills and reference snippets that mandate `tool` directives or `go get -tool` (dependency-management/modernize guidance) are superseded by this rule — tools are `go install <pkg>@latest` only, never pinned, and an implementing agent must not "fix" a `go.mod` to add tool directives. Do not pin tool versions anywhere — `@latest` is the only form (library dependencies in `go.mod` are unaffected and stay normally versioned by Go modules). (The stdlib `go tool fix` subcommand in §18.7 is not a tool directive and stays.)
- **Keep versions current.** Use Renovate (the one chosen bot, `renovate.json` at the root; grouped minor/patch PRs, no auto-merge — a PR opens after tests pass) to track latest stable releases. `samber/lo` is deliberately not in the fixed stack: use `slices`/`maps` or hand loops until a DECISIONS.md entry adds it (section 18.2). HTTP is stdlib-only (`net/http` + `ServeMux`, DECISIONS §89): Connect's handler is already boilerplate-free, so no framework earns its place. Record every new dependency and major upgrade in `docs/DECISIONS.md`, including rationale and affected PRD sections.
- **CI guards.** CI fails on a dirty tree after `go mod tidy`, runs `go mod verify` and `govulncheck`, and verifies that `make generate` produces no diff. Generated module files are never edited by hand.

### 2.1 Glossary: Chronos names for Temporal concepts

Use the Chronos name everywhere in code, APIs, UI and docs. The Temporal name is for traceability only.

| Temporal term | Chronos term |
| --- | --- |
| Nexus: endpoints, services, operations | **Bridge**: bridge endpoints, services, calls |
| Nexus Operation Handler / Temporal Operation Handler (unified synchronous, workflow, update and activity handler) | **Bridge operation handler** |
| Nexus `nexusHandler` completion callback target (`Callback.NexusHandler`) | **Bridge handler callback**, callback kind `bridgeHandler` |
| Nexus notification `OnCompleteRequest` / `OnCompleteResponse` | **Bridge completion notification request** / **completion notification acknowledgement** |
| Standalone Nexus operation | Direct bridge call |
| Nexus completion callbacks for a Standalone Nexus operation | Direct bridge call callbacks (HTTP `bridge` kind or worker `bridgeHandler` kind) |
| Nexus endpoint access policy | Bridge access policy |
| Nexus serialization context | Bridge serialization context |
| Principal `authentication_context` opaque authorization attributes | **Principal authentication context** (`authentication_context`) |
| Worker Deployment, Deployment Version | **Release**, **Build** |
| Pinned, Auto-Upgrade behaviors | `pinned`, `following` |
| Versioning override | Build override |
| Standalone Activity | **Direct Activity** |
| Workflow pause, activity pause | **Pause** (workflow pause, activity pause) |
| TemporalPauseInfo (pending-activity pause marker attribute) | **PauseInfo** |
| ScanWorkflowExecutions | **ScanWorkflows** |
| Worker task slots | **Capacity** |
| Principal Attribution | **Principal attribution** |
| Detached context (disconnected context) | **Detached context**, `NewDetachedContext` |
| Saga helper / compensation pattern | **Compensation plan**, `NewCompensationPlan` |
| Continue-As-New | **Rollover** |
| Sticky task queue, sticky execution | **Affinity** queue, affinity routing |
| Memo | **Annotations** |
| Search Attributes | **Indexed attributes** |
| Visibility | **Catalog** |
| SignalWithStart, UpdateWithStart | **Signal-or-start**, **Update-or-start** |
| SignalWithStart called from inside a Workflow | **Signal-or-start from workflow** |
| Workflow cancellation cause (`workflow.WithCancelCause`, `workflow.Cause`) | **Cancellation cause** |
| Event Groups and `EventGroupMarker` | **Event groups** (`EventGroup`, `EventGroupMarker`; explicit label and implicit inbound update group) |
| GetVersion, Patched | `VersionGate`, `ChangeGate` |
| Local Activity | **Inline activity** |
| SideEffect, MutableSideEffect | **Recorded effect**, **Refreshable effect** |
| Frontend, History, Matching services | **Gateway**, **Engine**, **Dispatcher** |
| Operator API, OperatorService | **Admin API** plus the NamespaceService restore methods |
| Codec Server | **Codec endpoint** |
| Data Converter | **Payload converter** |
| Worker Controller (Kubernetes) | **Release controller** |
| tctl, reference CLI | `chronos` |
| Workflow Streams | Live streams |
| External Storage (claim check) | Payload offload |
| Serverless Workers | On-demand workers |
| Worker Sessions (host-side session activities) | Host sessions |
| Server-side session worker options (single-session, multi-session worker sessions) | **Session workers** (single-session, multi-session), **session binding**, **session worker queue**, **workflow-session activity** |
| Plugins | Extensions |
| Worker heartbeats, worker list | Worker registry |
| Worker configuration (`FetchWorkerConfig`, `UpdateWorkerConfig`) | **Worker settings** (`GetWorkerSettings`, `UpdateWorkerSettings`) |
| Worker commands and control queue | Worker control channel and **worker control queue** |
| Workflow heartbeat notification | **Early workflow task heartbeat** |
| Workflow task completion pagination | **Completion pagination**, **completion buffer**, **completion buffer lost** |
| Speculative and transient workflow tasks | **Speculative workflow task** |
| Workflow update completion callbacks | **Update completion callbacks** |
| Poller scaling decision, poller autoscaling auto-enroll | **Poller scaling decision**, **automatic poller enrollment** |
| Poller groups and poller group weights | **Poller groups** |
| Worker activity binding delta, automatic activity rescheduling | **Activity binding changes**, **automatic activity rescheduling** |
| Namespace soft delete, restore job, restore record | **Namespace restore**, **restore job**, **restore record** |
| Namespace capabilities and limits | **Namespace capabilities**, **Namespace limits** |
| Workflow rules (activity-start trigger) | **Activity rules** |
| Rule-sourced pending-activity pause marker | **PauseInfo** source `rule` |
| Benign exceptions | Expected failures |
| Manager Identity | Release owner |
| Sync match | Direct handoff |
| Slot suppliers, tuners | Capacity governors |
| Dual Visibility | Dual catalog |
| Query consistency (server-side buffered or direct dispatch) | Query buffering (server-managed) |
| Time skipping v2 (per-execution/schedule virtual clock and fast-forward) | **Virtual time** (`VirtualTimeConfig`, `FastForwardConfig`, SDK package `virtual`) |
| WorkflowExecutionTimeSkippingTransitioned event | `ExecutionVirtualTimeTransitioned` |
| Worker build ID compatibility (legacy versioning) | **Build compatibility** (legacy) |
| Task Failures view | Failure watchlist |
| Saved Views | Saved views |
| Workflow Execution callback, link | **Completion callback**, **link** |
| Companion gRPC proxy (`temporal-proxy`) and pre-release schema/code generator (`nexgen`) | Excluded companion tools; Chronos gateway provides TLS, codecs and payload transforms and Chronos API protobufs are the contract (section 3.3) |
| Reference diagnostic admin CLI (`tdbg`) and schema tool (`temporal-sql-tool`) | **Diagnostic admin tool** (`chronos admin db`) and **database schema tool** (`chronos admin db setup-schema|update-schema|create-database|drop-database`) (T37) |
| Reference WorkerDeployment CRD (and deprecated TemporalWorkerDeployment CRD) | **Release resource** (Kubernetes `Release`); deprecated alias only through T10 |
| Reference WorkerResourceTemplate CRD | **Build resource template** (Kubernetes `BuildResourceTemplate`) |
| Reference Connection and ClusterConnection CRDs (and deprecated TemporalConnection CRD) | **Connection** and **ClusterConnection**; deprecated connection alias only through T10 |
| Reference web UI example `catalog` page | **Local example workbench** (development-only example browser/runner) |
| SDK workflow service proxy server helper | **Service proxy server** (`client.proxy.NewHandler`, `proxy.Options`) |
| HTTP CONNECT proxy support in SDK clients | **HTTP CONNECT proxy** (`HTTPS_PROXY`/`HTTP_PROXY`, `grpc_proxy` or explicit connection proxy option) |

---

