# PRD: Chronos, a Postgres-native Durable Execution Platform

**Audience:** an autonomous AI coding agent. Build the whole project end to end. Where this document is explicit, follow it exactly. Where it is silent, choose the simplest option that meets the acceptance criteria and record the decision in `docs/DECISIONS.md`.

**Portfolio goal:** a repo a recruiter understands in 30 seconds and an engineer respects after 10 minutes. Every requirement serves one of: correctness, demonstrability, measurability.

**Parity policy (read first).** Chronos targets the full feature set of the open-source reference platform's server, API, CLI, Web UI, Go SDK and language-neutral SDK behaviors as documented in `docs/PARITY_AUDIT.md` and `docs/parity/`: the same programming model (durable workflows rebuilt by replaying an event history, activities, signals, queries, updates, timers, child workflows, schedules, versioning) and the same delivery guarantees. Reading the reference platform's public MIT-licensed source code, API definitions, tests and documentation is permitted for building inventories and understanding exact externally observable behavior. Copying source code, protobuf files, comments, strings, UI assets or branding into this repository is forbidden. Every requirement in this PRD is written in Chronos's own words and names and must be self-contained; never require a reader to consult reference source or documentation to implement it. Chronos claims 100% parity only when every inventory item pinned in `docs/parity/` is mapped, every row in section 3 passes its conformance test, and the final parity audit finds no unmapped feature. Parity ships in three releases (Tier 1 is v0.1.0, Tier 2 is v0.2.0, Tier 3 is v1.0.0) and is tracked row by row in `docs/PARITY.md`.

**Naming policy.** Chronos uses its own names for concepts that are specific or branded in the reference platform (glossary in section 2.1). Generic words such as workflow, activity, timer, signal, query, update, schedule, namespace and task queue are kept. Reference names may appear only in the glossary (`docs/prd/01-tech-stack-and-glossary.md`), `docs/PARITY_AUDIT.md`, `docs/parity/**`, and the wire compatibility layer (T10, `internal/compat/`); short field or enum identifiers in `docs/parity/**` are allowed for traceability. No Chronos API, package, table, event, metric, command or CLI flag may use a reference-branded name; compensation helpers are always a compensation plan. `scripts/check-naming.sh` enforces exactly these locations.

---

## 1. Product Overview

Chronos lets developers write long-running, reliable business logic as ordinary Go code. The code (a *workflow*) runs on the developer's own workers. Chronos persists every step as an append-only event history in PostgreSQL. After a crash, deploy or timeout, the worker re-executes the code deterministically against that history to rebuild its state and carry on. Side effects such as API calls run as *activities* with retries and timeouts. PostgreSQL is the only infrastructure dependency, and one binary runs the server, the API and the embedded web UI.

**One-line pitch:** *"Durable execution with just Postgres: reliable long-running workflows in a single binary, with a live dashboard and a high-throughput jobs API."*

### 1.1 Goals

1. Durable execution through event sourcing and deterministic replay, with every feature in section 3, delivered in three releases.
2. Chronos+ features that the reference platform does not offer (section 3.2).
3. Postgres as the only dependency, with strongly consistent listings (the catalog changes in the same transaction as execution state).
4. Excellent developer experience: single binary, dev mode, test environment with time skipping, determinism linter, scaffolding, clear docs.
5. Proven guarantees: conformance suite, replay corpus, chaos and torture tests, published benchmarks.
6. A live demo, CI, tagged releases, and a README that sells the project in 30 seconds.

### 1.2 Non-goals

- Cassandra, MySQL and Elasticsearch backends (Postgres provides the same capabilities) and managed-cloud-only features (section 3.3).
- Exactly-once activity execution. Activities are at-least-once; workflows are effectively exactly-once through replay.
- Running user code inside the server.
- SDKs for other languages before v1.0.0 (Go is Tier 1, TypeScript Tier 2, the rest Tier 3).

### 1.3 Personas

- **Application developer:** writes workflows and activities in Go, wants simple typed APIs and fast local testing.
- **Operator:** watches executions, debugs failures, resets and replays, manages namespaces, releases and limits.
- **Recruiter or interviewer:** opens the README, sees the demo, reads the architecture and benchmark pages.

---

## 2. Tech Stack (fixed)

Versions below are the current latest stable releases verified on 2026-12-18. Keep them current with `go get` and the package manager commands for each toolchain; the exact resolved Go versions are recorded in `go.mod` and `go.sum`, not in this table.

| Area | Choice |
| --- | --- |
| Language | Go 1.27.4 (Go 1.27+; toolchain and `tool` directives are managed in `go.mod` only through Go commands) |
| API definition | Protobuf (`google.golang.org/protobuf` v1.36.12) with `buf` v1.76.0 for lint, breaking-change checks and codegen |
| API transport | ConnectRPC (`connectrpc.com/connect` v1.21.1): gRPC, gRPC-Web and JSON over HTTP from one definition |
| Database | PostgreSQL 15, 16, 17 via `github.com/jackc/pgx/v5` v5.13.0 and `pgxpool` |
| Queries | `sqlc` v1.31.1 for static queries, hand-written transactional code in `internal/store/postgres` |
| Migrations | `github.com/golang-migrate/migrate/v4` v4.20.1, embedded SQL, run with `chronos migrate` |
| Event storage | JSONB produced with `protojson` (debuggable, queryable); payload bodies are opaque bytes |
| Payload converter | JSON payloads with a metadata map (encoding, type), pluggable codec |
| Logging, metrics, tracing | `log/slog`, `github.com/prometheus/client_golang` v1.25.0, OpenTelemetry Go `go.opentelemetry.io/otel` v1.48.0 (including `otel/sdk`) |
| Concurrency helpers | `golang.org/x/sync` v0.25.0 (`errgroup`), `golang.org/x/time` v0.16.0 (`rate`), `context` everywhere |
| Tooling | `buf` v1.76.0, `sqlc` v1.31.1, `golangci-lint` v2.16.0 (`github.com/golangci/golangci-lint/v2`), `goreleaser` v2.20.6 (`github.com/goreleaser/goreleaser/v2`), `gofumpt` v0.12.0, `goimports` (`golang.org/x/tools` v0.54.0), `govulncheck` (`golang.org/x/vuln` v1.11.0), pinned with `tool` directives |
| Web UI | React 19.3.1, TypeScript 7.0.2, Vite 8.4.4, TanStack Query 5.108.8, Tailwind CSS 4.3.5, `@xyflow/react` 13.1.0 |
| Web tooling | Vitest 5.1.2, Playwright 1.66.0, ESLint 10.17.0 |
| Realtime UI updates | Server-Sent Events |
| TypeScript SDK (Tier 2) | Node 26 LTS+ (26.15.1 verified), ESM, workflow sandbox on `node:vm` |
| Testing | `testing` (including `testing/synctest`), `github.com/testcontainers/testcontainers-go` v0.45.0, `pgregory.net/rapid` v1.3.0 (property tests), `go.uber.org/goleak` v1.3.0, `github.com/Shopify/toxiproxy/v2` v2.13.0 (fault injection), `github.com/google/go-cmp` v0.7.0, `github.com/stretchr/testify` v1.12.1 |
| Dependency management | Go modules only; never hand-edit `go.mod` or `go.sum` — use `go get` commands |
| Packaging | Multi-stage Dockerfile, `docker-compose.yml`, `flake.nix` dev shell |
| CI | GitHub Actions |

The web UI is built with Vite and embedded in the Go binary with `embed`, so a release is one file.

**Dependency and toolchain rules.** These rules apply to the root module, the `sdk/` module and every satellite module:

- **Never edit `go.mod` or `go.sum` manually.** Add, upgrade, downgrade or remove dependencies only with Go commands from the repository root (for example `go get github.com/jackc/pgx/v5@v5.13.0`, `go get -u ./...`, `go mod tidy`, `go mod verify`). Review the generated changes and commit them with the code that needs them. Use `go work use`, `go work sync` and `go work edit` for `go.work` instead of hand-editing workspace directives.
- **Pin every tool through the module graph.** Add or update tools with `go get -tool <package>@<version>` (for example `go get -tool github.com/bufbuild/buf/cmd/buf@v1.76.0`) and run them with `go tool <name>`. Do not depend on globally installed or unversioned binaries.
- **Keep versions current.** Use Renovate or Dependabot (configured to run `go get` and open a PR after tests pass) to track latest stable releases. Record every new dependency and major upgrade in `docs/DECISIONS.md`, including rationale and affected PRD sections.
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
| Principal `auth_context` opaque authorization attributes | **Principal auth context** (`auth_context`) |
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
| Time skipping v2 (per-execution/schedule virtual clock and fast-forward) | **Virtual time** (`VirtualTimeConfig`, `FastForwardConfig`, SDK package `virtualtime`) |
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

## 3. Parity Matrix and Feature Scope

Every row has an ID and is in scope. The tier only sets build order: Tier 1 ships as v0.1.0, Tier 2 as v0.2.0, Tier 3 as v1.0.0. Each row needs at least one conformance test named after its ID (`TestConformance_W06_UpdateValidators`) and a status line in `docs/PARITY.md`, generated from test results and never hand-edited.

### 3.1 Parity rows

| ID | Feature | Tier |
| --- | --- | --- |
| W01 | Start workflow with ID, type, input, task queue, timeouts, annotations, indexed attributes | 1 |
| W02 | ID reuse policy (allow duplicate, allow if last failed, reject) and conflict policy (fail, use existing, terminate existing) | 1 |
| W03 | Deterministic replay from event history and non-determinism detection | 1 |
| W04 | Signals and signal-or-start | 1 |
| W05 | Queries with server-managed buffering or direct dispatch, reject conditions, and a built-in stack trace query | 1 |
| W06 | Updates with validators, wait for accepted or completed | 1 |
| W07 | Durable timers and sleep | 1 |
| W08 | Child workflows, parent close policies, cancellation propagation | 1 |
| W09 | Rollover (finish a run and start a new run with the same ID) with history size and count guards | 1 |
| W10 | Cooperative cancellation and forceful termination | 1 |
| W11 | Recorded effects and refreshable effects | 1 |
| W12 | `VersionGate` and `ChangeGate` markers for evolving workflow code | 1 |
| W13 | Workflow-level retry policy; execution, run and task timeouts | 1 |
| W14 | Annotations and typed indexed attributes, upserted from workflow code | 1 |
| W15 | Reset to a workflow task boundary; history export, import and local replay | 1 |
| W16 | Signal and cancel external workflows | 1 |
| W17 | Cron schedule on start | 2 |
| W18 | Headers and context propagation | 2 |
| W19 | Update-or-start: start the workflow if missing and deliver the update without a transaction; a specified ID conflict policy; deterministic dedupe rules for a retried update ID; the start can persist even when the update is rejected or cannot attach | 3 |
| W20 | Workflow pause and unpause: hold an execution in place during an incident without terminating it | 2 |
| W21 | Start delay | 2 |
| W22 | Option updates on running executions (build override, priority) | 2 |
| W23 | User metadata: static summary and details (Markdown) on workflows, activities and timers | 2 |
| W24 | Links between executions and completion callbacks | 3 |
| W25 | Reset with move to another build | 3 |
| A01 | Activity retry policy (initial interval, backoff, max interval, max attempts, non-retryable error types) | 1 |
| A02 | Four timeouts: schedule-to-start, start-to-close, schedule-to-close, heartbeat | 1 |
| A03 | Heartbeats with details and resume from the last heartbeat | 1 |
| A04 | Async completion by task token | 1 |
| A05 | Activity cancellation via heartbeat; cancellation types (try cancel, wait cancel, abandon) | 1 |
| A06 | Inline activities | 2 |
| A07 | Per-task-queue activity rate limit | 2 |
| A08 | Activity pause and unpause: hold retries and interrupt a heartbeating attempt cooperatively, without a history event; pause counts toward schedule-to-close | 2 |
| A09 | Activity reset: back to attempt 1, keeps heartbeat details and heartbeat history unless cleared, re-arms per-attempt timeouts, discards retry backoff, does not move the schedule-to-close deadline, unpauses unless asked to stay paused, no history event | 2 |
| A10 | Activity option updates (timeouts, retry policy, task queue) on a paused or waiting activity (immediate) or a running activity (next attempt); schedule-to-close deadline changes immediately; no history event | 2 |
| A11 | Direct Activities: top-level durable activity executions with their own ID and no event history (start, execute, list, count, describe with long-poll and optional input/outcome/heartbeat/last-failure/callbacks, result with run ID and serialization context, cancel, terminate, delete, pause, unpause, reset, update options), separate ID space, conflict policies fail or use existing with attach-on-conflict options, start delay, completion callbacks, links and eager first task | 2 |
| A12 | Manual complete and fail of an activity by ID from the CLI and API | 2 |
| Q01 | Long-poll task queues for workflow and activity tasks | 1 |
| Q02 | Describe task queue (pollers, backlog) | 1 |
| Q03 | Affinity queues and workflow cache | 2 |
| Q04 | Direct handoff fast path | 2 |
| Q05 | Releases and builds: current and ramping builds (hash-based split, 100% does not make current), `pinned` and `following` behaviors, build override (`pinned`, `one_time`, `following`, `unspecified`), drain status refreshed from open pinned work, 100-build limit with oldest-drained garbage collection, poller and task-queue checks, build metadata, reachability | 2 |
| Q06 | Task queue partitioning | 3 |
| Q07 | Task priority: priority key 1 to 5 (lower runs first, default 3) on workflows, activities and schedules | 2 |
| Q08 | Task fairness: fairness key (up to 64 bytes) with weight 0.001 to 1000 | 2 |
| Q09 | Move `pinned` workflows to a new build through rollover | 3 |
| N01 | Namespaces with retention and isolation | 1 |
| N02 | Role and namespace-scoped authorization model (`read`, `write`, `worker`, `admin` permissions and a system role); Chronos API keys use the same model as a local credential convenience (the reference self-hosted server authenticates with JWT/OIDC or mTLS) | 1 |
| N03 | JWT and OIDC authentication | 2 |
| N04 | mTLS for client and inter-service connections | 3 |
| N05 | Archival of closed histories and catalog records to a blob store (filesystem, S3-compatible, GCS) with read APIs | 3 |
| N06 | Pluggable authorizer and claim mapper interfaces | 2 |
| N07 | Global namespaces with failover and failback | 3 |
| V01 | List and count with a SQL-like filter language, ordering and pagination | 1 |
| V02 | Custom typed indexed attributes (Keyword, Text, Int, Double, Bool, Datetime, KeywordList) | 1 |
| V03 | Batch operations (terminate, cancel, signal, reset, delete, activity operations) | 2 |
| V04 | Count with `GROUP BY ExecutionStatus` returning approximate counts per status (the only groupable attribute) | 2 |
| V05 | Catalog compatibility APIs: `ScanWorkflows` plus legacy `ListOpenWorkflows` and `ListClosedWorkflows`, sharing the catalog filter grammar, keyset pagination and 1,000-row page cap | 2 |
| S01 | Schedules with cron and interval specs, pause, trigger, delete | 1 |
| S02 | Calendar specs, exclusions, jitter, time zones | 2 |
| S03 | Overlap policies and catch-up window | 2 |
| S04 | Backfill, update, describe with upcoming actions | 2 |
| D01 | Dynamic configuration: live-reloadable settings with namespace and task queue overrides | 2 |
| L01 | Per-namespace and per-API rate limits at the gateway | 2 |
| L02 | System limits with warning and error thresholds (payload size, history size and count, pending activities, children, signals, cancel requests, signals per execution) | 1 |
| T01 | Web UI | 1 |
| T02 | CLI | 1 |
| T03 | Dev mode (`chronos dev`) | 1 |
| T04 | Go SDK test environment with time skipping | 1 |
| T05 | Replayer for recorded histories | 1 |
| T06 | Prometheus metrics and OpenTelemetry tracing | 1 |
| T07 | Interceptors | 2 |
| T08 | Payload converter, payload codec (encryption), codec endpoint for the UI | 2 |
| T09 | TypeScript SDK | 2 |
| T10 | Reference-platform gRPC wire compatibility (official reference SDKs connect unchanged) | 3 |
| T11 | Multi-cluster replication with failover and failback | 3 |
| T12 | Shard ownership leases for horizontal engine scaling | 3 |
| T13 | Bridge: endpoint registry, services, synchronous and asynchronous calls, completion callbacks, cross-namespace and cross-cluster calls | 3 |
| T14 | Direct bridge calls started by a client without a caller workflow | 3 |
| T15 | On-demand workers: the server starts workers through compute providers (AWS Lambda, Google Cloud Run worker pools, Modal, AWS Bedrock AgentCore) when tasks are waiting and no worker is polling, with scaler settings and scaling-group region selection, plus a Kubernetes release controller with `Release`, `BuildResourceTemplate`, `Connection` and `ClusterConnection` resources, worker groups, rollout strategies and gates, rollback detection, sunset, ownership transfer and conditions (legacy resource aliases only through T10) | 3 |
| T16 | Embedded server mode: run Chronos in-process as a Go library for tests and local development | 2 |
| T17 | SDK metrics emission with StatsD and OpenMetrics output | 2 |
| T18 | Worker tuning: resource-based capacity governors and poller autoscaling | 2 |
| T19 | Dynamic (catch-all) workflows, activities, and signal, query and update handlers | 2 |
| T20 | Cancellation scopes, detached contexts, wait conditions, unfinished handler detection and warnings | 2 |
| T21 | Admin API: cluster info and remote cluster list, namespace operations, bridge endpoint management | 2 |
| T22 | Versioned schema migrations and rolling server upgrades, one minor version at a time | 2 |
| T23 | Python SDK | 3 |
| T24 | Java SDK | 3 |
| T25 | .NET, PHP, Ruby and Rust SDKs | 3 |
| T26 | CLI command groups mirroring the reference CLI's coverage (activity, batch, config, env, admin, schedule, server, task-queue, worker, workflow, bridge) | 2 |
| T27 | Web UI pages for releases, direct activities, bridge, archival, and namespace replication status | 2 |
| W26 | Live streams: a durable, offset-addressed event channel hosted by a workflow. The workflow, its activities and external clients publish to topics, and subscribers long-poll from their own offset, with batched publishing, deduplication, truncation and rollover carry-over | 2 |
| W27 | Reset options: re-apply signals or updates after the reset point (all, signals only, none, with exclusions) and batch reset by first workflow task, last workflow task, last rollover, or build | 2 |
| W28 | Activity rules: namespace-scoped rules with a restricted workflow filter, an activity-start/retry predicate and an activity-pause action; create, describe, delete, list and trigger, optional expiration, force-scan batch evaluation, a 10-rule default limit and no history event | 2 |
| W29 | Virtual time: per-execution and per-schedule virtual clocks with enable/disable, bounded fast-forward and polling, skip limits, propagation to children and schedules, virtual-time options updates, schedule integration and timeout/reset behavior | 2 |
| W30 | Update completion callbacks: attach callbacks to an update request, validate aggregate callback limits across pending and in-flight updates, attach on acceptance or request-ID attachment, and deliver callbacks on completion, rejection or workflow close/rollover | 3 |
| W31 | Speculative workflow tasks: in-memory workflow tasks created for idle workflows (including update-only admission), conversion to normal persisted tasks when needed, discard with history-pointer reset, event inclusion rules and timeout limits | 2 |
| W32 | Event groups: attach explicit labeled or unlabeled event group markers to workflow commands through context or per-command options, emit an implicit inbound group for update handlers, merge nested groups additively with first-ID-wins semantics, and carry markers on resulting history events for UI grouping | 2 |
| W33 | Signal-or-start from workflow: a workflow-side signal-or-start call that creates or signals the target workflow atomically, propagates links and request IDs, deduplicates retries, and records inbound signal request IDs for request-ID link resolution | 2 |
| A13 | Expected failures: activity errors marked as expected are excluded from error metrics and error logs | 2 |
| A14 | Host sessions: pin a series of activities to the same worker host, with a creation limit and host failure detection | 2 |
| Q10 | Worker registry and heartbeat protocol: workers report heartbeats every 60 seconds (configurable, 1s–60s or disabled) with liveness, bindings, configuration and unacknowledged binding-change operations; durable heartbeat state, acknowledgement tokens, version/duplicate/out-of-order handling, lease timeout overrides and group runs; list, describe and count workers by instance key, task queue, build, release and status; entries expire after 5 minutes without a heartbeat | 2 |
| Q11 | Release owner: an identity with the exclusive right to change a release, so controllers and people do not conflict | 2 |
| D02 | Payload offload: payloads above a size threshold (default 256 KiB) are stored in a blob store (S3-compatible, Google Cloud Storage, filesystem) through pluggable drivers, leaving a reference in history | 2 |
| T28 | Extensions: a mechanism that packages interceptors, payload converters and worker options for reuse | 2 |
| T29 | Catalog migration: dual-write and backfill when moving the catalog to a new schema or store | 3 |
| T30 | Graceful worker shutdown: a worker announces shutdown so the server stops dispatching to it and redelivers in-flight tasks quickly | 2 |
| Q12 | Task queue configuration: per-task-queue rate limit with reason, default fairness-key rate limit with reason, and per-key fairness weight overrides (up to 1,000 keys) with get and set APIs, CLI, and dynamic config fallbacks | 2 |
| Q13 | Eager task start: hand a workflow task or activity task directly to a local worker in the poll response when that worker can take it, bypassing the queue, with queue fallback; eager start ignores build pinning | 2 |
| Q14 | Worker settings: fetch and update a single worker's workflow cache size and poller behavior (simple or autoscaling pollers) through the worker control channel with partial field-mask updates | 2 |
| Q15 | Session workers: single-session and multi-session worker admission, session binding and durability across restarts and history rebuild, exclusive single-session binding, dead-worker queue drain and unbind, session queue limits, and workflow-session activity placement | 2 |
| Q16 | Completion pagination: split large workflow-task completions into ordered intermediate pages and a final page with validation, typed buffer-lost errors, per-workflow/process/namespace memory limits, metrics and SDK packing/retry rules | 2 |
| Q17 | Early workflow task heartbeat: best-effort worker notification over the worker control channel when the first eligible buffered event or admitted update arrives for a started workflow task, with rollout percentage, dispatch timeout, trigger attribution and SDK handling | 2 |
| Q18 | Poller scaling and poller groups: worker poller pool reporting, server scaling decisions with hold/rate-limit/backlog/ratio rules and metrics, automatic poller enrollment, and versioned weighted poller-group snapshots | 2 |
| N08 | Principal attribution: record the authenticated principal (type and name at write time) on workflow events and on Direct Activity state (started by, last worker, closed by), separate from client-supplied identity, with per-namespace enable flags | 2 |
| N09 | Namespace soft delete and restore: gate soft delete behind a flag; stop execution progress, discard non-exempt tasks and cancel pollers without deleting data; restore across replication clusters, wait for convergence, run a restore job that refreshes every execution on every cluster, mark completion/failure, and expose restore progress/ETA | 3 |
| T31 | Direct bridge call callbacks: attach one or more completion callbacks to a Direct bridge call (directly or by starting with an existing call), deliver result or failure to a handler in the same namespace after the call closes, with retry until success or retention, bounded source context and total callback size | 3 |
| T32 | Bridge access control and serialization context: per-endpoint caller namespace allowlist (default deny) and a context carrying endpoint, service and operation to payload converters, codecs and failure converters for bridge payloads, stored with executions and returned to late readers | 3 |
| T33 | Extensions and integration packages: one registration call bundles interceptors, context propagators, payload converters, codecs and definitions; ship an OpenTelemetry v2 extension and a framework-neutral AI agent adapter usable by any model or agent library | 2 |
| T34 | AI and agent framework integration packages: a plugin contract registers model, model-context-protocol and agent-to-agent tools as activities at worker start, keeps credentials and live clients worker-side, gives workflow code deterministic proxies, disables model-library retries so the workflow retry policy is the sole retry source, and ships a Google ADK Go adapter | 2 |
| T35 | Bridge operation handler: one handler contract backs a bridge operation synchronously or with at most one asynchronous backing workflow, workflow update, update-or-start, or Direct Activity; a bridge-aware client propagates links and request IDs, supports synchronous messaging (queries, signals and signal-or-start), dynamic fallback handlers, cancellation callbacks and server-version-gated behavior | 3 |
| T36 | Bridge handler callback contract: callback operations of kind `bridgeHandler` are registered as ordinary bridge operations on workers in the source call's namespace and receive a completion notification request (success or failure plus source context) and return an empty acknowledgement, with a 10-second deadline, at-least-once idempotent delivery, callback links, and capability/config gating | 3 |
| T37 | Diagnostic admin tools: low-level execution history show/describe/import/rebuild/replicate/delete/refresh-tasks, shard/history-host/membership/task-queue diagnostics, DLQ read/purge/merge/list and job describe/cancel, schedule migration/audit/status, delegated batch operations, release state describe, catalog list/count, bridge state scan, proto/base64/task payload decode, and PostgreSQL schema tool setup/update/create/drop database commands | 2 |

Rows T23 to T25 are satisfied either by native Chronos SDKs or by T10 passing a smoke suite with the official reference SDK of that language. Record which in `docs/PARITY.md`.

### 3.2 Chronos+ (beyond the reference platform)

| ID | Feature | Tier |
| --- | --- | --- |
| X01 | **Jobs fast path:** fire-and-forget jobs with no event history (priority, delay, unique keys, retries, dead-letter queue) for 10x workflow throughput, visible in the same UI | 1 |
| X02 | **Concurrency groups:** keyed concurrency caps and rate limits (for example one running workflow per customer, 10 starts per second per tenant), built on the fairness scheduler | 1 |
| X03 | **Declarative workflows:** YAML or JSON definitions run by a built-in interpreter worker, including a built-in HTTP step, so non-Go teams can use the engine | 1 |
| X04 | **Approvals:** first-class human-in-the-loop primitive in the SDK, with approve and reject buttons and an audit trail in the UI | 1 |
| X05 | **Triggers:** inbound webhooks (HMAC verified) that start or signal workflows, outbound webhooks on workflow events with retries | 2 |
| X06 | **Visual debugging:** timeline waterfall, child workflow tree, replay stepper that scrubs through events, diff of two executions | 1 |
| X07 | **Strongly consistent catalog:** listings update in the same transaction as state changes | 1 |
| X08 | **Time-skipping dev server:** `chronos dev --skip-time` fast-forwards timers for demos and tests | 2 |
| X09 | **Determinism linter:** `chronos check` static analyzer flagging `time.Now`, `math/rand`, raw goroutines and map iteration in workflow code | 2 |
| X10 | **Alert rules:** notify a webhook or Slack when a workflow runs longer than X or a failure rate exceeds Y | 3 |
| X11 | **Scaffolding:** `chronos new` generates a ready-to-run service (Go or TypeScript) with a workflow, an activity, tests and a Dockerfile | 2 |
| X12 | **Deadlines and SLAs:** workflow-level deadlines with automatic escalation (signal, webhook or priority bump) | 2 |
| X13 | **Connector library:** ready-made activities for HTTP, Postgres SQL, S3-compatible storage, SMTP email and Slack, with retries, timeouts and secret handling | 2 |
| X14 | **Quotas and metering:** per-namespace quotas and usage metering (actions, storage, concurrent executions) with an API and dashboard | 2 |
| X15 | **Config as code:** `chronos apply -f` reconciles namespaces, queues, schedules, concurrency groups, triggers and declarative definitions from files | 2 |
| X16 | AI agent toolkit: durable agent loops with live-streamed model output, tool-call activities with retries, human approval gates, token and cost budgets per run, and a replayable transcript | 2 |

### 3.3 What 100% means, the audit, and exclusions

**Definition.** 100% parity means every row in sections 3.1 passes its conformance test and the latest parity audit has no unmapped feature.

**Audit procedure (run in M0, again before M14, and again before tagging v1.0.0).** Fetch the current reference documentation index and the pages it links for: SDK feature guides, the CLI command reference, the server API reference and protobuf definitions, the events reference, the self-hosted guide, the platform defaults and limits page, the cross-namespace (bridge) documentation, and the release notes. List every feature, CLI command, API method, event type, command type, setting and limit. Map each one to a matrix row. For anything unmapped, add a row with a conformance stub and record the item, its source URL and the date in `docs/PARITY_AUDIT.md`. An unmapped item blocks the release.

**Baseline audit.** This PRD was reconciled on 2026-12-16 against the reference platform's public documentation for why the platform exists, its job queue and Direct Activities, CLI command reference, events reference, self-hosted guide and self-hosted cross-namespace calls. Source URLs and page mappings are recorded in `docs/PARITY_AUDIT.md` and `docs/parity/`. The agent's first audit supersedes this baseline. Anything the reference platform ships after the audit date is not covered until the next audit, and the README states the date of the last audit.

**Second audit pass (2026-12-17).** Reconciled against the full documentation index (`llms.txt`), the events, commands, workflow task errors and indexed attribute references, the self-hosted defaults page, the CLI workflow, admin and worker references, and the Live Streams, Payload Offload and On-Demand Workers pages. It added rows W26, W27, A13, A14, Q10, Q11, D02, T28 to T30 and X16, extended T15 and T25, corrected the update event model, and produced Appendices A to J, which hold the concrete limits, defaults, catalogs and grammars that the agent must implement.

**API and proto reconciliation pass (2026-12-17).** Reconciled the open-source service contract, public protobuf API, reference server source behavior and Go SDK source cloned into local scratch storage, alongside the cached public documentation. The audit now accounts for all 123 service RPCs of the current API definition and their Chronos mappings, and resolved the previous unverified list from source constants and handlers: query dispatch buffering and reject behavior (no client-selectable eventual/strong mode); default values for callbacks (32 per workflow), release builds (100), fairness (disabled), workflow pause (disabled), worker heartbeats and worker commands (enabled), worker registry eviction (5-minute TTL, 1-minute scan, 1-minute minimum age, 1,000,000 entries), virtual time (both flags disabled, 200 skips per session, 10-year accumulated cap), standalone activity flags and bridge limits (self-hosted schedule-to-close default unlimited); worker session defaults; schedule update field replacement, optional conflict token, 7-day idle auto-deletion and CLI behavior; archival deletion after successful archive; archived listing and history APIs; the metadata query mapping; callback SDK support; Cloud Run flag surfaces; unified activity operations; Direct Activity callbacks, links, conflict attach options and eager execution; open-source activity rules and worker settings RPCs (API contract implemented by Chronos even where the reference handlers currently return unimplemented); and virtual time semantics. It added rows W28, W29 and Q14 and corrected the affected rows, semantics, API catalog, appendices, audit mapping and decisions. The full source list, mapping, remaining discrepancies and change log are in `docs/PARITY_AUDIT.md`.

**Current-main source reconciliation pass (2026-12-17).** Re-read the current reference server, public API protobuf, Go SDK and CLI source for features added after the baseline audit: namespace soft delete and restore jobs, server-side session workers (single-session, multi-session and workflow-session activity placement), workflow update completion callbacks, workflow task completion pagination, early workflow task heartbeats, speculative workflow tasks, poller scaling decisions, automatic poller enrollment, weighted poller groups, activity binding deltas with automatic activity rescheduling, worker registry session/binding fields, worker control commands and namespace capabilities and limits. It added the 15-method reference operator service mapping (all 123 WorkflowService RPCs and all 15 OperatorService RPCs have a Chronos mapping, 138 total) and rows W30, W31, Q15, Q16, Q17, Q18 and N09. It also records reference server/SDK gaps where the API contract exists but the reference implementation is partial (session-worker and early-heartbeat Go SDK support, update-callback Go public API, durable activity binding state and automatic rescheduling, worker settings and activity-rule triggers) and defines the Chronos behavior. At the end of that pass section 3.1 had 119 parity rows (35 Tier 1, 62 Tier 2, 22 Tier 3) and with the 16 Chronos+ rows the matrix had 135 tracked rows (41/71/23); the unified bridge handler pass below updates the current totals. Sources, mappings, discrepancies and the change log are in `docs/PARITY_AUDIT.md`.

**Unified bridge handler, event group and configuration pass (2026-12-17).** Re-read the 830-page documentation snapshot and the public reference server, Go SDK, API and CLI repositories. It added rows W32 (event groups), W33 (signal-or-start from workflow), T35 (bridge operation handler) and T36 (bridge handler completion callbacks). It corrected the bridge serialization context table and endpoint-edit warnings, Direct call limitations and delete availability, shared/nullable principal `auth_context`, UI configuration semantics (including that `refreshInterval` is the configuration reload interval, not a data refresh interval), server and client configuration/option names, and service/SDK metric failure reasons; it expanded the Go SDK API surface for cancellation causes, versioning preferences and overrides, event groups, workflow-side signal-or-start, read-only execution, deterministic random streams, local variables, worker eager-execution/poller options, payload codecs and external storage, bridge link converters and standalone activity handles, and recorded that the reference Go SDK now exposes experimental completion notification types while the standalone-callback documentation still says Go and Java are unsupported. It excluded the separate companion gRPC proxy and pre-release schema/code-generator tools. Section 3.1 now has 123 parity rows (35 Tier 1, 64 Tier 2, 24 Tier 3) and with the 16 Chronos+ rows the matrix has 139 tracked rows (41/73/25). Sources, mappings, discrepancies and the change log are in `docs/PARITY_AUDIT.md`.

**Fourth audit pass (2026-12-17).** Reconciled the remaining CLI, indexed-attribute, release/build, authentication, payload-offload and metric references. It split service request-rate limits from persistence query-rate limits, corrected schedule action workflow-ID composition, activity CLI targeting (cancel, terminate, delete, describe, list, count and result target Direct Activities only; complete and fail target both), activity-operation flags, release/build inheritance and lazy target-build refresh, the payload-offload threshold rule (`0` means the 256 KiB default; `1` offloads every payload), the reference callback SDK support statement and the `N02` authorization mapping. It added the pending-activity `PauseInfo` attribute and glossary entry, rows V05 and T34, the deleted-build and build-compute-config rules, missing CLI flags and config keys, and completed the event, command, failure-cause, metric and UI reference mappings. This paragraph supersedes the earlier pass narratives for those items; the full source list, mapping, unverified items and change log are in `docs/PARITY_AUDIT.md`.

**Third audit pass (2026-12-17).** Reconciled against the full cached documentation set (830 pages), including events, commands, failures, workflow task errors, the indexed attribute and list filter references, dynamic configuration, self-hosted defaults, security, archival, multi-cluster replication, catalog and dual-catalog setup, principal attribution, live streams, payload offload, Direct Activities, activity operations, workflow pause, releases and builds, on-demand workers, the Bridge (endpoint registry, operations, security, direct calls and callbacks, Direct Activities), the CLI references for workflow, activity, schedule, batch, task-queue, admin, bridge/endpoint, worker, config, env and server, the Go SDK guides for message passing, cancellation, child workflows, schedules, timers, testing, interceptors, sessions, worker tuning, on-demand workers, async activities, expected failures, payload offload, live streams and the Google ADK integration, and the self-hosted embedded server, upgrade, multi-cluster, archival and security guides. It added rows Q12, Q13, N08, T31, T32 and T33; corrected the pause, activity operation, Direct Activity, update-or-start, schedule, archival, release, bridge, retention, catalog, event, command, failure-cause, UI and CLI sections against the sources; and populated the appendices with the verified values. A verification pass then rechecked the numeric limits, rate limits, on-demand provider defaults, activity operations, workflow pause, schedule rules and SDK names, and renamed the remaining reference-derived helper names to Chronos names (including compensation plan). The source list, mapping table, unverified items and list of changes are in `docs/PARITY_AUDIT.md`.

**Source-complete inventory and specification pass (2026-12-18).** Re-read and pinned the public API, server, CLI, Web UI, UI server, Go SDK, core SDK, cross-SDK feature suite, bridge specification, deployment charts, samples, load generator, release controller and other SDK repositories at the versions in `docs/parity/SOURCES.md`, plus an 834-page documentation snapshot. All 19 parity inventories under `docs/parity/` were regenerated with exact source paths/lines, source versions, Chronos names, PRD locations and statuses; every row is mapped or carries an exclusion/justification and no row is unverified. The complete inventory now has 27,640 rows: 26,262 covered, 52 added, 449 corrected, 489 excluded, 388 internal-only and 0 unverified, with a generated evidence row for all 140 parity rows and Appendices A-J and an independent pinned-source rescan reporting zero unmapped items. The pass added row T37 (diagnostic admin tools) and corrected T15/T01, worker-controller resources and rollout semantics, CLI v1.11.0 scaling-group region selection/provider output and deprecated legacy aliases, Go SDK service proxy server/HTTP CONNECT proxy behavior, UI local example workbench/informational agents page, system attributes `ParentRunId`/`RootRunId`/`ExternalPayloadCount`/`ExternalPayloadSizeBytes`/`BatchNamespace` and reserved internal names, failure causes, event/command enum compatibility notes, and the complete dynamic-configuration and metric reference tables. Section 3.1 now has **124** parity rows (35 Tier 1, 65 Tier 2, 24 Tier 3); with the 16 Chronos+ rows the matrix has **140** tracked rows (41 Tier 1, 74 Tier 2, 25 Tier 3). No managed-cloud or non-PostgreSQL feature was added; excluded inventory rows record the reason in `docs/parity/*.csv` and `docs/PARITY_AUDIT.md`.

**Explicit exclusions (not part of the open-source server).**

- Managed-cloud-only features: cloud account and user management, billing and action metering, cloud-level SSO/SAML management for the managed service itself, the cloud operations API, and the managed-service command group. OIDC login to the Chronos web UI and JWT/OIDC authentication on the Chronos API are in scope (N03, T27).
- Non-Postgres storage backends (Cassandra, MySQL and SQLite persistence, Elasticsearch and OpenSearch listing indexes). Chronos provides the same capabilities, including advanced listing and search, on Postgres; the dual-catalog settings are implemented for Postgres-to-Postgres migration (T29).
- Cloud-only limits that depend on managed infrastructure (for example account-level quotas and managed worker-controller pooling). The equivalent self-hosted settings are implemented as documented in Appendices A and B.
- Separate companion tools that are not part of the open-source server or Go SDK: the reference gRPC proxy (a standalone proxying service for namespace translation, transport TLS and payload transforms) and the pre-release schema/code-generator tool. Chronos provides gateway TLS, codecs and payload transforms natively and generates its own API bindings from its protobuf contract.
- Managed-cloud-only UI mode and configuration keys whose only purpose is hosting the reference managed web experience; self-hosted UI configuration and OIDC login remain in scope.
- The reference platform's name, logos and trademarks, except in factual comparison text.

---

## 4. Architecture

```
 Clients / CLI / Web UI              Workers (Go SDK, TS SDK, declarative runner)
        |  Connect: gRPC or JSON               ^  long-poll workflow tasks and activity tasks
        v                                      |
+--------------------------------------------------------------------+
|                           chronos server                            |
|  Gateway         Engine             Dispatcher      Background      |
|  auth, routing,  state machine,     task queues,    timers, outbox, |
|  rate limits,    event append,      pollers,        retention,      |
|  validation      CAS, outbox        affinity        schedules, jobs |
+---------------------------------+-----------------------------------+
                                  |  SQL, LISTEN/NOTIFY, advisory locks
                                  v
                           PostgreSQL 15+
```

**Services** (one binary; `chronos server --services=gateway,engine,dispatcher,background`, default `all`):

1. **Gateway:** stateless API front door. Authenticates, authorizes by namespace and role, validates requests, enforces rate limits, serves the UI and the SSE stream.
2. **Engine:** owns the workflow state machine. Applies commands, appends events, updates mutable state, schedules tasks. Per-execution consistency comes from a row lock plus optimistic concurrency on `db_version`.
3. **Dispatcher:** task queues. Pollers long-poll, and tasks are claimed with `FOR UPDATE SKIP LOCKED`. `LISTEN/NOTIFY` on one dedicated long-lived connection per process (reconnect + resubscribe on loss) wakes pollers instantly; a periodic claim sweep is the fallback if a notification is missed.
4. **Background:** timer processor, outbox processor (child starts, external signals, parent notifications, bridge calls), schedule engine, retention pruner, archiver, jobs reaper, webhook dispatcher, replication pull loops. Loops claim work with `SKIP LOCKED`, so any replica may process any row and correctness comes from the claim transaction, not from leader election. Where a true singleton is required (schema migrations; future shard leases), the holder takes a session-level advisory lock on one dedicated, non-pooled connection and fails closed — exiting and re-acquiring — if that connection dies (section 18).

Tier 1 uses no shard ownership: any replica may process any task because every task claim is a single `SKIP LOCKED` statement and every state change is a single transaction. Shard ownership leases (T12) arrive in Tier 3.

### 4.1 Invariants (write tests for each)

- **I1:** history is append-only and event IDs are dense (1, 2, 3, ...) per run.
- **I2:** every state change is one database transaction that appends events, updates mutable state, inserts tasks and updates the catalog together (transactional outbox, no dual writes).
- **I3:** at most one workflow task is outstanding per execution.
- **I4:** the commands from one workflow task are applied atomically and in order.
- **I5:** activities are at-least-once; replaying a workflow never re-runs a completed activity.
- **I6:** every completion carries a task token (namespace, workflow ID, run ID, scheduled event ID, attempt). A stale or mismatched token is rejected with a precondition error, so a zombie worker cannot corrupt state.
- **I7:** closed executions are immutable except for retention deletion.

### 4.2 Lifecycle and ownership

One composition root (`internal/app`) constructs everything and owns process lifecycle via `errgroup`: every goroutine has an owner, a stop condition and an error path; channels are closed by their senders; bounded concurrency everywhere (no goroutine per request without a limit). Shutdown order is: stop accepting new work, drain in-flight work (bounded by the existing 30s graceful-shutdown requirement), then close pools and listeners. Database access follows section 18: one transaction per state change at Read Committed, `pg_notify` inside the transaction, and the canonical lock order current/execution row → catalog → queue/timer/outbox rows. Long-poll waiting happens outside any transaction.

---

## 5. Event and Command Model

Events are the source of truth. Mutable state is a cache derived from them and must be rebuildable by replaying the history (test this).

**Event types:**

- *Workflow:* ExecutionStarted, Completed, Failed, TimedOut, Canceled, Terminated, RolledOver, CancelRequested, Signaled, Paused, Unpaused, OptionsUpdated (priority, build override or unset, attached request IDs and completion callbacks, virtual-time config and updated flag, identity), VirtualTimeTransitioned (target time, disabled-after-fast-forward, wall-clock time; event type number 60), AnnotationsModified (annotations changed by workflow code; an empty value deletes a key), IndexedAttributesUpserted (indexed attributes changed by workflow code), UpdateAdmitted (only for reset or replication persistence), UpdateAccepted, UpdateCompleted.
- *Workflow task:* Scheduled, Started, Completed, TimedOut, Failed. Speculative workflow tasks may exist in mutable state and in the task queue without persisted Scheduled/Started events until they are converted to a normal task or discarded (section 7.32); `GetHistory` includes those transient/speculative events by default unless disabled by configuration.
- *Activity:* Scheduled, Started, Completed, Failed, TimedOut, CancelRequested, Canceled, ActivityPropertiesUpdated (new retry policy, attempt count kept; recorded only for external compatibility modifications).
- *Timer:* Started, Fired, Canceled.
- *Child workflow:* StartInitiated, StartFailed, Started, Completed, Failed, Canceled, TimedOut, Terminated.
- *External:* SignalInitiated, SignalFailed, Signaled, CancelInitiated, CancelFailed, CancelRequested.
- *Bridge call:* Scheduled, Started, Completed, Failed, Canceled, TimedOut, CancelRequested, CancelRequestCompleted, CancelRequestFailed.
- *Markers:* RecordedEffect, RefreshableEffect, VersionGate, InlineActivity. Event group markers are not a separate event type: they are a repeated `event_group_markers` field on events produced by commands, carrying an explicit labeled group, an implicit inbound event reference (WorkflowExecutionStarted or WorkflowExecutionSignaled), or an implicit inbound update reference (`inbound-update:<update ID>`).

**Activity operations produce no event history.** Pause, unpause, reset and option updates on a workflow activity mutate the execution's mutable state only; the workflow cannot observe them in replay, and they are visible through describe, the UI and the compatibility-only `ActivityPropertiesUpdated` event (external property changes) where noted in Appendix C. An activity paused by an activity rule (W28) also produces no history event; its `PauseInfo` source is `rule` (rule ID, rule creator as identity, rule description as reason) rather than `manual`. A Direct Activity has no event history at all: its lifecycle is a mutable-state record (scheduled, started attempts, terminal status, pause and reset state, completion callbacks and links) and its principal fields (N08).

**Commands** (returned by a worker when completing a workflow task): ScheduleActivity, RequestCancelActivity, StartTimer, CancelTimer, CompleteWorkflow, FailWorkflow, CancelWorkflow, Rollover, StartChildWorkflow, RequestCancelExternal, SignalExternal, RecordMarker, UpsertIndexedAttributes, ModifyAnnotations, UpdateResponse (accept, reject, complete), UpdateProtocol (ordered update messages), ScheduleBridgeCall, RequestCancelBridgeCall.

Commands carry optional `event_group_markers` populated from explicit event groups and, for update-handler commands, the implicit inbound update group; the server copies them onto the resulting history event. `UpdateResponse` and `UpdateProtocol` are Chronos's two internal command forms for the reference protocol-message command (`ProtocolMessage`): the compatibility layer T10 serializes both and the update response protocol messages as one ordered protocol-message command so update events remain ordered relative to workflow commands. `UpdateResponse` carries an acceptance, rejection or response message; `UpdateProtocol` carries an ordered batch of protocol messages. Workflow task completion can be split across ordered intermediate pages and a final page (Q16); intermediate pages are validated, buffered and do not complete the task, and only the final page's merged commands are applied atomically. A workflow task completion can also carry the early-heartbeat trigger flag (Q17) and the speculative-task discard capability (W31); neither adds an event. The event catalog in Appendix C uses the exact Chronos event names; section 5 shortens the `Execution*` names by dropping that prefix only in prose lists. Event grouping markers are carried on the event envelope and shown by the UI to group related events (section 7.37).

**Naming of SDK helpers and events.** Compensation helpers are called a compensation plan (`NewCompensationPlan`). The cleanup context that survives cancellation is a detached context (`NewDetachedContext`). A worker signals async completion with `activity.ErrCompletionPending`, not a reference-SDK sentinel name. The client option for treating an already-started execution as an error is `ErrorWhenAlreadyStarted` (default false). Activity operations are not events; the only activity property-change event is the catalogued `ActivityPropertiesUpdated` (external compatibility). Update protocol messages use the `UpdateProtocol` command. Payload offload failures use the `OffloadFailure` cause.

**Event envelope:** `event_id`, `event_time`, `event_type`, `version` (for replication), `attributes` (typed per event), `task_id` (the originating task), optional `event_group_markers` (explicit label, inbound event reference, or inbound update reference), `principal` (N08 authenticated principal with optional opaque `auth_context`), `links` and `user_metadata` where applicable. Every payload field is a `Payload{metadata, data}` so the payload converter and codec can transform it. The label payload on an explicit group is encoded by the workflow data converter and its decoded text is limited to 400 bytes; the group ID is stored verbatim and is never codec-encoded.

The complete event catalog with attributes is Appendix C. The complete command catalog, workflow task failure causes and resource-exhaustion causes are Appendix D.

---

## 6. Data Model

All timestamps are `timestamptz`. Run IDs and job IDs are UUIDv7 generated in Go. The SQL below is the required shape; add the indexes your query plans need and record them in `docs/DECISIONS.md`.

```sql
CREATE TABLE namespaces (
  id uuid PRIMARY KEY, name text UNIQUE NOT NULL,
  retention_days int NOT NULL DEFAULT 7, description text,
  is_global boolean NOT NULL DEFAULT false, active_cluster text,
  archival jsonb, state text NOT NULL DEFAULT 'registered',  -- registered | deprecated | handover | soft_deleted | deleted
  restore_record jsonb,         -- N09: restore ID, state, host cluster, start/close time, job run ID, progress, ETA
  capability_overrides jsonb,   -- namespace capability/limit overrides; defaults computed from config
  custom_indexed_attribute_aliases jsonb,  -- map of attribute name to alias
  created_at timestamptz NOT NULL DEFAULT now()
);

-- Which run is current for a workflow ID (enforces ID uniqueness)
CREATE TABLE current_executions (
  namespace_id uuid NOT NULL, workflow_id text NOT NULL,
  run_id uuid NOT NULL, state text NOT NULL, status text NOT NULL,
  PRIMARY KEY (namespace_id, workflow_id)
);

CREATE TABLE executions (
  namespace_id uuid NOT NULL, workflow_id text NOT NULL, run_id uuid NOT NULL,
  kind text NOT NULL DEFAULT 'workflow',   -- 'workflow' | 'activity' | 'bridge_call'
  workflow_type text NOT NULL, task_queue text NOT NULL,
  state text NOT NULL,            -- 'running' | 'closed'
  status text NOT NULL,           -- running, paused, completed, failed, canceled, terminated, rolled_over, timed_out
  paused boolean NOT NULL DEFAULT false, pause_info jsonb,
  started_by_principal jsonb, last_worker_principal jsonb, closed_by_principal jsonb,   -- N08: {type, name, auth_context?}; auth_context is opaque bytes and never sensitive
  next_event_id bigint NOT NULL,  -- next history event ID
  db_version bigint NOT NULL,     -- optimistic concurrency token, +1 per transaction
  execution_timeout_s int, run_timeout_s int, task_timeout_s int NOT NULL DEFAULT 10,
  start_delay_s int, retry_policy jsonb, attempt int NOT NULL DEFAULT 1,
  parent jsonb,                   -- {namespace, workflow_id, run_id, initiated_event_id}
  first_run_id uuid NOT NULL, rolled_from_run_id uuid, reset_from_run_id uuid,
  annotations jsonb, indexed_attributes jsonb, user_metadata jsonb,
  release_name text, behavior text, pinned_build text,   -- 'pinned' | 'following'
  build_override jsonb,           -- {behavior: pinned|one_time|following|unspecified, build}
  activity_id text, activity_type text,                  -- Direct Activities (kind = 'activity')
  affinity_queue text, affinity_worker text,
  session_binding jsonb,          -- Q15: exclusive_worker flag, worker queue (single-session stable identity or multi-session instance key), bound status
  speculative_workflow_task jsonb, -- W31: in-memory task state when Scheduled/Started events are not yet persisted
  priority_key smallint NOT NULL DEFAULT 3,
  virtual_time jsonb,             -- W29: config, accumulated skipped duration, initial skipped duration, session skip count, fast-forward info
  mutable_state jsonb NOT NULL,   -- pending activities, timers, children, buffered events, update state (including update completion callbacks), request IDs, pause/reset/option-override state, attached callbacks, links, rule pause source, pagination buffer metadata
  history_length bigint NOT NULL, history_bytes bigint NOT NULL,
  version bigint NOT NULL DEFAULT 0,       -- failover version for replication
  start_time timestamptz NOT NULL, close_time timestamptz,
  PRIMARY KEY (namespace_id, workflow_id, run_id)
);

CREATE TABLE history_events (
  namespace_id uuid NOT NULL, workflow_id text NOT NULL, run_id uuid NOT NULL,
  event_id bigint NOT NULL, event_time timestamptz NOT NULL,
  event_type text NOT NULL, version bigint NOT NULL DEFAULT 0, data jsonb NOT NULL,
  event_group_markers jsonb,      -- W32: explicit label, inbound event reference or inbound update reference
  principal jsonb,                -- N08: authenticated principal that caused the event (type, name, optional opaque auth_context)
  PRIMARY KEY (namespace_id, workflow_id, run_id, event_id)
);

-- Workflow, activity and bridge tasks. Also the transactional outbox for dispatch.
CREATE TABLE queue_tasks (
  id bigserial PRIMARY KEY, namespace_id uuid NOT NULL, queue text NOT NULL,
  kind text NOT NULL,             -- 'workflow' | 'activity' | 'bridge'
  workflow_id text NOT NULL, run_id uuid NOT NULL, scheduled_event_id bigint NOT NULL,
  attempt int NOT NULL DEFAULT 1,
  priority smallint NOT NULL DEFAULT 3,   -- stores 6 - priority_key so a DESC index applies
  fairness_key text, fairness_weight real NOT NULL DEFAULT 1, vtime double precision NOT NULL DEFAULT 0,
  concurrency_key text, build text,
  visible_at timestamptz NOT NULL DEFAULT now(),
  expires_at timestamptz, created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX queue_tasks_claim ON queue_tasks (namespace_id, queue, kind, priority DESC, vtime, visible_at, id);

-- Timers: user timers, activity and workflow timeouts, retries, start delay, retention
CREATE TABLE timer_tasks (
  id bigserial PRIMARY KEY, namespace_id uuid NOT NULL, workflow_id text NOT NULL, run_id uuid NOT NULL,
  kind text NOT NULL, fire_at timestamptz NOT NULL, event_id bigint, attempt int, version bigint NOT NULL DEFAULT 0, payload jsonb
);
CREATE INDEX timer_tasks_due ON timer_tasks (fire_at, id);

-- Cross-execution work: child starts, external signal or cancel, parent notification, bridge callbacks, webhooks
CREATE TABLE outbox_tasks (
  id bigserial PRIMARY KEY, namespace_id uuid NOT NULL, kind text NOT NULL,
  source_workflow_id text, source_run_id uuid, payload jsonb NOT NULL,
  attempts int NOT NULL DEFAULT 0, visible_at timestamptz NOT NULL DEFAULT now()
);

-- Strongly consistent catalog, updated in the same transaction as executions
CREATE TABLE catalog (
  namespace_id uuid NOT NULL, workflow_id text NOT NULL, run_id uuid NOT NULL,
  kind text NOT NULL,                 -- 'workflow' | 'activity' | 'bridge_call'
  workflow_type text NOT NULL, activity_id text, activity_type text,
  status text NOT NULL,               -- includes Paused for workflows and Direct Activities
  task_queue text NOT NULL, paused boolean NOT NULL DEFAULT false,
  execution_time timestamptz,         -- first task dispatch for Direct Activities (start delay pushes it)
  start_time timestamptz NOT NULL, close_time timestamptz,
  history_length bigint, history_size_bytes bigint, state_transition_count bigint,
  parent_workflow_id text, parent_run_id text, root_workflow_id text, root_run_id text,
  annotations jsonb, indexed_attributes jsonb, principal jsonb,   -- principal stores only type and name for filtering; never auth_context
  release_name text, build text, used_builds text[], versioning_behavior text,
  batch_namespace text, batch_user text,
  external_payload_count int NOT NULL DEFAULT 0, external_payload_size_bytes bigint NOT NULL DEFAULT 0,
  PRIMARY KEY (namespace_id, run_id)
);
CREATE INDEX catalog_start ON catalog (namespace_id, start_time DESC);
CREATE INDEX catalog_attrs ON catalog USING gin (indexed_attributes);
CREATE INDEX catalog_kind_status ON catalog (namespace_id, kind, status);
CREATE INDEX catalog_execution_id ON catalog (namespace_id, kind, workflow_id, start_time DESC);

CREATE TABLE indexed_attribute_defs (namespace_id uuid, name text, type text, PRIMARY KEY (namespace_id, name));

-- Q12: task queue configuration with reasons; null limit means system default
CREATE TABLE task_queue_configs (
  namespace_id uuid NOT NULL, task_queue text NOT NULL, kind text NOT NULL, -- workflow | activity | bridge
  rate_limit_per_second double precision, rate_limit_reason text,
  fairness_key_rps_limit_default double precision, fairness_key_rps_reason text,
  updated_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (namespace_id, task_queue, kind)
);
CREATE TABLE fairness_key_overrides (
  namespace_id uuid NOT NULL, task_queue text NOT NULL, kind text NOT NULL,
  fairness_key text NOT NULL, weight real NOT NULL CHECK (weight >= 0.001 AND weight <= 1000),
  reason text, updated_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (namespace_id, task_queue, kind, fairness_key)
);

CREATE TABLE schedules (
  namespace_id uuid NOT NULL, schedule_id text NOT NULL,
  spec jsonb NOT NULL, action jsonb NOT NULL, policies jsonb NOT NULL, state jsonb NOT NULL, info jsonb NOT NULL,
  annotations jsonb, indexed_attributes jsonb,   -- schedule-level, replaced when supplied on update
  virtual_time jsonb,             -- W29: schedule virtual-time config and info
  idle_deadline_at timestamptz,   -- last event time + 7 days; paused or pending backfills hold open
  next_fire_at timestamptz, conflict_token bigint NOT NULL DEFAULT 1,
  PRIMARY KEY (namespace_id, schedule_id)
);

-- W28: namespace-scoped activity rules
CREATE TABLE activity_rules (
  namespace_id uuid NOT NULL, rule_id text NOT NULL,
  spec jsonb NOT NULL, description text, created_by_identity text,
  create_time timestamptz NOT NULL DEFAULT now(), expiration_time timestamptz,
  PRIMARY KEY (namespace_id, rule_id)
);

CREATE TABLE api_keys (
  id uuid PRIMARY KEY, name text NOT NULL, key_hash text NOT NULL, prefix text NOT NULL,
  role text NOT NULL,             -- admin | operator | writer | reader | worker
  namespaces text[] NOT NULL DEFAULT '{}',   -- empty = all
  created_at timestamptz NOT NULL DEFAULT now(), revoked_at timestamptz
);
```

Also required (shape left to you, documented in `DECISIONS.md`): `releases` and `builds` (Q05; build has metadata, compute config, drainage status and last checked time), `fairness_vtime` (Q08), `concurrency_groups` with counters (X02), `jobs` and `job_attempts` (X01), `approvals` (X04; decision, decider principal, comment, decided_at), `declarative_definitions` (X03), `webhook_triggers` and `webhook_deliveries` (X05), `bridge_endpoints` (T13/T32; target namespace and task queue or URL, Markdown description, access policy with default deny, serialization context settings), `bridge_calls` (T13/T14; Direct bridge call ID space, callback list with state and attempts, links, operation token, principal fields), `worker_heartbeats` (Q10; registry entry with worker settings Q14, session options for multi-session workers, expiry timestamp default 5 minutes after last heartbeat, durable group state and pending activity binding-change operations with ack token/version, activity lease/version state for automatic rescheduling), `namespace_restores` or equivalent restore record (N09; restore ID, state, host cluster, start/close time, job run ID, total/processed counts, ETA, failure reason; one active restore per namespace), `workflow_task_completion_buffers` or equivalent bounded per-workflow-task intermediate-page buffer (Q16; page number, bytes, task token/attempt/version, process and namespace accounting), `session_bindings` (Q15; workflow to worker queue/exclusive flag, optional if kept in `executions.session_binding` and mutable state), `clusters`, `cluster_versions`, `replication_tasks`, `replication_conflicts` and `version_histories` (T11), `archival_tasks` (N05), `archival_records` (N05 index for listing archived executions), `dynamic_config` (D01), `rate_limit_state` (L01), `quotas` and `usage_counters` (X14), `batch_jobs` and `batch_job_items` (V03), `alert_rules` and `alert_events` (X10), `schedule_backfills` (S04), `offload_refs` (D02 garbage collection extension), `sessions` (A14, if not kept in mutable state).

Trade-off to document: pending activities, timers and children live in the `mutable_state` JSONB column for simplicity. Benchmark the cost of rewriting it on every transaction and say what you would normalize first.

Pending activities in `mutable_state` carry `pause_info` (source `manual` or `rule`, identity, reason, request_id, paused_at, and rule_id when source is `rule`), the reset/option-update snapshot and current effective options; this is what the workflow describe response renders as `PauseInfo` and what the pending-activity filter tests with `PauseInfo IS NOT NULL`. `PauseInfo` is never a namespace catalog attribute and has no row in `catalog`. `bridge_calls` and `executions(kind='bridge_call')` store callback records (`kind` = `bridge` or `bridgeHandler`, `state`, attempts, next attempt time, source context and its size, target URL or task queue/service/operation, completion-notification links), links, principal fields and serialization context metadata; Direct Activity records store callbacks in their enabled kinds, links, conflict-attach request IDs and serialization context in `mutable_state`. Callback rows of kind `bridgeHandler` are delivered as bridge tasks to the same namespace and are never sent to an external callback URL. Event group markers travel in `history_events.event_group_markers` and in the corresponding workflow task completion command; mutable state keeps the ambient group scope only while a workflow task runs. Principal JSON stores the authenticated type and name at write time plus optional opaque `auth_context` from the authorizer; the catalog stores only type/name fields for filtering and never stores or exposes `auth_context`. The catalog stores `parent_run_id` and `root_run_id` for the system attributes `ParentRunId` and `RootRunId`, `batch_namespace` for `BatchNamespace`, and `external_payload_count`/`external_payload_size_bytes` for `ExternalPayloadCount`/`ExternalPayloadSizeBytes`; the external-payload counters are updated in the same transaction as offload reference changes and cover payloads stored or retrieved for the execution, remaining 0 when none are externalized. `releases` and `builds` store current/ramping routing, owner identity, drainage status/last checked time, metadata, scaling groups and provider-specific compute configuration. `offload_refs` stores the claim-check references and driver names used by the Chronos offload garbage collector.

**Schema conventions (section 18):** enum-like `text` columns (`state`, `status`, `kind`, behavior) carry `CHECK` constraints listing exactly the values in the comments above. There are deliberately no foreign keys: retention/archival delete order across history, catalog and task rows would make cascades unsafe, so integrity is enforced by the transaction functions (DECISIONS §12). Hot tables (`executions`, `queue_tasks`, `timer_tasks`, `catalog`, `history_events`) get an explicit `fillfactor` below the default and tuned autovacuum settings, recorded in `docs/DECISIONS.md` with benchmark evidence (section 16) — never guessed. All lease, timer and retry-delay comparisons (`visible_at`, `expires_at`, `fire_at`) use database time (`now()`/`clock_timestamp()` inside SQL), never application wall-clock, so a skewed server clock cannot expire or extend a lease. `pg_notify` is issued inside the state-change transaction (section 7.1). The `mutable_state` JSONB rewrite cost is measured by the section 16 benchmarks; the first normalization candidate if it dominates is pending activities.

---

## 7. Execution Semantics

Implement exactly and document each item in `docs/ARCHITECTURE.md` with the reasoning. Interviewers will probe this section.

**Row-to-semantics index.** 7.1: W01, W02, W17, W21, W19; 7.2: W03, Q01, W05, W06, Q13, W31; 7.3: W03, W11, W12, W13, T19, T20; 7.4: A01, A02, A03, A04, A05, A06, A07, A12, Q15; 7.5: W07; 7.6: W04, W05, W06, W14, W19, W20, W30, W33; 7.7: W08, W16, W18, W24; 7.8: W10, W15, W25, W27; 7.9: W09, W13, L02; 7.10: W12, Q05; 7.11: V01, V02, V04, V05, T29; 7.12: S01, S02, S03, S04, W29; 7.13: N01, N02, N03, N04, N06, N08; 7.14: Q03, Q04, Q06, Q07, Q08, Q12, Q13, Q18, X02; 7.15: W20, A08, A09, A10; 7.16: A11, A12; 7.17: Q05, Q09, Q11, W22, W25; 7.18: T13, T14, T31, T32, W24; 7.19: T11, N07; 7.20: N05; 7.21: D01, L01, L02; 7.22: W21, W23, T21, T22; 7.23: W26; 7.24: D02; 7.25: T15; 7.26: Q10, Q14, T30; 7.27: A13, A14, T28, T33, T34; 7.28: X16; 7.29: W28, W29; 7.30: N09; 7.31: Q15; 7.32: Q16, Q17, W31; 7.33: W30; 7.34: Q18; 7.35: T35; 7.36: T36; 7.37: W32; 7.38: T37. Feature, API, CLI, UI, testing, replay, events and SDK surface rows: T01, T02, T03, T04, T05, T06, T07, T08, T09, T10, T12, T16, T17, T18, T23, T24, T25, T26, T27, T29, Q02, V03, X01, X03, X04, X05, X06, X07, X08, X09, X10, X11, X12, X13, X14, X15. These are specified in sections 5, 6, 8, 9, 10, 11, 12, 13, 15 and the appendices and use the semantics above.

### 7.1 Start workflow

One transaction: apply the ID reuse and conflict policy against `current_executions`; insert the execution; append `ExecutionStarted` (event 1) and `WorkflowTaskScheduled` (event 2); insert the workflow task into `queue_tasks`; insert run and execution timeout rows into `timer_tasks`; insert the catalog row; call `pg_notify('chronos_tasks', ...)` **inside the same transaction** so PostgreSQL delivers it exactly at commit (a post-commit NOTIFY can be lost in a crash between commit and notify and stall dispatch). A start request carries a `request_id`; transport-level retries of the same request return the existing run, and callers must not rely on this as an application idempotency key.

ID policies: reuse policy is `allow_duplicate` (default), `allow_duplicate_failed_only`, `reject_duplicate`, or `terminate_if_running`; conflict policy when a retained execution with the same ID is running is `fail` (default), `use_existing`, or `terminate_existing`. Reuse checks only retained closed executions: after retention deletes a closed execution its ID can be reused. A conflict of `fail` returns `WorkflowAlreadyStarted`; `use_existing` returns a handle to the running execution; `terminate_existing` terminates the running execution and starts the new one in the same transaction. Child workflow reuse defaults to `allow_duplicate`. Direct Activities have their own ID space and support only `fail` and `use_existing` conflicts (section 7.16).

With `start_delay` the first workflow task waits behind a timer (W21). Start delay is incompatible with cron and schedules; only the initial run is delayed, not rollovers. A signal-or-start or update-or-start received during the delay bypasses the remaining delay and schedules a workflow task; a plain signal is recorded but does not interrupt the delay; an update also schedules a workflow task and unblocks the execution. Cron-on-start (W17) re-runs the workflow after each close using the same backoff timer and never combines with start delay. Update-or-start (W19) is not transactional: the start may commit even if the update is rejected or cannot attach (section 7.6).

### 7.2 Workflow task lifecycle

1. **Poll:** a worker long-polls a task queue (up to 60s). Waiting happens outside any transaction (LISTEN, timer, or the request context) and holds no pool connection. Each claim attempt is a short transaction: the dispatcher claims a task with `FOR UPDATE SKIP LOCKED` and, in that transaction, validates that the execution is still running and the task is not stale, appends `WorkflowTaskStarted`, and deletes the `queue_tasks` row. Stale tasks are dropped and the claim loop continues.
2. **Deliver:** the response carries the task token and the history (full history, or only the events since the last completed task for an affinity poll), plus any queries to answer.
3. **Replay and run:** the SDK replays the history through the workflow function until it blocks, then collects commands.
4. **Complete:** the worker sends commands. In one transaction the engine locks the execution row, checks `db_version` and the token, appends `WorkflowTaskCompleted`, then one or more events per command in order (scheduling an activity inserts a `queue_tasks` row, starting a timer inserts a `timer_tasks` row, and so on), updates mutable state and the catalog, and bumps `db_version`.
5. **Buffered events:** signals, activity results and timer firings that arrive while a workflow task is outstanding are held in `mutable_state.buffered_events` and appended, in arrival order, right after `WorkflowTaskCompleted`. A new workflow task is then scheduled immediately if any buffered event needs one.
6. **Timeout and failure:** a workflow task timeout (default 10s, maximum 120s) appends `WorkflowTaskTimedOut` and reschedules with exponential backoff capped at 10 minutes. A workflow-task failure appends `WorkflowTaskFailed` with a cause from Appendix D.2 and retries with the same backoff. In Go, a panic fails the workflow task and a returned error fails the workflow execution. When signals arrive after a workflow task started closing, the task fails with cause `UnhandledCommand`; the engine schedules a new task that includes the events and rejects new signals with `BusyWorkflow` (resource-exhausted) while that retried task runs. The UI surfaces failures prominently. History is never silently diverged.
7. **Large completions, speculative tasks, session binding and early heartbeats:** a completion larger than the 4 MiB request cap can be split into ordered intermediate pages followed by a final page; intermediate pages are buffered without completing the task and gaps/lost buffers return a typed retryable buffer-lost error (Q16, section 7.32). A workflow task created for an idle workflow (including update-only admission) can be speculative: it exists in memory without persisted Scheduled/Started events, converts to a normal task when it must persist work, or is discarded with a reset history pointer when it contains only update rejections (W31, section 7.32). When a session worker picks up a task, the workflow task records session binding information and inherits it across rollover/retry on the same task queue (Q15, section 7.31). When the first eligible buffered event or admitted update arrives for a started task, the server may send one best-effort early heartbeat over the worker control channel (Q17, section 7.32).

### 7.3 Determinism and replay

The SDK replays by matching each command the workflow code produces against the next command-producing event in history. Any mismatch (different activity type, different timer ID, missing command, extra command) raises a non-determinism error that fails the workflow task. Recorded results (activity results, timer fires, effect and gate markers, random seeds, current time from event timestamps) are fed back during replay. Required property test: for any generated workflow and any prefix of its history, replay produces the same commands as the original run.

Compatibility rules: changing a workflow signature or result type can break replay; changing an activity's arguments or options is compatible when the activity type and activity ID are unchanged (the SDK matches scheduled events by type and ID); changing a timer's duration from nonzero to zero or from zero to nonzero is not deterministic; an activity ID must be unique among the execution's open activities and may be reused after that activity closes; a workflow returned error or panic rule is as above; dynamic workflows, dynamic activities and dynamic signal, query and update handlers are dispatched by name when no registered handler matches (T19). A workflow function takes a single serializable parameter and returns a serializable result plus an error.

### 7.4 Activities

- Scheduling inserts a `queue_tasks` row and records `ActivityScheduled`. Mutable state holds the attempt count, last heartbeat and its details, last failure, pause and reset state, and the original option snapshot used by `--restore-original-options`.
- Retries happen on the server with no new history events until the final outcome. On a retryable failure compute the next interval (`min(max_interval, initial * coeff^(attempt-1))` with jitter), re-insert the task with a later `visible_at`, and keep the last failure in mutable state. When retries are exhausted or the error type is non-retryable, append `ActivityFailed`. `ActivityStarted` is appended together with the terminal event so it records the final attempt. Defaults are in Appendix B.
- Timeouts are timer rows: schedule-to-start, start-to-close, schedule-to-close, heartbeat. Validation follows Appendix B: at least one of start-to-close and schedule-to-close is required; if only schedule-to-close is set, start-to-close defaults to it; schedule-to-start is non-retryable by design. A heartbeat extends the heartbeat timeout, stores details, and returns a cancel-requested flag and a paused flag. Activity code must heartbeat to learn of cancellation, pause or reset; otherwise the request is observed at attempt boundaries. An activity started by a bridge operation handler carries `activity.Info.BridgeSerializationContext`; asynchronous completion or heartbeat from an external client passes that context in the complete/heartbeat options so result, failure and heartbeat details are encoded for the caller. Local activity results use an activity serialization context marked local.
- Async completion: a worker returns `activity.ErrCompletionPending`, and any process later completes or fails the activity by task token, or by activity ID plus workflow ID and optional run ID (A12). For Direct Activities, completion by activity ID is used. Request cancel is delivered at most once per activity (subsequent cancel requests are acknowledged without a new event).
- Cancellation: the workflow requests it, the engine records `ActivityCancelRequested`, and the worker learns of it on its next heartbeat. Cancellation types: try cancel (the workflow proceeds immediately), wait cancel (the workflow waits for the activity to acknowledge), abandon. A canceled activity may still succeed; the workflow decides whether to wait.
#### Inline activities (A06)

short activities executed on the workflow worker with no dispatch round trip. While an inline activity runs, the workflow task heartbeats at about 80% of the 10s workflow task timeout from a ticker owned by the inline-execution path (stopped before the marker/completion is recorded, selecting on the activity context), so a single workflow task can run a longer inline activity without timing out; canceling the workflow cancels the inline activity context with a deadline. The worker records an `InlineActivity` marker when the activity completes and this marker is the durable event; an inline activity is at-least-once if the worker crashes before the marker is recorded. Inline activities have no heartbeats, do not run in the workflow sandbox, and the Go SDK's default retry threshold for them is the workflow task timeout.

- **Rate limit (A07):** a token bucket per task queue limits activity dispatch per second; a task queue configuration override (Q12) takes precedence over a worker-side rate limit.
#### Workflow-session activity placement (Q15)

an activity option can set placement `workflow_session`. The activity then routes to the affinity queue of the session worker bound to its workflow instead of the normal task queue. It requires the activity task queue to equal the workflow task queue and requires the workflow to be bound to a worker servicing sessions when the task completes (otherwise the task fails with `BadScheduleActivityAttributes`). If the workflow later becomes unbound before dispatch, the scheduled activity waits without dispatch until a worker binds the workflow again. A change of session binding reschedules a pending unstarted workflow task and ready workflow-session activities (not paused or retrying activities), and updating activity options preserves the placement. A regular activity scheduled on the workflow task queue while the workflow is bound to a single-session worker must use workflow-session placement; regular activities on other task queues keep normal routing. Details are in section 7.31.


### 7.5 Timers

`StartTimer` inserts a `timer_tasks` row. The timer processor wakes on `NOTIFY` or at the nearest due time and then loops per row: in one transaction it selects one due row `FOR UPDATE SKIP LOCKED`, verifies the row `version`/`attempt` still match mutable state (a superseded row — e.g. after a heartbeat extension — is deleted as a no-op), applies the effect (append `TimerFired` and schedule a workflow task, time out an activity, and so on), deletes the timer row, and commits. Batching is repetition of this loop, never holding locks across separate effect transactions, so a crash can neither lose nor duplicate a timer. Target: user timers fire within 100ms of their due time under normal load. A workflow that sleeps for 30 days holds no worker memory and no thread.

### 7.6 Signals, queries, updates

#### Signal

append `Signaled` (buffered if a task is outstanding) and schedule a workflow task. Transport-level retries are deduplicated by request ID automatically; delivery is at-least-once for callers and the server does not deduplicate signals by an application-supplied business key, so idempotency keys belong in workflow code. A signal that arrives while a closing workflow task is being retried triggers `UnhandledCommand`: the task fails, a new task includes the signal, and new signals are rejected with `BusyWorkflow` until that task runs. Signal-or-start creates the execution if missing and appends the signal in one atomic transaction.

#### Query

delivered with a workflow task and answered from workflow state without writing history; queries never add events. There is no client-selectable eventual/strong consistency mode. The server manages consistency itself: it dispatches a query directly to a worker only when the workflow has completed at least one workflow task and either the namespace is not active, the workflow is closed, or the workflow has no pending or started workflow task; otherwise it buffers the query until the workflow is safe to dispatch. The default maximum buffered queries per workflow is 1 (`engine.maxBufferedQueries`); exceeding the buffer returns `ResourceExhausted`. A query is rejected immediately when the workflow task attempt is in a failed state, and a closed workflow that never completed its first workflow task rejects queries. Queries can run against closed workflows if the worker is available, subject to reject conditions `not_open` and `not_completed_cleanly`. Built-in queries: `__stack_trace` (running executions only) and `__chronos_metadata` (user metadata; the reference query-name mapping is in the audit). A query is not attributed a principal because it creates no record.

#### Update

deduplicated by update ID within a run; dedupe does not carry across rollover. Stages are admitted, accepted and completed. `UpdateAdmitted` is written only when an update must be preserved across reset or replication; in the normal path the worker runs the validator without writing history and a rejection returns an error to the caller only. On acceptance the engine appends `UpdateAccepted`, the handler runs, and `UpdateCompleted` is appended (with the outcome). Callers choose to wait for `accepted` or `completed`; the protocol also carries an admitted stage. An update that arrives while the workflow is continuing-as-new before acceptance gets a retryable busy-workflow error; if the workflow closes before acceptance in any other way the update fails with not-found; if the workflow closes after acceptance but before the handler finishes the outcome is `AcceptedUpdateCompletedWorkflow`. Updates are durable and replayed like any other event.

#### Update completion callbacks and links (W30)

an update request can carry completion callbacks, links and a propagated bridge serialization context; callbacks require a non-empty request ID. Callback attachment, firing on completion/rejection/close, aggregate pending/in-flight callback limits and allowed kinds are specified in section 7.33. A rejected update still fires attached callbacks using the stored rejection failure; an accepted/completed update fires them at its terminal outcome; workflow close or rollover (`ProcessCloseCallbacks` / `ProcessAllUpdateCloseCallbacks`) fires remaining attached callbacks. The callback's completion link references the attachment event through the request ID reference. Public Go SDK update callback support is a Chronos extension; the reference Go SDK exposes only private hooks through bridge integration (recorded in the audit).

#### User metadata and indexed attributes (W14)

workflow code upserts annotations and typed indexed attributes through `UpsertAnnotations` and `UpsertIndexedAttributes`; each append emits `AnnotationsModified` or `IndexedAttributesUpserted` and updates the catalog in the same transaction. An empty annotation value deletes that key. Indexed attributes must be registered with the namespace and satisfy the size, count and type limits (Appendix A/E); validation failure fails the workflow task with the matching cause instead of mutating the catalog.

#### Signal-or-start from workflow (W33)

experimental Go SDK `workflow.SignalWithStartWorkflow` starts the target if needed and delivers one signal from inside a workflow, returning a future with the target workflow ID and run ID. The target workflow ID must be nonempty. Options cover task queue (default the calling workflow's task queue), execution/run/task timeouts, ID reuse policy (default `allow_duplicate`), ID conflict policy (default `use_existing`; cannot combine with reuse policy `terminate_if_running`), retry policy, cron, annotations, typed indexed attributes, priority, build override, start delay, static summary/details and propagated headers. The server path is gated by `history.enableSignalOrStartFromWorkflow` (default false); the operation uses the built-in system bridge service (T35/T10) and observes the bridge operation handler rule of one signal per invocation. When `history.enableSignalBacklinks` is true (default false; requires the new workflow state machine and must be enabled only after every server in the fleet understands the incoming-signal field), the server records incoming signal request IDs on the target execution so request-ID signal links resolve in describe. Chronos implements the same behavior without relying on a reserved endpoint name in its product API.

#### Update-or-start (W19)

is not one transaction. The caller supplies a start request and an ID conflict policy (fail, use existing or terminate existing). The engine starts the workflow when absent and then attempts to deliver the update. If the workflow exists and has the same update ID as its latest run, the request attaches to that update; a closed workflow only attaches when it completed; if the workflow rolls over before accepting the update the update gets a busy-workflow error; if it closes before acceptance the update gets not-found; if it closes after acceptance before the handler completes the outcome is `AcceptedUpdateCompletedWorkflow`. The workflow start can commit even when the update is rejected or cannot attach.


### 7.7 Child workflows and external operations

Starting a child appends `ChildStartInitiated` and writes an `outbox_tasks` row in the same transaction. The outbox processor creates the child execution (idempotently, keyed by the initiating event) and appends `ChildStarted` to the parent; a failed start appends `ChildStartFailed`. A closing child notifies its parent through the outbox. Parent close policies: terminate (default), request cancel, abandon; closing a parent applies the policy to open children. Child cancellation types: abandon, try cancel, wait for cancellation requested, wait for cancellation completed. A child inherits priority, indexed attributes handled per command, headers and build versioning as follows: pinned children inherit the parent's build when they use the same release and task queue; following children never inherit; retries inherit under the same conditions; a child with cron never inherits a build; rolling over a pinned workflow inherits its pinned build. Signal and cancel of external workflows also go through the outbox with retries and record success or failure events in the sender. Headers propagate custom context (W18): SDK context propagators inject key-value pairs on client calls and extract them on the worker; headers are stored on start, signal, activity scheduling, child workflow and bridge events, are passed to activities and children, and are not indexed or filterable. Completion callbacks and links (W24) attach to an execution through `OptionsUpdated` and are delivered through the outbox when it closes; callbacks are bounded per execution (Appendix A).

### 7.8 Cancel, terminate, reset

#### Cancel

append `CancelRequested` and schedule a workflow task. The workflow code observes `ctx.Done()` and cleans up; the workflow may still complete successfully after cleanup or return a canceled error. Cancellation is cooperative; a workflow that never checks cancellation can still be terminated. A cancellation request carries an optional reason and can target an execution by run ID or by its chain's first execution run ID (when the first run ID is set, run ID is ignored and the request fails unless the running execution belongs to that chain); termination exposes the same first-run-ID targeting plus a required reason and optional details. In Go, `workflow.WithCancelCause` creates a context whose first cancellation sets a cause retrievable with `workflow.Cause`; `ctx.Err()` remains `ErrCanceled`. A child or parent cancellation inherits the parent's cause, and a cause set before a child's own cancellation wins; an explicit cause does not change the parent. The cause's error message is the default reason for external or child cancellation requests made with that context when their explicit reason is empty; a client or external cancellation reason appears as a canceled error cause, and no caller reason yields `ErrCanceled`. Cancellation causes are metadata on cancellation requests, not a new history event.

- **Terminate:** forceful. Append `ExecutionTerminated`, close the run, delete its pending tasks and timers, notify the parent.
#### Reset

terminate the current run (including a paused run) and create a new run with the same workflow ID. Choose an event ID that occurs after `WorkflowTaskStarted`; valid reset points are `WorkflowTaskStarted`, `WorkflowTaskCompleted`, `WorkflowTaskTimedOut` and `WorkflowTaskFailed`; a workflow task boundary is the reset point. The new run's history copies events from the original run up to and including the reset point, discards progress after it, copies signals optionally whether they appeared after the point or not, and schedules a workflow task. Signals are re-applied according to the reset options: reapply type `all`, `signal` or `none`, and exclusion list `all`, `signal` or `update`; updates are optionally re-applied (W27). Reset never undoes external side effects of activities. Link the runs with `reset_from_run_id`. Reset with move (W25) also assigns the new run to a chosen build, and reset with update options applies a build override atomically after the reset.


### 7.9 Rollover, limits, retention

Rollover closes the run with `ExecutionRolledOver` and creates the next run (same workflow ID, new input, carried annotations and indexed attributes, optional backoff start interval and last completion result; optionally a new build and behavior) in one transaction. Defaults: warn the workflow at 10,240 events or 10 MiB of history (`IsRolloverSuggested`), terminate with an error at 51,200 events or 50 MiB; an execution also terminates when it contains more than 2,000 updates or more than 10,000 signals. Pending activity, child, signal and cancel-request limits are 2,000 each and bridge calls 30; the Workflow Task fails when a command exceeds them. All limits and their defaults are listed in Appendix A and are dynamic configuration keys. When a namespace's retention elapses after close, a `delete_history` timer removes the history and catalog rows in batches of 1,000 rows. Namespace retention default is 72 hours; minimum is one hour for a local namespace and one day for a global namespace; zero is rejected. Closed runs of a workflow ID remain queryable and describable until retention deletes them.

### 7.10 Version gates and releases

`VersionGate(changeID, min, max)` records a `VersionGate` marker the first time it runs and returns the recorded value on replay. `ChangeGate(changeID)` is the boolean form. The marker is recorded only when the change is new to the execution; if a replay does not find the change ID in history, the call returns the default version (or the minimum value) and the SDK does not record a marker for that change later in the same run. They let developers evolve workflow code while old executions are in flight; old and new code must keep a compatible command sequence. Releases and builds (Q05) are specified in section 7.17. Version overrides can be set on a client start request, through a workflow options update, through a one-time override helper, and on child workflow options; the server gates child overrides at 1.32+.

### 7.11 Catalog and the filter language

The catalog changes in the same transaction as execution state (X07). List and count accept a filter such as `WorkflowType = 'Order' AND ExecutionStatus = 'Running' AND CustomerId = 'c-42' AND StartTime > '2026-12-01T00:00:00Z' ORDER BY StartTime DESC`. Write a small tokenizer, parser and AST validator that compiles to parameterized SQL. Never concatenate user text into SQL. Unknown attributes, type errors and unsupported operators return typed errors with the position of the problem. Pagination uses opaque keyset cursors and a page-size cap (1,000). Count returns approximate counts and supports `GROUP BY ExecutionStatus` only (V04). `ORDER BY` is supported on Chronos (it is supported by the self-hosted reference server and is not offered by the managed reference service); the default order is `CloseTime DESC NULLS FIRST, StartTime DESC`.

The API also exposes the reference catalog compatibility surface (V05): `ScanWorkflows` plus legacy `ListOpenWorkflows` and `ListClosedWorkflows`. They accept the same filter grammar, enforce the same 1,000-row page cap and return the same execution projection as `ListWorkflows`. Chronos serves all of them from the strongly consistent catalog, defines `ScanWorkflows` pagination with the same opaque keyset cursor as `ListWorkflows`, and ignores no filter term. `PauseInfo` is not a catalog attribute and is not accepted in namespace-wide filters; it is only exposed in workflow describe and the pending-activity filter of section 7.15.

The complete grammar, operators, ordering rules, system attributes and attribute limits are in Appendix E.

### 7.12 Schedules

A schedule has a spec (cron strings, epoch-aligned intervals with a phase offset, calendar fields with ranges, exclusion calendars, jitter, time zone), an action (start workflow), and policies (overlap: skip, buffer one, buffer all, cancel other, terminate other, allow all; catch-up window; pause on failure). The schedule engine loop claims schedules whose `next_fire_at` is due, applies the overlap policy, starts the workflow and computes the next fire time in the same transaction. The action names a workflow ID base; Chronos appends the action's scheduled timestamp to that base unless `keep_original_workflow_id` is set, so each scheduled start gets a deterministic ID and a retry cannot double-fire. If the CLI is not given `--workflow-id`, the service generates a unique base ID at creation. Overlap default is skip. A paused workflow counts as an open execution for every policy: `skip` skips each new action, `buffer_one` holds one action, `buffer_all` buffers subject to the catch-up window and internal buffer limits, `allow_all` starts new runs, `cancel_other` requests cancellation of the paused run and waits for it to close (which requires unpausing it), and `terminate_other` terminates it immediately and starts the next run. Pausing a schedule stops future actions but does not pause, cancel or terminate already-started workflows, and manual trigger and backfill still work while the schedule is paused; pausing a workflow does not pause the schedule that started it.

Catch-up window defaults to one year and its minimum is 10 seconds; it is measured from the jitter-adjusted action time, and manual triggers and backfills are not restricted by it. Jitter adds a random offset from zero to the maximum, bounded by the time until the next action. Pause-on-failure pauses the schedule when a workflow started by the schedule ends with failure or timeout, not cancellation or termination; it applies only to runs scheduled after the failed run finished (with `allow_all`, a run already started is unaffected). Time zone defaults to UTC; DST spring-forward times are skipped and fall-back times fire twice; calendars are interpreted in the schedule's zone while intervals count absolute time; a TZif `timezone_data` override is accepted by the API only. Limited actions count scheduled actions only, not manual triggers or backfills, and reaching zero makes the schedule eligible for automatic deletion. Automatic deletion also applies when the spec has no future matching times, no times at all, or the end time passed; a paused schedule is not deleted, pending backfills hold it open, and the idle deadline is anchored to the last event time with a default wait of 7 days (`scheduler.idleTime`); create, update, trigger or action restarts the wait. Deleting a schedule does not cancel or terminate workflows it started and releases its ID for reuse. Last completion result is the most recent successful result by start time (for `allow_all`, captured when the run starts), at most 2 MiB minus 1 KiB, is not carried across rollover, and is unaffected by failures or timeouts; a successful run resets last failure. Operations: create (optionally triggering or backfilling), describe (next 10 actions, recent actions, last result and failure, virtual-time info W29), update (full replacement of spec, action, policies and state; unspecified action/state options reset to defaults; schedule-level annotations and indexed attributes supplied in the update fully replace the previous values and are preserved unchanged when omitted; action annotations and indexed attributes are replaced with the action and are therefore updateable; an optional `conflict_token` from describe checks optimistic concurrency and a mismatch fails with `FailedPrecondition`, while omitting it skips the check), patch (pause, unpause with a note, trigger now with an overlap policy, backfill ranges each with an overlap policy, or apply/replace/clear a virtual-time config), list matching times for a range, delete. An update to a schedule with exclusion calendars through the CLI cannot set exclusions and removes them; exclusions are set through the API only. Schedule listing is served from the schedules table with filter support and approximate counts. `keep_original_workflow_id` is part of the API and documentation; Chronos honors it by using the base ID without appending the scheduled timestamp, while the current reference server source was not found to handle the field (recorded as a discrepancy in the audit).

### 7.13 Namespaces, IDs, auth

Every API call names a namespace. Workflow ID uniqueness is per namespace; Direct Activities have a separate ID space within the namespace. The reference self-hosted authorization model has four namespace permissions (`read`, `write`, `worker`, `admin`) plus a cluster-wide system role; it authenticates with JWT/OIDC or mTLS and maps claims through `ClaimMapper`, then enforces policy with `Authorizer` (N03, N04, N06). Chronos implements that model and adds `admin`, `operator` (workflow operations and schedules), `writer`, `reader` and `worker` API-key roles as a local credential convenience: keys carry a role and namespace scope, are stored as SHA-256 hashes and compared in constant time. The reference `Authorizer` and `ClaimMapper` interfaces let embedders plug in their own policy; with no authorizer configured the server uses a no-op authorizer that allows all calls (not secure for production). JWT or OIDC validation accepts `Authorization: Bearer <token>`, expects `permissions` entries formatted `<namespace>:<read|write|worker|admin>` by default, maps the reserved system namespace `chronos-system:<permission>` to the caller's system role, and lets the last permission for one namespace override earlier entries in the default claim mapper (a custom mapper may choose another rule). The system role applies to every namespace, cluster-scoped APIs such as `ListNamespaces` and `GetClusterInfo` require only the system role (a namespace `admin` role is not enough), and the UI calls those APIs on load so its token needs at least `chronos-system:read`. The configurable claim name defaults to `permissions`; JWKS keys come from `keySourceURIs` with `refreshInterval`. Namespace lifecycle: create with retention, description, email, data map, active/passive cluster list, global flag, and history and catalog archival state and URIs; update fields (active cluster cannot be combined with other updates); global namespaces support promotion and replication state `normal` or `handover`; archival URIs become immutable once set, state can toggle enabled/disabled; delete is asynchronous and requires confirmation. Soft delete and restore (N09) follow section 7.30: soft delete stops execution progress without deleting data, restore re-registers the namespace and starts a restore job that refreshes every execution on every cluster. Namespace config also carries `custom_indexed_attribute_aliases`, a map from field name to alias; alias resolution checks custom indexed attributes before default attributes and custom attributes take precedence over aliases. Namespace describe returns `NamespaceCapabilities` and `NamespaceLimits` (section 8 and 7.30), computed from server configuration and per-namespace overrides. Namespace data is free-form key-value metadata. The server-computed principal recorded on an event or Direct Activity carries `type`, `name` and an optional opaque `auth_context` set by the authorizer (for example a stable identity identifier); `auth_context` must never contain sensitive data because the principal can be persisted in history. Resolved principals returned to callers expose `type` and the `name_at_write_time` snapshot, not mutable current profile data. Namespace data is free-form key-value metadata. The `operator` role is a Chronos extension that bundles workflow operations and schedules; map it to the four reference permissions in integrations.

**Principal attribution (N08).** The server records the authenticated caller's principal (type and name at write time) separately from the client-supplied identity. Workflow events carry the principal of the call that created them, or the worker's principal for task completions; queries create no record and are not attributed. Direct Activity state records `started_by_principal` (written once by the starter), `last_worker_principal` (replaced by each worker response; a response with no principal clears it while still updating `last_worker_identity`; heartbeats, timeouts, terminate, pause, unpause, reset and option updates leave it unchanged; a retryable failure updates only this field) and `closed_by_principal` (written once by the request that first closes the activity: worker completion, non-retryable failure or exhaustion, cancellation acknowledgement; the caller of terminate; a cancel request when no attempt is in progress; a cancel requested while an attempt is running leaves the activity open and the worker acknowledging cancellation is recorded; a timeout closes with none; pause, unpause, reset and option updates are not stored). A call with no principal records nothing. Workflow attribution is off by default and Direct Activity attribution is on by default. Three namespace-scoped flags control this: `auth.principalHeader` (default true; required for either attribution and turning it off stops new principals for both), `attribution.workflowEvents` (default false; server v1.31+ behavior), and `attribution.directActivities` (default true; server v1.34+ behavior). Turning Direct Activity attribution off keeps existing `started_by_principal` and `closed_by_principal`, and the next worker response clears `last_worker_principal`. A principal has a type and name stored as written; names are not guaranteed unique, may contain email addresses or other PII, and attribution is an audit record only, never an authorization check for later activity work. With the default authorizer and JWT claim mapper the principal type is `jwt` and the name is the token `subject`; internal frontend requests use type `chronos` and name `internal`. A custom `Authorizer` must set the principal on its authorization result, and a custom `ClaimMapper` controls the auth type and subject copied into it. Describe APIs return the principal fields for Direct Activities; list APIs do not return them. The UI shows a Principals section only when at least one principal has a name. See Appendix I.4.

### 7.14 Priority, fairness, concurrency groups, affinity (Q03, Q04, Q07, Q08, Q12, Q13, Q06, X02)

#### Priority

enabled by default in the reference server and Chronos (`dispatcher.priorityEnabled`, default true; setting it false disables priority). Workflows, activities, Direct Activities, child workflows and schedules carry an integer priority key in `[1,5]`, lower runs first, default `3`. Bridge tasks have no priority key. Activities and child workflows inherit their parent workflow's priority unless they set their own; workflow start, activity start, schedule action and child workflow accept a priority. Priority fields (priority key, fairness key, fairness weight) resolve independently in this order: explicit override on the task, then parent workflow, then the task queue default (for fairness weight), then the hard default (`priority_key=3`, `fairness_key=""`, `fairness_weight=1.0`). Rollover inherits priority unless explicitly set. Priority is enforced within a single queue partition, not globally: partitions can be imbalanced, so a high-priority task on a lighter partition can dispatch before a lower-priority task on a heavier one. When disabled, tasks dispatch FIFO within a partition.

#### Fairness

disabled by default (`dispatcher.fairnessEnabled`, default false). Within a priority level, tasks that share a fairness key dispatch in proportion to their weight (default 1.0, range 0.001 to 1000) using stride scheduling: each task gets `vtime = max(queue_vtime, key_vtime) + 1 / weight`, and the claim query orders by priority, then `vtime`, then ID. The fairness key is assigned at schedule time, not dispatch time; tasks already in backlog retain the key assigned when scheduled. Tasks without a key share the empty-string bucket with weight 1.0. A fairness key is at most 64 bytes. Fairness is tracked per queue partition; preserve at least the 100 most recent keys across server restarts (persist `key_vtime` per queue, priority and key in `fairness_vtime`, update it in the enqueue transaction, and prune idle keys). Fairness is best-effort across worker versions and is not guaranteed across different versioned worker pools. Enabling or disabling priority or fairness mode drains the existing backlog first before dispatching new-mode tasks, so a mixed queue does not produce surprising orderings. Multiple weights for one key in one request are rejected. Test: a key with 10,000 queued tasks delays a quiet key by no more than one stride.

#### Task queue configuration (Q12)

per namespace, task queue and kind (`workflow`, `activity`, `bridge`) store a queue rate limit with a reason, a default fairness-key rate limit with a reason, and up to 1,000 fairness-key weight overrides with reasons. A queue rate limit overrides a worker-side rate limit when set; the CLI string `default` unsets it. The per-key default rate limit is scaled by the key weight (weight 2.5 at default limit X allows 2.5X); when both a queue limit and a per-key limit apply, the more restrictive one wins. A fairness-key weight override applies to all tasks with that key on that task queue kind and overrides a weight attached to a task; it can be set with `--fairness-key-weight key=weight`, unset with `key=default`, or all cleared with `--fairness-key-weight-clear-all` (mutually exclusive with individual weights). Updating a weight while keys are active takes effect for subsequent scheduling decisions; document the queue may briefly hold tasks under the old weight and do not promise retroactive dispatch. `UpdateTaskQueueConfig` sets or clears values. Reads use `DescribeTaskQueue` with the configuration report flag (`task-queue describe --report-config`); there is no separate get-config service method in the reference API. The CLI exposes `task-queue config get` and `task-queue config set`. Dynamic config supplies the system default when unset.

#### Task queue describe and polling statistics (Q02)

`DescribeTaskQueue` returns pollers, last poll/access time, backlog count and age, add rate, dispatch rate and backlog increase rate averaged over the last 30 seconds (add/dispatch rates exclude eager-dispatched and some affinity-dispatched tasks, as documented by the reference), priority statistics per priority key (Workflow and Activity kinds only; bridge kind has no priority keys; includes all builds even when a build filter is requested), and optional configuration/reachability reports. Pollers are removed after 5 minutes without a poll; a last access time older than 1 minute may indicate a worker at capacity or shut down. `--disable-stats`, `--legacy-mode`, `--partitions-legacy`, `--report-config`, `--report-priority-stats`, `--report-reachability`, `--select-all-active`, `--select-build-id`, `--select-unversioned` are supported as in Appendix H. Task reachability states are `Reachable`, `ClosedWorkflowsOnly` and `Unreachable`; the feature is deprecated in favor of release drainage status and is expensive to compute. Poll responses can carry a poller scaling decision and a versioned poller-groups snapshot; poll requests report the poller pool's target poller count and selected poller group ID. Server scaling decisions, automatic enrollment, weighted poller groups and the poller-scaling metrics/config keys are specified in section 7.34.

- **Concurrency groups and rate limits (X02):** caps and token buckets per key layer on top of this ordering.
#### Affinity (Q03)

after a worker completes a workflow task it keeps the workflow cached and the engine routes the next task to that worker's affinity queue with a 5s schedule-to-start timeout (default), falling back to the normal queue with full history. Affinity applies to workflow tasks only. A workflow task failure removes the workflow from the worker's cache and routes the next task non-affinely. Affinity is on by default.

#### Direct handoff and eager start (Q04, Q13)

a direct handoff hands a task to a waiting poller on the same server process in memory and skips the queue row, falling back to the row if no poller takes it within 100ms. The dispatcher owns a single waiter registry keyed by queue with generation numbers; registration/deregistration is explicit, the handoff channel is buffered by one waiter, and the sender selects on delivery, the 100ms timer and its context, so a poller disconnecting after receipt cannot strand the task — the fallback insert and the `WorkflowTaskStarted` persistence are idempotent by task token. Eager start returns a workflow task or activity task directly with the poll response when the polling worker can take it (activity registered locally or workflow task requested with the eager flag); the worker executes it immediately, and if the worker does not accept it the task falls back to the queue. Eager start does not respect build pinning: an eagerly started workflow may run on any local worker even if that worker is not the current or ramping build. The Go worker limits eager activity reservations per workflow task to 3 (`MaxEagerActivityReservationsPerWorkflowTask`, must be positive), can disable eager activities (`DisableEagerActivities`), and caps concurrent eager activity executions (`MaxConcurrentEagerActivityExecutionSize`, 0 means unlimited). Eager activities are automatically disabled when the task queue has an activities-per-second rate limit so local dispatch cannot bypass queue rate limiting.

#### Task queue partitioning (Q06)

each task queue has a configurable number of read and write partitions (default 4 each). The dispatcher assigns a task to a partition by hashing its workflow ID (or randomly for executions without one); pollers poll one partition chosen at random. Partitions are internal and never appear in API identifiers. All partitions share the queue's rate limits and configuration.


### 7.15 Pause, unpause, reset (W20, A08, A09, A10)

#### Workflow pause (W20)

gated by a dynamic config feature flag (`workflow.pauseEnabled`, default false). Appends `ExecutionPaused` (identity, reason, request ID) and marks the run paused; the catalog exposes status `Paused`. While paused no new workflow tasks or activity tasks are dispatched and no retry is scheduled, while in-flight activities continue. Signals are accepted and recorded, timers keep advancing and their events are recorded, cancellation is recorded and takes effect after unpause, and termination takes effect immediately; activity completions, failures and timeouts are recorded and processed after unpause; the task that would run is held until unpause. Updates and queries are rejected while paused. Unpause appends `ExecutionUnpaused` and schedules a workflow task if anything is pending. There is no batch pause or batch unpause for workflows. Pausing a workflow does not pause its child workflows, schedules, task queues or namespace, and there is no automatic pause on failures. With cron-on-start, pausing stops the current run from running tasks and missed cron intervals are not backfilled; canceling the current run affects only that run; a schedule treats a paused workflow as open for all overlap policies (section 7.12); resetting a paused workflow terminates the current run and starts the new run from the reset point (W15/W27).

#### Activity pause (A08)

stops retries without closing the activity. A running attempt continues; if it heartbeats, the SDK signals pause through the activity context (`activity.ErrPaused` in Go) and the worker may stop cooperatively; otherwise the attempt ends on its own or times out. Time spent paused counts toward the schedule-to-close deadline; a paused activity can still time out, so extend its timeout with option updates for a long pause. If the activity is on its last retry attempt and fails, the failure is returned to the caller as if it had not been paused. Pausing an already paused activity is a no-op; pausing a completed activity returns an error. Unpause reschedules immediately (discarding remaining retry backoff), keeps the attempt count, heartbeat details and timeouts, and honors the original start delay for a first attempt; unpause on a not-paused activity is a no-op. Pause, unpause, reset and option updates produce no workflow history events and are visible in describe and the UI only (state is gone when the activity completes or the workflow closes). Pause is per activity and only single-activity in the CLI (no `--query`). The pending-activity marker is exposed as `PauseInfo` in workflow describe and as a pending-activity filter attribute (`PauseInfo IS NOT NULL`) within that workflow; there is no namespace-wide search for paused activities and `PauseInfo` is not a catalog attribute. `PauseInfo` records its source: `manual` (identity, reason, request ID, paused-at time) or `rule` from an activity rule (W28: rule ID, rule creator as identity, rule description as reason).

#### Activity reset (A09)

returns the activity to attempt 1, discards retry backoff, re-arms per-attempt timeouts, keeps heartbeat details unless `clear_heartbeat_details` is requested, unpauses unless `keep_paused` is set, and is idempotent. It does not move the schedule-to-close deadline. A running attempt is interrupted the next time it heartbeats (`activity.ErrReset` in Go; a Canceled failure in the reference SDK) or, if it never heartbeats, runs to completion or timeout and the reset applies afterwards while the activity is still open; the new attempt never starts while one is running. Resetting a completed activity returns an error. Bulk reset accepts `--jitter`. `restore_original_options` reverts timeouts, retry policy and task queue to the stored options snapshot from first scheduling; the option-update variant is batch-only (requires `--query`, is silently ignored for a single-activity request, and cannot be combined with other option changes), and requests for activities started before the feature existed are rejected because no snapshot exists.

#### Activity option updates (A10)

patch timeouts (schedule-to-close, start-to-close, schedule-to-start, heartbeat), retry policy, task queue or for a Direct Activity before first dispatch the start delay on a paused or waiting activity (applies immediately, regenerating a pending retry timer) or a running activity (applies to the next attempt); the schedule-to-close deadline changes immediately even while paused; idempotent; completing on an already-completed activity returns an error. Only specified fields change; all others keep their current values. A Direct Activity start delay is measured from the original schedule time, `0s` makes the task available immediately, and it cannot be changed after the first task dispatch or on workflow activities. Precedence of concurrent operations is request-cancel > reset > pause. Invalid targets return failed-precondition or not-found errors. `restore_original_options` follows the reset snapshot rules above. `PauseActivity`, `UnpauseActivity`, `ResetActivity` and `UpdateActivityOptions` are unified operations: a supplied `workflow_id` targets a workflow activity, an empty `workflow_id` targets a Direct Activity; requests accept `resource_id` (the routing key `workflow:{workflow_id}` or `activity:{activity_id}`) and `request_id` for deduplication. `ResetActivity` carries `keep_paused`, `jitter`, `restore_original_options` and `reset_heartbeat`; `UnpauseActivity` carries `reason`, `jitter` and `request_id` (legacy reset flags are reserved and rejected; use reset); `UpdateActivityOptions` carries `activity_options` plus `update_mask`, `restore_original` and `request_id`. Operator commands that target Direct Activities are gated by `engine.standaloneActivityOperatorCommandsEnabled` (default false); workflow activities use the normal path regardless of that flag.

- Activity operations work in bulk through batch operations (V03) with a catalog filter for workflow activities on reset, unpause and update-options only; pause has no batch form; workflow pause and unpause have no batch form; a Direct Activity batch form supports cancel, terminate and delete only. All of these work on a Direct Activity by activity ID without a workflow ID. Activity operations do not appear in event history, and `workflow describe`/UI show the current paused state, attempt count, last failure, who performed an operation, when and why; there is no persisted audit record after the activity completes or the workflow closes.

### 7.16 Direct Activities (A11, A12)

An activity execution with no parent workflow. It has the same retry policy, four timeouts, heartbeats, cancellation, async completion, pause, unpause, reset and option updates as section 7.4/7.15. It is stored as an `executions` row with `kind = 'activity'` and has no event history: its lifecycle is a mutable-state record, not a sequence of events. It has its own ID space (separate from workflow IDs; conflicts with same-ID Direct Activities only) with reuse policies `allow_duplicate` (default), `allow_duplicate_failed_only` (allows only when the previous execution is not Completed: Failed, Canceled, Terminated or TimedOut) and `reject_duplicate`, and conflict policies `fail` (default) and `use_existing` only (no `terminate_existing`); reuse checks only retained records so retention enforces deduplication. When conflict policy is `use_existing`, `on_conflict_options` can attach the start `request_id`, completion callbacks and links to the running activity; `attach_completion_callbacks` requires `attach_request_id`, and `attach_request_id` requires at least one completion callback or link. It accepts priority and fairness. It is limited to one task queue and has no schedule trigger, no bridge call start and no cron; use start delay for a one-time future job. Start delay applies only to the first attempt; option updates can change it before first dispatch. Start accepts completion callbacks, links, a propagated bridge serialization context and `request_eager_execution`; when eager execution is requested and enabled (`activity.enableEagerStart`, default true), not ignored for a start delay, and accepted, the response returns the first activity task directly with the task marked started (first attempt of a newly started activity only). Completion callbacks are off by default (`activity.enableCallbacks`, default false); when enabled, allowed callback kinds default to bridge callbacks (`[bridge]`; the reference callback kind mapping is in the audit), and callbacks must pass the callback URL/header validation. Worker-target `bridgeHandler` callbacks apply to Direct bridge calls (T36), not Direct Activities. Callbacks are invoked on terminal state with their state `Standby`, `Scheduled` or `BackingOff`, retry without a fixed attempt limit until success, non-retryable error or retention, and are bounded per execution (2,000 callbacks and 2 MiB total by default; 1 MiB source context per callback). Links are bounded at 10 per request, 4,000 bytes per link, 2,000 links and 2 MiB total per execution. `DescribeActivity` supports `include_input`, `include_outcome`, `include_heartbeat_details`, `include_last_failure` and `long_poll_token` (a token from a previous describe; requires a run ID; long-polls until state changes from the token state, returning a new token unless complete) and returns attached callbacks and their states. The Go SDK description adds `RawResponse` for the full server response, `ExecutionTime` on the list projection, `TotalHeartbeatCount` and static details accessors; payload-bearing fields are opt-in. The Direct Activity handle exposes `ID`, `RunID`, `Get`, `Describe`, `Cancel`, `Terminate`, `Pause`, `Unpause`, `UpdateOptions` and `RestoreOriginalOptions`; `UpdateOptions` returns the effective options and requires at least one change, while `RestoreOriginalOptions` is a separate call because the server forbids combining restore with individual changes. `PollActivityResult` waits for completion and returns the run ID, outcome and propagated bridge serialization context. It appears in the catalog with `ExecutionKind = 'Activity'`, `ExecutionStatus` including `Paused` (queryable with `ExecutionStatus = 'Paused'`), `ActivityId`, `ActivityType`, `ExecutionTime` set to first task dispatch (a start delay pushes it past `StartTime`), and the N08 principal fields. Those principal fields are returned by describe APIs only, not by list APIs, and the UI Principals section appears when at least one principal has a name. Workflow-structure attributes such as workflow type, history length, history size, parent and root workflow IDs are not set. Lifecycle controls: start, execute (wait for result), result (wait), describe (optional long-poll), list, count, cancel (request cancellation), terminate, delete (asynchronous; terminates a running execution first), pause, unpause, reset, update options, and manual complete or fail by activity ID (A12; async completion from outside the worker). Batch operations are cancel, terminate and delete only; batch complete, fail, pause, unpause, reset, update options and workflow-structure operations are unsupported. Retention equals the namespace retention. Direct Activities are durable and fully visible. The X01 jobs fast path skips history for raw throughput, and the UI explains the trade-off.

### 7.17 Releases and builds (Q05, W22, W25, Q09)

#### Model

a release (a name) has builds (release name plus build ID). A release is created explicitly through the API/CLI or lazily the first time a worker polls with that release name and a build. Each release has one *current* build that receives new executions (a release with no current build starts executions unversioned), optionally one *ramping* build that receives a percentage of new executions chosen by hashing the workflow ID (`0` to `100`, and `100` does not make a build current), and a per-build status: inactive (a worker polled it but it never became current or ramping), active (current or ramping), draining (stopped being current or ramping while open pinned executions remain; may briefly have no open pinned executions because status is refreshed periodically), drained. All new executions and `following` executions start only on the current or ramping build. Workers declare release name, build ID and default behavior when they poll. A release can be deleted only when it contains no builds. Releases themselves are never garbage-collected; builds are.

#### Behaviors

a workflow type uses `pinned` (stays on the build it started on until it closes) or `following` (the reference's Auto-Upgrade: moves to its target build at its next workflow task, which requires replay compatibility). The default behavior may be `unspecified`; a workflow type with a version and unspecified behavior must receive one from its registration options or the worker default, otherwise workflow registration returns an error. A per-execution build override (W22) is `pinned`, `one_time`, `following` (the reference `auto_upgrade`) or `unspecified` to clear. `pinned` and `one_time` name a target release and build; `one_time` moves the workflow to that build until its next workflow task completes there, then the workflow follows its normal behavior. A `following` override changes behavior immediately; `unspecified` removes a previous override and restores the workflow type's behavior. A workflow execution options update with priority and/or override appends `ExecutionOptionsUpdated`.

#### Inheritance

`following` workflows never inherit a version. A pinned workflow passes its build to a pinned child when the child's task queue belongs to the same release: the child's first workflow task runs on the parent's build; a pinned child stays pinned to it, while a `following` child changes to `following` after the first task completes; if the child's task queue is not in the same release, no inheritance occurs and the child starts on the current build of its own task queue's release. A `following` parent's child inherits no initial behavior and starts on the current build of its release. On rollover: a pinned workflow's build is inherited across the rollover chain when the new run's task queue belongs to the same release; a `following` workflow inherits nothing. On retry: a run inherits a pinned build only if the retried run is effectively pinned, it inherited a pinned build when it started (child of a pinned parent or rollover of a pinned run) and it runs on a task queue in the inherited build's release; otherwise it inherits nothing. Cron runs never inherit base versioning behavior or version. A pinned override inherits across children, crons, retries and rollover only when the new workflow's task queue belongs to the override's release; the override takes precedence over any inherited base build. Activity behavior: workflow activities normally start on the workflow's build (pinned workflow = pinned build; following workflow = target build, and the workflow execution moves to the target build immediately before starting the activity if different). Independent activities start on a task queue that is not a member of the calling workflow's pinned or target release; they run on that task queue's current or ramping build independently (or unversioned if that queue is unversioned). The target build is current or ramping according to the workflow ID's ramp hash.

#### Routing

a workflow task goes to pollers of the execution's pinned build, or of the target current/ramping build for `following` executions. Task queues and builds keep separate backlogs and pollers. Unversioned in-flight executions migrate on their next workflow task after a current build is set, adopting the behavior configured for their workflow type. Pinned blocking: if workers for the current or ramping build are down, tasks block in the queue rather than partially ramping to old workers. A `following` workflow learns its target build changed only lazily at its next workflow task: the task metadata flag (`TargetBuildChanged`) is refreshed after each workflow task completes. Sleeping workflows do not proactively receive the flag; a signal or other delivered task wakes them so the next task can observe it. Rollover onto a new build is opt-in: `NewRolloverError` accepts options with `InitialBehavior: following` (the reference's `InitialVersioningBehavior=AutoUpgrade`); the new run starts with `following` and uses the target build, and workflow input must remain compatible with the new code or its first task fails.

#### Ramping and drainage

the engine periodically refreshes drainage status by counting open pinned executions, updating `last_checked_time` on each refresh. Expose reachability, build pollers and drainage status in the API and UI. Setting a current or ramping build fails if its expected task queues are not polled or the build has no pollers, unless the caller supplies the override flags (`--allow-no-pollers`, `--ignore-missing-task-queues`, `--unversioned`). Deleting a build requires that it is not current or ramping, has no active pollers, and is not draining; `--skip-drainage` ignores only the last requirement. Closed workflows that can still be queried may need their pinned workers kept until retention expires.

#### Build limit

a release holds at most 100 builds by default (dynamic config). When a 101st build is created, the engine garbage-collects the oldest drained build that has had no pollers in the last 5 minutes; if none qualifies, the request fails with `ResourceExhausted` cause `ReleaseLimits`.

#### Ownership and metadata

a release has an optional owner identity (the reference's manager identity), empty by default. While set, release mutations must come from that identity or an admin; `owner set --self` uses the caller's identity, `owner set --owner-identity <id>` sets an explicit identity and `owner unset` clears it (both confirm unless `--yes`). Build metadata is key-value JSON; update accepts set pairs and remove-entries keys. Build compute configuration supports multiple named scaling groups, create/update/describe/remove provider commands, and provider changes reset the scaler settings (section 7.25).

#### Moves

reset with move (W25) resets an execution and assigns it to a chosen build in the same operation; reset with update options applies a build override atomically after reset. Reset and rollover preserve `first_run_id`/`original_execution_run_id` semantics as specified in section 7.8. A child workflow may also carry its own build override in child workflow options (reference server 1.32+), applied at start without changing the parent's behavior; the one-time override helper applies a build for one workflow task and then restores the workflow's normal behavior.

#### Version selection preference

the Go worker option `PreferredVersionProvider` can choose which supported version a new `VersionGate` marker records without changing replay safety. It receives workflow info, change ID and the minimum/maximum supported versions, returns a desired version and whether to clamp it into the supported range; returning nothing selects the maximum supported version. It runs only for a non-replay first marker, a panic fails the workflow task, and the default behavior remains the maximum supported version. Replay always returns the recorded marker version.

- Tests: roll out, ramp to 10%, roll back, and show that a `pinned` execution survives a rollout while a `following` one moves; deleting a draining build fails unless drainage is skipped; a 101st build garbage-collects the oldest drained poller-free build; a sleeping pinned workflow does not see a target-build change until a task wakes it.
#### System release workflows

the server owns the built-in release and build state workflows (`chronos-sys-release-workflow` and `chronos-sys-release-build-workflow`) that maintain release/build membership and redirects; the build-id scavenger (`build-id-scavenger`) cleans obsolete build IDs. These system executions are ordinary workflows in the system namespace and their history is the source for release diagnostics; the reference system workflow names map through the compatibility layer and the complete inventory is in `docs/parity/system-workflows.csv`.


### 7.18 Bridge (T13, T14, T31, T32, W24)

#### Endpoint registry

a cluster-scoped registry of endpoints with unique names; creating a duplicate name fails. An endpoint maps a name to a target namespace and task queue (both required together), or to an external URL (experimental), and carries a Markdown description (length-limited; update patches unspecified fields, accepts a description file or `--unset-description`). The name is immutable and is the name workflow code uses to invoke calls; everything else is editable. Endpoint names are unique within the registry; a self-hosted reference registry is scoped to one cluster, while the managed service scopes names per account. Changing the target namespace routes new calls to the new target: cancellation requests for in-flight calls route to the new target, while in-flight asynchronous calls and their completion callbacks still point to the original handler namespace. A signal-or-start call received during or after the change can start a duplicate workflow in the new namespace, so change the target only after the old target has drained. Each endpoint has a caller access policy (T32): Chronos always enforces a caller-namespace allowlist, empty by default so no caller is allowed even from the target namespace, and exposes it in the API and CLI. The reference managed service offers a comparable allowlist; self-hosted reference deployments rely on custom authorizers instead, so Chronos treats its default-deny allowlist as a safer extension while still applying the configured authorizer.

#### Caller side

the workflow command `ScheduleBridgeCall` (endpoint, service, call, input, schedule-to-close timeout, headers, cancellation type) produces the bridge call events in section 5. Caller workflows may be in another namespace or cluster. Multi-level calls (a handler workflow calling another bridge endpoint) are supported.

#### Timeouts and retries

a call has a schedule-to-close timeout and maximum (Chronos default maximum unlimited (`0`), configurable by dynamic config (`bridge.maxScheduleToClose`); the reference self-hosted default is also `0` = no limit, with the reference key mapping in the audit, while the managed reference service caps it at 60 days), an optional schedule-to-start timeout (zero/unset means none; server 1.31+ behavior in the reference; timeout type `schedule_to_start`), and for asynchronous handlers an optional start-to-close timeout (zero/unset means none; applies to the handler's async work; timeout type `start_to_close`). Reference bridge limits: single request timeout 10 seconds, minimum remaining request timeout 1.5 seconds, minimum remaining dispatch timeout 1 second, 30 concurrent pending operations per workflow, service and operation names at most 1,000 bytes, operation token at most 4,096 bytes, total header size at most 8,192 bytes, request headers named `request-timeout` or in the server's disallowed header list are rejected, retry backoff starts at 1 second with a 1-hour maximum and no expiration, and cancel-request completion events are recorded by default. Schedule-to-close covers the full lifecycle; a timeout surfaces as `TimeoutError` with the corresponding kind. A synchronous handler must complete within a 10-second handler deadline; if it times out, the call retries until schedule-to-close. The server retries failed call delivery with a built-in retry policy that is not caller-customizable: retryable errors are `ResourceExhausted`, `Internal`, `Unavailable`, timeouts and unknown errors; non-retryable are `BadRequest`, `Unauthenticated`, `Unauthorized`, `NotFound`, `NotImplemented`, `UnsuccessfulOperationError` and non-retryable application failures. Delivery is at-least-once. Exactly-once handler behavior is achieved by handler workflow ID reuse with `reject_duplicate`.

#### Circuit breaker

per caller-namespace and endpoint pair. It opens after 5 consecutive retryable errors (timeouts count), stays open 60 seconds, then allows one probe (half-open) claimed atomically under the breaker mutex — all other callers fail fast while open or probing: success closes it, failure reopens it for 60 seconds. Its state (including `Blocked`) appears in describe and the UI.

#### Handler side

the engine dispatches a task of kind `bridge` to the handler's task queue (`PollBridgeTasks`). A handler answers synchronously with the result, or asynchronously by returning a call token and completing later through the callback. The handler SDK provides sync and workflow-run operation builders, a handler-error type with retryable and non-retryable kinds, and an unsuccessful-operation error carrying state and failure. Payloads use the caller's and handler's payload converters and codecs; the public HTTP format follows the public cross-namespace RPC specification (its HTTP mapping is recorded in `docs/PARITY_AUDIT.md`) so any compliant handler works. Record deviations.

#### Callbacks

`POST /namespaces/{namespace}/bridge/callback` with a signed token. Delivery uses the outbox with retries and backoff and is idempotent. Callbacks attached to a workflow (W24) are bounded by a per-execution limit; a handler workflow rollover copies existing callbacks to the new run and the previous run's callbacks remain in `Standby` indefinitely. Cancellation of the caller workflow propagates to pending calls and their handler workflows (a canceled handler becomes a Canceled failure); caller termination abandons pending calls without sending cancellation to the handler. Callers may attach multiple callers to one handler workflow with ID `use_existing`; handler delivery is at-least-once, and exactly-once behavior comes from handler ID reuse with `reject_duplicate`. A termination of a caller abandons pending calls without cancellation; a termination of a handler abandons them without notifying the caller as a cancel request.

#### Serialization context (T32)

introduced in reference server 1.33.0. The server stores a bridge serialization context (endpoint, service, operation) with each call, handler workflow, handler update, Direct Activity or Direct bridge call started by a handler, and returns it to late readers so a handle fetched by ID decodes with the context the caller used. Dataconversion and failure converters and codecs receive the context per payload exactly as follows: operation input, synchronous result and failure use the bridge context; the result and closing failure of a workflow started by the handler use the bridge context; the started workflow's input, annotations, signals and queries use the workflow context; an update sent by the handler uses the bridge context for its result, failure and rejection and the workflow context for its arguments; a Direct Activity started by the handler uses the bridge context for its result, failures and heartbeat details and the activity context for its input. A handler completing a Direct Activity asynchronously reads `activity.Info.BridgeSerializationContext` and passes it in the completion or heartbeat options, because the completing client has only the task token. Local activity results use an activity serialization context marked local. With `use_existing`, a handler reuses a running workflow or Direct Activity with the requested ID; that execution keeps its original serialization context (or none if it did not start from a handler), so a caller through a different endpoint can select the wrong codec key and fail to decode. Workflow IDs and Activity IDs must therefore be unique per endpoint and must not be started with the same ID outside the handler; Direct bridge calls started with `use_existing` follow the same rule. Separate encrypt keys by endpoint or include the key ID in payload metadata.

- **Links:** caller and handler executions link to each other, shown in the UI.
#### Direct calls (T14)

a client starts a call without a caller workflow, with its own operation ID space, conflict policy (`fail` default, `use_existing`, `terminate_existing`) and reuse policy (`allow_duplicate` default, `reject_duplicate`), request ID for transport deduplication, and catalog attributes (endpoint, service, operation, status, start and close times). It uses the same services, handlers and timeouts, but has no event history and no workflow-parent events; its state is a mutable-state record with principal fields, links and callbacks. When conflict policy is `use_existing`, `on_conflict_options` can attach the start request ID, completion callbacks and links to the running call (`attach_completion_callbacks` requires `attach_request_id`; `attach_request_id` requires at least one callback or link). Operations: start, execute (wait), result, list (`ListBridgeCalls`, with filterable catalog attributes including call ID, run ID, endpoint, service, call, request ID, start time, execution time, close time, status, duration and state transition count), count (`CountBridgeCalls`), describe (supports `include_input`, `include_outcome`, long-poll token requiring a run ID, and returns callbacks), poll result (`PollBridgeCallResult`: waits for a requested stage, returns run ID, current stage, operation token, bridge serialization context and terminal outcome), cancel, request-cancel, terminate, delete. `CountBridgeCalls` counts executions, not queued handler tasks. It supports completion callbacks (T31). Limitations: no schedules, no reset, no batch `--query` cancel/terminate/delete, no operator actions from catalog list pages, and no starting from a handler as a nested call; single-execution cancel, terminate and delete target the call by ID and run ID. Global and multi-region namespaces do not support Direct bridge calls: although the current service API lists the Direct call methods for selective forwarding, standalone calls are unsupported on those namespaces. Delete is supported by the server and by the reference CLI from v1.10.0, while the reference SDKs do not expose delete yet; Chronos implements delete in its Go bridge client as a documented extension. The reference CLI provides the direct call command group from v1.9.0. Direct calls are enabled by default in current self-hosted server source (`bridge.enableStandalone=true`), while local-development documentation may show the explicit enabling flag and the reference UI requires the standalone-operations feature flag; Chronos enables the server feature by default and exposes the UI toggle. The reference list and poll RPCs for standalone calls map to `ListBridgeCalls` and `PollBridgeCallResult` (mapping in the audit).

#### Direct call callbacks (T31)

a Direct call can carry one or more completion callbacks at start, and more callbacks can be added to a running call by sending a start request with the same operation ID and conflict policy `use_existing`. Each callback names a task queue, service and operation in the same namespace as the Direct call (no endpoint). When the call closes for any reason (success, failure, timeout), each callback starts the named handler call; handlers finish within the 10-second deadline and return no value, and the callback succeeds as soon as the handler returns without waiting for any workflow or activity it started. Callback states are `Standby`, `Scheduled` and `BackingOff`; delivery retries without a fixed attempt limit until success, a non-retryable error, or retention. Source context is at most 1 MiB per callback and all callbacks on one execution total at most 2 MiB. Callbacks are off by default in self-hosted mode and enabled by adding the bridge handler kind `bridgeHandler` to `bridge.enabledCallbackKinds` (default empty); a callback operation backed by a handler Direct Activity also needs `activity.enableCallbacks=true`. The namespace capability `direct_bridge_call_handler_callbacks` is true only when standalone bridge calls are enabled and the bridge handler kind is enabled. The worker callback target uses the same namespace, never an endpoint; callback links include a link back to the source operation. Handler retries continue without a fixed attempt limit until success, a non-retryable error, or retention, and the handler is idempotent because delivery is at-least-once. The reference docs expose callbacks for Python SDK 1.38.0+, TypeScript 1.28.0+ and .NET 1.23.0+ and state that Go and Java do not support them; the current Go SDK source adds experimental completion notification request/result/response types for internal system services, but does not yet expose the documented public standalone-callback workflow. Chronos requires full callback handler support in the Go SDK and the Tier 2 TypeScript SDK as an extension, and `DescribeBridgeCall` returns each callback's state (the reference service API's describe method returns the callback list while its SDK describe methods do not).

- Cross-namespace calls come first. Cross-cluster calls come after T11.

### 7.19 Multi-cluster replication and failover (T11, N07)

This is the hardest row (experimental in the reference system; Chronos supports it as a full row). Build it last and test it with two real Postgres instances.

#### Versions

each cluster has a name and an initial failover version, with a shared version increment. Every history event and namespace carries a version. On failover to another cluster the namespace version advances to the smallest version that is at least the old version and matches the new cluster's initial version modulo the shared increment (for example initial versions 1 and 2 with increment 10: 1 to 2, then 2 to 11). A cluster may mutate a workflow's history only when the namespace version belongs to that cluster and the last event's version is at most the namespace version. Each execution keeps a version history: the version of every event, compressed into segments of event ID range and version.

#### Replication

the active cluster inserts `replication_tasks` in the same transaction as each change. Passive clusters pull them over the API (`GetReplicationMessages`), apply events idempotently with version checks, and rebuild mutable state. Tasks record the failover version and event ID of the state that created them; processing rejects a task from a superseded history branch. Standby clusters reject writes with an error naming the active cluster, but allow all catalog reads (which may lag replication), single-entity describes, and request redirection to the active cluster when the redirection policy is enabled; redirection is off by default.

#### Global namespaces

a namespace lists its clusters and an active cluster, with replication state `normal` or `handover`. `handover` pauses workflow mutations and task processing while catching up. Replicated data: namespaces, executions and histories, schedules, indexed attribute definitions, live-stream state carried in history, completion callbacks. Handover is run as a built-in system-namespace workflow that takes allowed lagging seconds, allowed lagging tasks and a handover timeout: it waits for the lag condition, sets `handover`, drains, makes the destination active and restores `normal`; if the destination cannot catch up in time it restores `normal` without changing the active cluster.

#### Failover

graceful via the handover workflow, and forced by updating the active cluster directly when the active cluster is unavailable. After a forced failover, compare version histories on reconnect, keep the branch with the higher failover version, store the losing tail in a conflict record, and reset the execution to the last common event, re-applying signals where possible. Conflict resolution can roll back committed work and cause an activity to execute again, so activities must be idempotent. Failback uses the same path. Verify namespaces, histories, mutable state, schedules, and indexed attributes all converge.

#### Tests

kill the active cluster, fail over, fail back. Assert that no event replicated before the kill is lost, no divergent history remains after conflict resolution, no task from a superseded branch is applied, and redirection sends writes to the active cluster. Inject partitions with `toxiproxy`.

#### System migration workflows

catch-up and replication repairs run as built-in system workflows: `catchup`, `force-replication`, `force-replication-v2`, `force-task-queue-user-data-replication`, `namespace-handover` and `namespace-handover-v2`. They execute in the system namespace, use the system worker, and are observable through the normal history and admin diagnostics.


### 7.20 Archival (N05)

Archival is experimental and copies closed workflow histories and catalog records from Postgres to blob storage, per namespace, asynchronously. It is configured at the server level (history and catalog archival states, reads enabled, provider configuration) and at the namespace level (state enabled or disabled, and a URI); it is enabled only when both levels enable it. If a namespace has no URI, the server default namespace URI applies. Each namespace has one URI of the form `file://`, `s3://` or `gs://` (or a custom archiver provider), and the namespace URI becomes immutable once set; state can toggle. The local filesystem provider is for development and does not support read APIs. When an execution closes, the engine schedules archival of its history and catalog record for an asynchronous task after a randomized delay of up to 5 minutes (capped by namespace retention); the reference schedules the retention deletion task only after archival succeeds, and archival failures retry indefinitely, so the closed execution can remain in Postgres alongside the archive until retention cleanup. The archiver writes the history (gzipped JSON lines) and catalog record under the deterministic key `<namespace>/<workflow_id>/<run_id>`. A custom archiver interface supports progress between retries and non-retryable errors. In a global namespace archival runs on the active cluster first and later on a standby after a history check that avoids archiving again. Archived reads: `ListArchivedExecutions` maps the reference archived-list method (mapping in the audit); `GetArchivedHistory` reads archived history explicitly, and `GetHistory` accepts `skip_archival` (mapping the reference archived-read flag in the audit) and falls back to archived history when live history has been removed by retention; `workflow show` uses the same fallback. Test with the local filesystem and a MinIO container.

### 7.21 Dynamic configuration, rate limits, system limits (D01, L01, L02)

#### Dynamic config

every numeric limit, timeout default and feature flag in this document is a key with a default. Values come from a file and the `dynamic_config` table, and are re-read by a poller whose default interval is 10 seconds and whose configured minimum is 5 seconds (the reference poller is `dynamicconfig.client.pollIntervalSeconds`, default 10s, minimum 5s). Keys may carry constraints on namespace (`namespace`), task queue name (`taskQueueName`) and task type (`taskType`: `workflow` or `activity`); the most specific matching constraint wins. Provide list, get and set through the admin API and CLI, expose a validation error for unknown keys or malformed values, and use the complete key/scope/default reference table in Appendix A.1 (generated from the pinned source and translated to Chronos product names). Feature flags include workflow pause (default false), fairness (default false), priority ordering, workflow event principal attribution, Direct Activity principal attribution, activity rules (default false, 10 rules per namespace), worker heartbeats (default true), worker commands/worker settings (default true), virtual time for workflows and schedules (both default false), durable worker heartbeats (default false), standalone activity operator commands (default false), Direct bridge calls (`bridge.enableStandalone`, default true), bridge handler callbacks (`bridge.enabledCallbackKinds`, default empty; add `bridgeHandler` to enable), workflow-side signal-or-start (`history.enableSignalOrStartFromWorkflow`, default false), and request-ID signal backlink tracking (`history.enableSignalBacklinks`, default false; requires the new workflow state machine and fleet-wide enablement). Callback source context is bounded by `callback.bridgeHandler.sourceContext.maxSize` (default 1 MiB) and `callback.totalMaxSizePerExecution` (default 2 MiB). Chronos uses one callback engine and applies the observable enabled-kind and limit settings.

#### Gateway rate limits

service request-rate limits (RPS) are separate from persistence query-rate limits (QPS). At the service boundary a token bucket applies per namespace and per API category (start, poll, signal, query, catalog read, admin), plus a per-namespace request limit, a cluster-wide request limit and per-service RPS limits (gateway, engine/history and dispatcher). Persistence QPS limits cap store queries independently per service host. Defaults for both are in Appendix A. Excess requests fail with `ResourceExhausted`, a cause from Appendix D.3 and a retry-after hint. Worker poll limits are separate. The catalog, schedule, batch and worker listing APIs share the catalog rate limit and are eventually consistent in the reference system; Chronos serves them from its strongly consistent catalog (X07).

#### System limits (L02)

payload size, history size and event count, pending activities, pending child workflows, pending signals, pending cancel requests, signals per execution, updates in flight and total, callbacks, identifier length and bounded failure and identity strings, each with defaults in Appendix A. `limit.maxIDLength` (1,000) applies to identifiers and names including namespace, failure reason, identity and request ID. Batch jobs have a default concurrency of 1 per namespace in self-hosted mode. Exceeding a limit returns a resource-exhausted error or fails the task with a cause from Appendix D.

#### System operations workflows

the system worker runs built-in workflows for large batch operations (`chronos-sys-batch-workflow`, `chronos-sys-batch-workflow-protobuf`), schedule processing and invariant scanning (`chronos-sys-scheduler-workflow`, the three `schedule-invariants-*` scanners), parent close policy (`chronos-sys-parent-close-policy-workflow`), dead-letter queue processing (`chronos-sys-dlq-workflow`), dummy diagnostics (`chronos-sys-dummy-workflow`), task queue/history/execution scanners (`chronos-sys-tq-scanner-workflow`, `chronos-sys-history-scanner-workflow`, `chronos-sys-executions-scanner-workflow`), and namespace deletion and resource reclamation (`chronos-sys-delete-namespace-workflow`, `chronos-sys-reclaim-namespace-resources-workflow`, `chronos-sys-delete-executions-workflow`). The replay-test helper workflow `HelloWorld` is an internal worker fixture and not a server system workflow.


### 7.22 Start delay, user metadata, upgrades (W21, W23, T21, T22)

#### User metadata

workflow start accepts static summary (single line, at most 200 bytes) and static details (multi-line, at most 20,000 bytes), both sanitized Markdown rendered in the UI with no images, raw HTML or scripts. Workflow code can read and update current details (`CurrentMetadata`/`SetCurrentMetadata`), exposed through the `__chronos_metadata` query and the metadata tab. Activities and timers accept a summary (at most 200 bytes) stored on their scheduled events. Empty summary or details clears the field. The metadata is stored in the start and scheduling events.

#### Server configuration

a server configuration file loads every service role (`gateway`, optional internal gateway, dispatcher, background worker and engine) with gRPC and membership ports that must be identical across hosts. Membership bind uses either `bindOnLocalHost` or `bindOnIP` (not both); the broadcast address is IPv4; `global.membership.maxJoinDuration` defaults to 10 seconds. A separate public client address cannot coexist with an internal gateway role. Metrics providers are StatsD (host and port, prefix, flush interval default 300ms, flush bytes default 1,432) and Prometheus (framework `tally` default or `opentelemetry`, listen address, handler path default `/metrics`), with global prefix, tags and excluded tags; pprof has a configurable port. TLS has server sections for inter-service and gateway traffic (`certFile`, `keyFile`, `requireClientAuth`, `clientCaFiles`) and client sections (`serverName`, `rootCaFiles`); when client authentication is on, every role needs an inter-service certificate and presents its own server certificate as client certificate, certificates have no EKU or both server and client auth, and CA lists follow the role rules. Authorization settings default authorizer and claim mapper to their built-in implementations, audience to empty, header name to `authorization`, JWT key source URIs with refresh interval 0 (load once), and remote-cluster auth requirement to false (fail closed when true). Persistence configuration fixes `numHistoryShards` at first run and names default, catalog, secondary catalog and datastore connections with plugin `postgres` (non-Postgres plugins are excluded) plus connection attributes and TLS. Logging defaults to stdout at info with optional output file. Cluster metadata fixes the current cluster name and failover-version increment, defaults global namespaces off, and lists cluster endpoints. The redirection policy defaults to `noop` and can forward selected APIs or all APIs; selected forwarding lists workflow, Direct Activity and Direct bridge methods, but Direct bridge calls remain unsupported on global namespaces. Dynamic configuration file polling has a configured minimum of 5 seconds. Archival config at server and namespace-default level uses `filestore`, `gstorage`, `s3store` or a custom provider; a local filesystem provider is development-only and has no read API.

- **Admin API:** cluster info, remote cluster list, namespace operations, indexed attribute definitions and bridge endpoint management.
#### Upgrades

schema migrations are versioned. Each instance checks the schema version at startup and refuses to start if the schema is older than it requires or newer than it supports. Support in-place rolling upgrades one minor version at a time: first upgrade to the latest patch of the current minor, then the next minor's latest patch; update persistence and catalog schemas before rolling binaries one service at a time (gateway, background, dispatcher, engine is a safe order), verify health after each version, and never split traffic across versions or use replication to upgrade. Persistence shard count is fixed at setup; changing the configured value logs a warning and the stored count wins. The server can run version-gated background data migrations at startup, so skipping a minor version is unsupported. Tested with an N-1 server against an N schema and a full upgrade rehearsal on every supported Postgres major version.


### 7.23 Live streams (W26)

A live stream is a durable event channel hosted inside one workflow. A workflow has at most one stream, addressed by its workflow ID.

#### Log

the SDK keeps an append-only list of `(topic, data)` entries in workflow state, each with a monotonically increasing global offset. Because it lives in workflow state it is replay-safe and carried across rollover. The SDK registers one signal (`__chronos_stream_publish`), one update (`__chronos_stream_poll`) and one query (`__chronos_stream_offset`). Topics are implicit and created on first publish.

#### Publishing

the workflow appends synchronously. Activities and external clients publish through a client-side buffer that flushes as one signal per batch interval (default 2 seconds, optional `max_batch_size`, and a per-publish `force_flush` flag that wakes the flusher immediately). Each client has a publisher ID and a monotonic batch sequence; the stream keeps dedupe state per publisher and sequence number, so a retried signal lands at most once. The dedupe is at the signal layer: each activity attempt creates a fresh publisher client, so events from a failed attempt are visible and a retry must send a retry sentinel with `force_flush` on attempt 2 and later. Dedupe state is carried across rollover and pruned at each rollover to entries newer than the publisher TTL (default 15 minutes). The publish retry window (default 10 minutes) must be shorter than the TTL.

- **Ordering:** one total order fixed at write time. Events from one publisher keep publish order, and interleaving across publishers is the order in which the workflow received the signals.
#### Subscribing

a subscriber attaches by workflow ID, may filter by topics (empty means all), and long-polls with the poll update, which blocks until events exist past its offset. A response is capped at about 1 MiB (a single larger item is admitted alone), and the subscriber polls again immediately when capped, otherwise after a 100ms cooldown. Subscribers keep their own offsets, can disconnect and resume, and follow rollover chains automatically. Subscribing from inside the host workflow is not allowed. A subscriber that crashes before saving its offset reprocesses one batch.

#### Log management

`truncate(up_to_offset)` drops entries from the in-memory log and from the carried state but not the publish signals already in history. A subscriber below the new base is silently advanced to the current base. Rollover is the only way to shrink history. The SDK provides a rollover helper that drains waiting subscribers, waits for in-flight handlers and carries the stream state, and a publisher fails with a truncation error when its offset falls below the base.

- **Delivery semantics:** exactly-once publishing within the dedupe window, total ordering, and visible activity retries as above. Events still in a client buffer are lost if the process crashes.
#### Closing

end of stream is an application concern. Publish a sentinel event, then either sleep 30 seconds before returning or wait for a subscriber acknowledgment signal with a timeout. A subscribe iterator exits cleanly on any terminal status without distinguishing which one, and callers describe the workflow to learn which one. Ownership: the client publisher owns its flusher goroutine — `Close(ctx)` stops the ticker, performs a final flush and waits for the flusher to exit, and publishing after close returns an error; a blocked subscribe poll selects on the caller's context, so subscriber disconnect cancels it (section 18).

#### Chronos extension

the gateway serves `GET /v1/streams/{workflow_id}?topic=&from_offset=` as Server-Sent Events, so browsers can subscribe without an SDK. It stores no state: the offset is the cursor, and `Last-Event-ID` resumes.


### 7.24 Payload offload (D02)

#### Pipeline

payload converter, then payload codec, then offload. Offload therefore stores already-encrypted bytes. A payload whose serialized size, including metadata, reaches or exceeds the configured threshold is offloaded: the driver uploads it and stores a small claim (key-value pairs the driver uses to find the payload) in its place. Smaller payloads stay inline. The default threshold is 256 KiB and is configurable per client and worker; `0` is interpreted as the default 256 KiB, while a threshold of `1` (byte) offloads every payload. A payload larger than `MaxPayloadSize` (default 50 MiB) is rejected. Payloads are encoded and offloaded per task; all payloads of one task are uploaded or downloaded concurrently through bounded errgroups (concurrency permits are acquired before any goroutine starts, honouring the driver limits below; results are collected by payload index).

#### Drivers

the driver interface is `converter.StorageDriver` with `Name() string` (unique name stored in each claim), `Type() string` (stable type identifier, for example `aws.s3driver`, `gcp.gcsdriver` or `local-disk`), `Store(ctx, payloads, info) -> one StorageDriverClaim per payload`, and `Retrieve(ctx, claims, info) -> payloads`. Workflow info is passed as `StorageDriverWorkflowInfo` and activity info as `StorageDriverActivityInfo` via the context target. Built-in first-party drivers are Amazon S3-compatible storage (including multi-region access points, ARN and SigV4A; driver name default from the S3 driver, with a `DriverName` option for distinct names and region diagnostic metadata on errors) and Google Cloud Storage (with a `DriverName` option for duplicate-driver setups). The local-disk filesystem driver is a Chronos sample/development driver, not a reference built-in. Client options are `converter.ExternalStorage{Drivers, PayloadSizeThreshold, DriverSelector, Concurrency}`. Multiple drivers require a selector implementing `StorageDriverSelector`; distinct driver names are required, the selector chooses a driver or returns nil to keep a payload inline, and a nil selector uses the first driver. A claim records which driver can retrieve; unselected drivers still retrieve claims they stored. `Concurrency` carries `MaxDriverOperations` (default 64 concurrent operations per client or worker when 0) and `MaxOperationsPerMessage` (default 8 when 0). Store and selector calls receive a context containing the triggering context, namespace, target info (workflow, Direct Activity, or bridge operation endpoint/service/operation) and a driver limiter; retrieve calls receive cancellation and deadline with no caller values and a claim limiter. Drivers use `GetLimiter()` and wrap operations in `Permit`; a nil limiter is a no-op and permits must not nest. Storage references are encoded with payload codecs; a custom converter exposes its codec stages through `PayloadCodecProvider`. Offloading or retrieving payloads updates the execution's `ExternalPayloadCount` and `ExternalPayloadSizeBytes` catalog attributes in the same transaction as the state change so catalog filters always reflect the current externalized payloads. New storage references are marked and codec-encoded when a driver is configured; clients without external storage can still read them. The full payload HTTP handler takes `PayloadHTTPHandlerOptions{Codecs, ExternalStorage}`; the legacy pre-storage/post-storage codec fields are removed.

#### Object identity and storage

the object key includes namespace, workflow ID, run ID and payload hash so a repeated store of the same payload in the same run reuses the object. The store must be reachable from every client, worker and codec endpoint that may upload or retrieve. Two configured drivers upload and download concurrently. On retrieve the driver verifies content against the recorded SHA-256 hash.

#### Failures

a driver error fails the current workflow task or activity attempt. It is not retried inside the attempt. The activity retry policy and workflow task retry then govern the retry; the reference workflow task failure cause `EXTERNAL_STORAGE_FAILURE` maps to the Chronos `OffloadFailure` cause (and the failure reason is `ExternalStorageError` on failed-task metrics), while the workflow or activity failure carries an application failure of type `ExternalStorageError`. A codec failure can opt into failing only the current workflow task instead of the execution by returning `converter.WorkflowTaskFailureError` or `NewWorkflowTaskFailureError`; it applies to workflow input, result, rollover input, failure details, update results, marker data, summaries, and inputs of activities, children, bridge calls and external signals, and results of activities/children/bridge calls fail the task from the future even if workflow code handles the error. Other payload-reading APIs return it as an ordinary error, and outside workflow task processing it is ordinary.

#### UI and codec server

the UI shows the claim token. The UI backend retrieves through the configured drivers and decodes through the codec endpoint, or calls the codec endpoint's `/download` endpoint when payload offload is configured on the codec endpoint. The codec server exposes `NewPayloadHTTPHandler` for the Web UI and CLI (full encode-store-encode and decode-retrieve-decode pipeline, including `/download` and `/decode?preserveStorageRefs=true` to skip retrieval) and `NewPayloadCodecHTTPHandler` for remote workers; the two are configured separately with the same codecs (using the full handler as a worker codec target is unsupported). Requests carry an `X-Namespace` authorization header.

#### Lifecycle

the server never deletes offloaded objects; retention cleanup does not remove object-store data. Document the required object TTL, which must be longer than the maximum workflow run timeout plus the namespace retention. **Chronos extension:** a `chronos offload gc` command and a background job that track claims in an `offload_refs` table and delete objects whose executions were deleted, with a dry-run mode.


### 7.25 On-demand workers and the release controller (T15)

#### Compute configuration

a build of a release may have one or more *scaling groups*, each identified by a key (default `default`), with a compute provider that starts workers and scaler settings. Providers: AWS Lambda (function ARN; assume-role ARN and external ID unless role-skipping is set, both role fields omitted when skipped), Google Cloud Run worker pool (project, worker-pool region, worker pool, service account, minimum, maximum and initial instances, utilization target, scale-down stabilization, scale-up/down cooldowns, metrics poll interval), Modal function (app name, function name, environment, optional app version where `0`/omitted selects the current deployed version, and workspace ID for per-workspace OAuth; omitting workspace ID on update clears the selection) and AWS Bedrock AgentCore runtime (endpoint ARN; assume-role ARN and external ID unless skipped). Add a local process provider for `chronos dev`. Each scaling-group create/update/describe/remove command targets one scaling group; create on a new build's version and update on an existing one. A scaling group may carry an optional region ID (`--region-id`): it is used only while the namespace is active in that region; a build may have at most one scaling group per region and one group without a region (used in regions without a match). On update the supplied region replaces the existing region, and a region cannot be removed directly (remove the scaling group and add it again without the flag). Updating a scaling group replaces that group's compute configuration; switching provider resets scaler settings to the new provider's defaults, and a scaler flag omitted on update returns to its default. Compute-config describe prints configured provider resource identifiers (function/endpoint ARNs, assume-role ARN, Cloud Run project/region/pool/service account, Modal app/function/environment/workspace/version) but never AWS external IDs. The CLI v1.11.0 worker-deployment build commands supersede the older create-version/delete-version/describe-version/set-current-version/set-ramping-version/update-version-metadata/update-version-compute-config aliases, which are deprecated and hidden except through T10 compatibility. `--remove` removes one scaling group, or all scaling groups when `--scaling-group` is omitted (confirmation required for all). The version-level create/update command replaces the whole configuration. On-demand workers require a build/versioned worker setup and each running scaling group controller counts as a controller instance per build; the default limit is 100 controller instances per namespace (dynamic config).

#### Trigger

when tasks wait on a build’s task queues and no worker is polling, the background scaler invokes the provider. Later starts depend on backlog and rate settings. A worker controller instance is associated with one build and has a lifecycle independent of the workers it starts.

#### Scaler defaults (Lambda, AgentCore, Modal)

`scale_up_backlog_threshold` 0, `scale_up_cooloff` 100ms, `max_worker_lifetime` 10 minutes (600,000ms; 0 disables), `metrics_poll_interval` 60s (minimum 10s and at least the cooloff), `dispatch_rate_epsilon` 0 (disabled; at most 0.1) with `epsilon_confirm` 90s (must be greater than the metrics poll interval), `suppress_poll_interval` 90s, `suppress_scale_up` 120s (must be greater than the suppress poll interval).

#### Cloud Run defaults

minimum instances 0, maximum 30, initial instances 0, utilization target 0.8, scale-down stabilization 90s, scale-up cooldown 2000ms, scale-down cooldown 60000ms, and metrics poll interval 60s (minimum 30s and at least both cooldowns); each setting has its own default so omitted values use defaults. The deprecated legacy update command requires the five instance/scaler settings (`--min-instances`, `--max-instances`, `--initial-instances`, `--utilization-target`, `--scale-down-stabilization-ms`) to be passed together; the `compute-config` subcommands accept them independently, so omitted values use defaults. Scale-down stabilization uses a millisecond flag. On-demand scaling is off by default in self-hosted mode and each provider/scaling algorithm is enabled in dynamic config; each build with compute configuration runs one controller instance up to the namespace limit (default 100, configurable per namespace).

#### Provider behavior

a Lambda invocation is limited to 15 minutes; AgentCore microVMs run up to 8 hours with a default 15-minute idle timeout; Modal functions obey their function timeout; Cloud Run worker pools are long-lived. Workers on these providers poll, run tasks, and shut down when scaled in.

- **Credentials:** roles are assumed by the server with the external ID. Secrets never appear in history or logs.
#### Release controller

the separate Kubernetes release controller (`deploy/controller/`) reconciles `Release` (one per release), `BuildResourceTemplate` (one per templated Kubernetes resource), `Connection` (namespaced) and `ClusterConnection` (cluster-scoped) resources; legacy resource aliases are accepted only through T10. A `Release` declares the connection reference (`Connection` name or `objectRef` to `Connection`/`ClusterConnection`), namespace, pod template or named worker groups, rollout strategy and sunset policy. The controller hashes the pod template (or every group's name and template in name order) into the build ID, creates one Kubernetes Deployment per build (or one per worker group per build), injects connection address, build and group environment variables, registers the build with the release API, and deletes Deployments only after drainage and sunset. `ClusterConnection` secrets are resolved in each consuming `Release` namespace; a finalizer blocks deleting a `ClusterConnection` while referenced. `BuildResourceTemplate` renders one copy per active build Deployment (filterable by worker groups and version statuses), auto-injects deployment references and metric identity labels into empty selector fields, uses Server-Side Apply, and deletes copies when the build Deployment disappears. Worker groups share one release name and build ID so they ramp, promote, roll back and sunset together while scaling independently; a build is healthy for promotion only when every non-zero group is available. Rollout strategies are `Manual`, `AllAtOnce` and `Progressive` (ordered ramp percentage/pause-duration steps), with an optional gate workflow run once per workflow task queue in the target build using inline JSON input or a ConfigMap/Secret JSON reference; exactly one input source is allowed and the input must be a JSON object. Rollback is detected when the target build was current within the rollback detection window (default 1h, controller-wide setting overridable per release, `0s` disables, suppressed under `Manual`) and routes 100% immediately without gate/steps. Sunset scales down after `scaledownDelay` (default 1h) and deletes after `deleteDelay` (default 24h after drained); unused inactive builds are retired after scale-to-zero and no pinned work. Status conditions are `Ready`, `Progressing`, `Reconciling` and `Stalled` with reasons for invalid specs, missing connections/secrets, missing groups or waiting pollers; release names and build IDs are limited to 63 characters, worker-group names to 24 characters (`default` reserved), and generated Deployment names are shortened to at most 47 characters. The controller claims and reports the release owner identity (Q11); an operator can set the owner to themselves, make manual routing changes, then unset it so the controller reclaims ownership on its next reconcile. Provider/scaler and controller limits are in Appendix A/B.


### 7.26 Worker registry, worker settings, heartbeat protocol and graceful shutdown (Q10, Q14, T30)

#### Heartbeats

each worker sends `RecordWorkerHeartbeat` on an interval (default 60 seconds; the client option `WorkerHeartbeatInterval` accepts 1s to 60s inclusive or a negative value to disable, and 0 means the 60s default; values outside that range return an error from `client.New`). The first heartbeat is sent immediately at worker start, includes client identity and reports no elapsed time until a previous heartbeat exists. A heartbeat carries instance key, identity, host, process ID, SDK name and version, polled task queues by type, release and build, extension/plugin names and versions, status (`running`, `shutting_down`, `shutdown`), start time, heartbeat time, elapsed time, slots used and available by type (workflow, activity, inline, bridge), poller info per task type (current pollers, last successful poll time, autoscaling flag, target pollers), affinity cache hit/miss/size, extension and payload-driver names, environment info, session options (multi-session only; used to detect a dead multi-session worker), and activity binding changes (`activity_info` with cumulative unacknowledged operations). `worker.Info` returns a concurrent-safe snapshot of slot usage by kind, taken under one lock so all per-kind counts are consistent with each other. Client options `SDKName`/`SDKVersion` override SDK metadata on worker heartbeats and workflow task completions; environment info is reported once per worker on the first accepted heartbeat (Go runtime plus RoadRunner when linked, hosting environments such as Docker, Kubernetes and cloud platforms, and OS/architecture) and can be disabled with client option `DisableWorkerEnvironmentInfo`. A plugin reports its version through `SimplePluginOptions.Version` or a `Version() string` method. `HeartbeatVersion` carries the current version and last acknowledgement token. A registry entry expires after 5 minutes without a heartbeat (`matching.workerRegistryEntryTTL`), with a background eviction scan every 1 minute (`matching.workerRegistryEvictionInterval`), a 1-minute minimum eviction age under capacity pressure (`matching.workerRegistryMinEvictAge`) and a global maximum of 1,000,000 entries (`matching.workerRegistryMaxEntries`, evicting oldest entries older than the minimum age). System workers created by the server are hidden unless explicitly requested. Registry reads (`ListWorkers`, `DescribeWorker`, `CountWorkers`) are always enabled; the write path is gated by `engine.workerHeartbeatsEnabled` (default true), and shutdown cancels outstanding worker polls when `engine.cancelWorkerPollsOnShutdown` is true (default true).

#### Heartbeat protocol (durable state)

heartbeats are sent one request at a time. Each request carries namespace, identity, one or more `WorkerHeartbeat` entries, a `resource_id` (the worker grouping key), `heartbeat_timeout` and `version` (`HeartbeatVersion`) plus any unacknowledged activity binding operations since the last acknowledgement, in order. `heartbeat_timeout` unset or zero uses the namespace default, a positive value overrides it, and a negative value disables lease tracking. The server durably saves the entry and returns a status with an acknowledgement token; retries retain unacknowledged operations in order, and an exact retransmission reuses the version and payload while a rebuilt retry may use a new version. Duplicates return success without reapplying operations; an older out-of-order version is ignored and returns success; a heartbeat after lease expiry creates a new group run. Unspecified bindings and unknown removals are ignored; a non-retryable error stops binding reports while heartbeats may continue. The durable state machine is gated by `worker.durableHeartbeatsEnabled` (default false), with minimum heartbeat timeout 2 minutes (`worker.minHeartbeatTimeout`) and group retention 24 hours (`worker.groupRetention`); Chronos implements the full versioned binding/activity protocol, not only liveness tracking.

#### Activity binding changes and automatic rescheduling

a heartbeat carries `activity_info` entries with cumulative activity binding changes since the last acknowledged heartbeat version, in original order. A binding change is an operation `ADD` or `REMOVE` for a task token; unacknowledged operations are retained, including a removal of an unacknowledged add. `ADD` is reported when the worker receives an activity attempt (poll or eager start), even before the handler starts; `REMOVE` is reported only when the worker is no longer responsible for the outcome (the server accepted the result, the attempt no longer exists, or responsibility was handed off), not merely when the handler returns or an RPC times out. If a worker's heartbeat lease expires while an attempt is bound, the server may fail the attempt without waiting for its timeout so it can be retried elsewhere. Binding reports are sent only when the namespace capability `automatic_activity_rescheduling` is true and only through `RecordWorkerHeartbeat`; they are omitted from worker registry read responses. Chronos implements the full contract and sets the capability when the feature is enabled; the current reference server source keeps durable state liveness-only and does not set the capability, and the reference Go SDK sends only legacy heartbeat fields without `HeartbeatVersion`, `heartbeat_timeout` or `activity_info` (recorded as reference gaps in the audit).

#### Worker settings (Q14)

`GetWorkerSettings` and `UpdateWorkerSettings` (reference worker-configuration methods; mapping in the audit) target exactly one worker selected by `worker_instance_key` with optional `resource_id`, `reason` and `identity`. Settings contain the workflow cache size and one poller behavior: simple (`max_pollers`) or autoscaling (`min_pollers`, `max_pollers`, `initial_pollers`, where min is at least 1, max is at least min, and initial is between min and max). `UpdateWorkerSettings` applies a partial update through a field mask, stores the effective settings on the worker's registry entry and delivers them over the worker control channel to the running worker, which applies the cache size and poller behavior without restart; the response returns the updated settings. The feature is gated by `engine.workerCommandsEnabled` (default true). Chronos implements these semantics; the current reference server handlers validate the request and return Unimplemented.

#### Worker control channel

a worker can advertise a dedicated per-worker control queue (Chronos internal queue name `chronos-system/worker-control/<namespace>/<groupingKey>`, carried in workflow and activity poll requests, workflow task completion requests and eager start requests as `worker_control_task_queue`; the eager field name is mapped in T10) and poll that queue with kind `worker_control` when the namespace capability `worker_control_channel` is true. Ordinary commands are persisted as outbound tasks and dispatched asynchronously as bridge-style control tasks with `system.workerCommandsDispatchTimeout` default 5 seconds (with the debug timeout multiplier), retrying transport failures up to 30 attempts before dropping; early heartbeats (Q17) are enqueued from History only after the buffering transaction commits, into the bounded service-owned dispatcher (section 18), with `history.workflowHeartbeatNotificationDispatchTimeout` default 600ms as the per-attempt timeout derived from the service context (excess best-effort notifications are dropped or coalesced), and Matching reserves the latency-sensitive minimum dispatch timeout (`matching.latencySensitiveMinDispatchTimeout`, default 100ms) for worker-command queues instead of the ordinary minimum. Command kinds are `CancelActivity` (gated by `system.enableCancelActivityWorkerCommand`, default true; sends cancel-requested for a task token) and `EarlyHeartbeat` (Q17). Results are `CancelActivityResult` and `EarlyHeartbeatResult` (outcome `ACCEPTED` or `TASK_TOKEN_MISMATCH` with the current task token). Shutdown completes or cancels outstanding control-queue polls (using `ShutdownWorker` when poll completion on shutdown is enabled); namespace soft delete cancels them. Chronos implements both commands; the current reference Go SDK handles only the activity-cancel command and does not advertise early-heartbeat support (audit gap).

#### Queries

`ListWorkers`, `DescribeWorker` and `CountWorkers` accept a filter over `WorkerInstanceKey`, `WorkerIdentity`, `HostName`, `TaskQueue`, `Release`, `Build`, `SDKName`, `SDKVersion`, `StartTime` and `Status`, with paging and limits. The event subscription stream reports registrations and expiries.

#### Shutdown

a stopping worker calls `ShutdownWorker`. The dispatcher completes its outstanding long polls with empty responses, stops dispatching to it, resets its affinity queue so the next workflow task goes to the normal queue, and lets in-flight tasks finish until the worker’s stop timeout. Tasks that never finish time out normally. The worker sends a final heartbeat with status `shutdown`.


### 7.27 Host sessions, expected failures, extensions and agent framework integrations (A14, A13, T28, T33, T34)

#### Host sessions (Go SDK only)

`session.Create(ctx, session.Options{CreationTimeout, ExecutionTimeout})` schedules a session-creation activity on the shared queue. `ExecutionTimeout` and `CreationTimeout` are required and have no default; `HeartbeatTimeout` defaults to 20 seconds; session heartbeat intervals are capped at 10 seconds. The worker that accepts the creation activity reserves one of its `MaxConcurrentSessions` slots (default `MaxConcurrentSessionExecutionSize` 1000) and exposes a host-specific task queue. Activities run with the session context are routed to that queue on the same worker. The session activity heartbeats during the session; a failed heartbeat fails the session with `session.ErrFailed`, and the worker closes the session after the execution timeout. `session.Complete` releases the slot. A session rejects a second concurrent session on the same host worker beyond its limit; sessions are reported in the worker registry. Host sessions are a Go SDK host-side activity routing mechanism and are distinct from the server-side **session workers** of Q15 (section 7.31).

#### Expected failures

an `ApplicationError` with category expected still fails or retries according to the retry policy, but it is downgraded to debug logging, excluded from failure metrics, and not marked as an error in OpenTelemetry spans. Both the SDK and the server honor the category.

#### Extensions (T28, T33)

an extension bundles interceptors, context propagators, payload converters, codecs, definitions (workflows, activities, bridge handlers) and start and stop hooks; registering it on a client and worker configures all of them in one call. Extensions apply in the order given and are listed in the worker registry. Ship an OpenTelemetry v2 extension (traces and metrics with context propagation) and a framework-neutral AI agent adapter as reference integrations. The adapter exposes model calls and tool calls as activities with retries and budgets, streams tokens over a live stream, and records transcripts in history, so any agent library can plug its model and tools into X16 without changing the durable loop.

#### AI and agent framework integration packages (T34)

a worker plugin contract registers model-call, model-context-protocol (MCP) and agent-to-agent (A2A) activities at worker start and closes cached MCP toolsets at worker stop. The live model client, credentials and MCP/A2A connections stay worker-side and never enter workflow history or cross the activity boundary; workflow code uses deterministic proxy values (model name plus streaming options, context bridge, Activity-backed tool wrapper) and a replay-safe context that replaces workflow-side time, UUID and task-fan-out providers. Model-SDK retries must be disabled in the configured model factory so the workflow retry policy is the sole retry source. The plugin is registered on a worker (one plugin per worker; not on a client that hands it to every worker, because two workers sharing one plugin fail MCP calls when one stops and passing it in both places is an error). Model calls map upstream HTTP 408/409/429/5xx to retryable failures and other 4xx to non-retryable; MCP errors that wrap no other error are returned to the model as tool errors without retry, while wrapped MCP request errors retry; A2A errors returned by the remote agent do not retry. Plugin failures are typed application errors with stable types for model, MCP, A2A, tool and stream; cancellation of an async A2A send uses one five-second attempt. Workflow-side function tools run deterministically inside the workflow only if they do no I/O; tools that perform I/O are registered as activities. Stateless MCP is listed and called through activities; human-in-the-loop confirmation uses a workflow query for pending confirmations and a signal carrying a decision keyed by function-call ID, with malformed, unknown or duplicate decisions dropped. Session snapshot export/import supports rollover, and SSE token streaming through live streams is experimental; bidirectional live streaming, sub-agent-as-child-workflow, session backends requiring network I/O and parallel-agent fan-out are not supported and fail loudly rather than degrading. Ship a Google ADK Go adapter as the reference implementation and keep the plugin contract framework-neutral so other agent frameworks can adapt it. The adapter has its own module and version line; upgrades to the adapter or agent framework are workflow-definition changes and follow release pinning/rollout rules.


### 7.28 AI agent toolkit (X16)

`sdk/agent` provides `agent.Loop(ctx, cfg)`, a deterministic workflow loop that calls a model activity, executes requested tool calls as activities concurrently with retries (workflow coroutines launched in request order, results collected by request index so replay order never depends on completion order), appends results, and repeats until the model finishes or a budget is hit. Model output tokens publish to a live stream topic (`tokens`) so UIs follow along. Budgets (`max_steps`, `max_tokens`, `max_cost`) are enforced in workflow code and end the run with `BudgetExceeded`. A tool can require human approval with the approval primitive. The transcript is stored in history and exposed through a query and a UI page. The model activity uses the X13 HTTP connector against any OpenAI-compatible endpoint (configurable base URL and secret reference), so the toolkit is provider-neutral. Agent toolbox adapter integrations (T33) use the same loop and definitions. Conformance scenarios replay recorded agent histories and cover a tool call that requires approval, a budget stop, and a streamed token sequence that a client resumes from an offset.

### 7.29 Activity rules and virtual time (W28, W29)

#### Activity rules (W28)

a namespace-scoped record with a unique rule ID (at most the identifier length limit), an optional expiration time, a restricted workflow catalog filter, an activity-start trigger with a predicate, a list of actions (currently only `pause_activity`), a description and the creating identity and create time. The workflow filter accepts only `WorkflowType`, `WorkflowId`, `StartTime` and `ExecutionStatus` with `=`, `!=`, `STARTS_WITH`/`NOT STARTS_WITH` for keywords, comparisons and `BETWEEN`/`NOT BETWEEN` for `StartTime`, and `=`/`!=` for `ExecutionStatus`. The activity predicate accepts `ActivityType`, `ActivityId`, `ActivityState` (`Scheduled`, `Started`, `CancelRequested`, `Paused`), `Attempts`, `BackoffInterval` (integer seconds; false when the attempt is below 2; scheduled time minus last-attempt-complete time), `LastFailure` (`contains` only), `TaskQueue` and `StartedTime` (RFC 3339 comparisons and `BETWEEN`/`NOT BETWEEN`), combined with `AND`, `OR` and parentheses using `=`, `!=`, `>`, `>=`, `<`, `<=`; `NOT`, `IS`, and functions are rejected. For compatibility Chronos also accepts the API-documented aliases `ActivityAttempt` (for `Attempts`) and `ActivityStatus` (for `ActivityState`, with values `Scheduled`, `Started`, `Paused`). Rules evaluate when an activity attempt is about to start or retry, after the workflow filter matches and before dispatch; expired rules are ignored, already-paused activities are not repaused, and a matching rule pauses the activity with no history event and `PauseInfo` source `rule` (rule ID, rule creator as identity, rule description as reason). Rule API: `CreateActivityRule` (stores the rule; duplicate ID or over-limit fails with `InvalidArgument`; when at the 10-rule default limit, the oldest expired rule is evicted first; `force_scan` asynchronously scans matching running workflows and evaluates their pending activities against the new rule), `DescribeActivityRule`, `DeleteActivityRule`, `ListActivityRules` and `TriggerActivityRule` (synchronously evaluates the rule against matching running workflows' pending activities and applies its action; returns the affected count). The reference server currently returns Unimplemented for its workflow-rule trigger method and treats `force_scan` as audit metadata only; Chronos implements both fully. Feature flags: `rule.activityRulesEnabled` (default false) and `rule.maxActivityRulesPerNamespace` (default 10). Rule IDs and rule changes do not emit workflow events and are stored in namespace configuration (Chronos `activity_rules` table).

#### Virtual time (W29)

a testing facility that advances an execution's or schedule's virtual clock when it is idle, separate from the test-environment and dev-server time skipping of T04/X08. Each execution has `VirtualTimeConfig{Enabled, FastForwardConfig, DisablePropagation, MaxSessionSkipCount}`, where `FastForwardConfig{ID, Duration, EnableFastForwardPropagation}` requires a non-empty ID and a positive duration with ID unique per client intent (the server performs no idempotency check on the ID), and a fast-forward cannot be set when disabled. Automatic skipping occurs only when skipping is enabled, the execution is running, not paused, and has no in-flight work: no pending or started workflow task, no pending activity except one waiting out a retry backoff in the future, no pending bridge calls, no pending child workflows, no pending external signal or cancel requests, and no pending internal component state. Skipping advances to the earliest future timer, activity retry, workflow backoff (start delay, cron, retry, rollover), workflow run or execution timeout, internal component timer, or fast-forward target; a task due at or before current virtual time blocks skipping until processed. The fast-forward target bounds the skip; on reaching it the fast-forward completes and skipping disables automatically. Each skip increments the session skip count; the default maximum is 200 (`engine.virtualTimeMaxSessionSkipCount`) and callers may set a higher config value, and each config update resets the session count; total accumulated skipped time is capped at 10 years (`engine.virtualTimeMaxAccumulatedDuration`, 3,650 days). Every skip appends `ExecutionVirtualTimeTransitioned` (target time, disabled-after-fast-forward flag, wall-clock time; reference event type number 60) and re-stamps pending timer tasks. Describe returns virtual-time info (`current_time`, `effective_config`, `fast_forward_info` with ID/duration/target/completed, `current_session_skip_count`); `FastForwardConfig` completion also disables skipping, and setting `enabled: false` or removing the config clears it. A chain of runs (rollover, retry, cron) shares the clock: initial skipped duration, fast-forward target and initial skip count propagate across the run chain. New child workflows and workflows started by a schedule inherit the virtual start time and the enabled flag unless `DisablePropagation` is set; fast-forward targets propagate to related executions only when `EnableFastForwardPropagation` is set and propagation is not disabled. `UpdateWorkflowOptions` replaces the virtual-time config as a whole field (with an updated flag on `ExecutionOptionsUpdated`) and recalculates the target from current virtual time. `PollWorkflowVirtualTime` (the reference virtual-time poll method; mapping in the audit) long-polls by fast-forward ID and returns `POLL_TIMEOUT`, `COMPLETED`, `FAILED` with a reason (ID mismatch, reset/replaced target, execution ended, skipping disabled) or `INCOMPLETE`, plus the current fast-forward info; transitioned events are recorded in history. Schedules support virtual time through `PatchSchedule`'s full-replacement `virtual_time_config` field and `ScheduleInfo.virtual_time_info`: enabling it requires a bounded fast-forward, workflow-backed schedules reject virtual time, and schedules that have never enabled it return no virtual-time info. Feature flags `engine.virtualTimeEnabled` and `engine.scheduleVirtualTimeEnabled` (both default false). The Go SDK exposes `virtualtime.FastForwardWorkflow` (duration 0 means unbounded enable-and-wait, negative rejected; propagation requires a non-zero duration; returns true on completion and false if cleared), `FastForwardSchedule` (duration required and positive; schedule unbounded rejected), `PollWorkflowFastForward`, `PollScheduleFastForward` (schedule polling re-reads describe because there is no schedule poll RPC), `SetScheduleVirtualTime` (nil clears), `GetWorkflowVirtualTimeInfo`, `GetScheduleVirtualTimeInfo`, `GetWorkflowCurrentTime` and `GetScheduleCurrentTime`; `FastForwardInterruptedError` reports a workflow that ended or schedule whose end time fell before the target.


### 7.30 Namespace soft delete, restore jobs, capabilities and limits (N09)

#### Soft delete

`SoftDeleteNamespace` is gated by `frontend.enableNamespaceSoftDelete` (default false; the flag gates only the soft-delete method, not restore). It accepts either a namespace name or namespace ID. A namespace can be soft-deleted only from the `registered` state (not deprecated or deleted, and the system namespace is rejected); a state change while `handover` is in progress is rejected. Calling it on an already `soft_deleted` namespace is idempotent and re-replicates the state. A running restore is marked failed with a close time. The state update replicates through normal namespace replication; if a running restore exists and the namespace is active on another cluster, the call is forwarded to that active cluster so the restore record and job writes share one database (a call received from another cluster that still sees the namespace active elsewhere returns `Unavailable` to retry). Soft delete adds namespace state `soft_deleted` (the reference enum value 4). Active executions stop making progress, history queues discard non-exempt queued tasks, and outstanding pollers are cancelled, but no history, catalog, schedule or namespace data is deleted. The soft-deleted namespace cannot accept new executions until restored.

#### Restore

`RestoreNamespace` is allowed from `soft_deleted` or `registered` (not from the system namespace), and must execute on the active cluster; otherwise it fails with `NamespaceNotActive`. It validates the stored state of every replication peer: a missing or deleted peer namespace returns `FailedPrecondition`, and other peer lookup failures return `Unavailable`. In one `UpdateNamespace` write it changes the namespace to `registered` and writes a running restore record with a random UUID restore ID, host cluster, start time and config version equal to the restore version. Calling restore again on the same cluster while its restore is running is idempotent; an orphaned running restore from a failover is replaced. Restore waits for every cluster in the replication config to converge (state `registered` and config version at least the restore version), polling every 200ms up to `frontend.namespaceRestoreConvergenceWait` (default 5s) and otherwise returns `Unavailable` so the caller retries. It then starts the system restore job workflow `chronos-system/restore-namespace/<namespaceID>/<restoreID>` in the system namespace with workflow-ID conflict policy `use_existing` (a repeated call reuses the same job).

#### Restore job

the job lists executions in pages of 1,000 and refreshes every execution on every cluster that holds it (active cluster first) using the internal `RefreshWorkflowTasks` admin operation. It is rate-limited to `worker.namespaceRestoreRefreshRPS` (default 100 requests/second, changeable while running), processes a page with `worker.namespaceRestoreRefreshConcurrency` (default 20 executions, read at the start of each page), and checkpoints progress by recording a heartbeat every 15 seconds (`refreshHeartbeatTimeout/4`) and after each page; the refresh activity has a 1-minute heartbeat timeout, a retry policy of initial interval 10s, coefficient 1.7 and maximum interval 5m, and resumes from the last page checkpoint after an activity retry. Each cluster refresh retries with backoff starting at 1s, doubling to a maximum of 1m: `NotFound` is treated as done, terminal `DataLoss` and `InvalidArgument` errors skip that cluster's refresh for the execution (marking the execution skipped), and other errors retry until they succeed or the restore stops. On success the job marks the restore `completed` and stores final stats in the job annotations. If the restore is superseded or already stopped (for example by soft delete), the job stops without modifying the current record. On failover the job closes the restore `failed` on the active cluster. A restore record left `running` by a terminated or failed job is reported `failed` by describe or can be closed with internal `CloseNamespaceRestore` (which can close a running restore `completed` or `failed`).

#### Describe restore

`DescribeNamespaceRestore` accepts a namespace name or ID and returns `state` (`unspecified`, `running`, `completed`, `failed`), `host_cluster`, `start_time`, `close_time` (unset while running), `run_id` (the restore job's run ID), `total_execution_count`, `processed_execution_count` (executions processed on every cluster) and `estimated_completion_time` (estimated from the processed rate). It returns NotFound if the namespace has never been restored. It forwards to the host cluster when necessary and falls back to the stored restore record. If the job is no longer running but the record is still `running`, it reports `failed`.

#### CLI and UI

the reference CLI has no soft-delete or restore command; Chronos adds `namespace soft-delete`, `namespace restore` and `namespace describe-restore` (Appendix H) and UI restore status and actions.

#### Namespace capabilities and limits

`DescribeNamespace` returns `NamespaceCapabilities`, `NamespaceLimits` and `supports_schedules`. Capabilities are the feature gates listed in section 8: eager workflow start, sync and async update, worker heartbeats, reported problems attribute (true when the consecutive-problem threshold is positive), workflow pause, Direct Activities (and their start delay, batch operations and admin commands), worker poll completion on shutdown, poller autoscaling (always true in self-hosted), worker control channel, Direct bridge calls (and their batch operations and handler callback capability `direct_bridge_call_handler_callbacks`), update completion callbacks (true only when the callback subsystem is enabled and `history.enableUpdateCallbacks` is true, default false), automatic poller enrollment (default false), completion pagination (flag default false), and automatic activity rescheduling (Chronos sets it when durable heartbeat activity binding and rescheduling are enabled). The handler-callback capability is true only when standalone bridge calls are enabled (`bridge.enableStandalone` plus the standalone operations feature) and `bridgeHandler` is in `bridge.enabledCallbackKinds`; the reference server computes it from the callback subsystem and that list. Limits are the payload blob error size, total annotations error size and workflow-task completion error size (default equal to the per-workflow completion buffer limit, 40 MiB). Namespace config maps `custom_indexed_attribute_aliases` from field name to alias.


### 7.31 Session workers (Q15)

#### Admission modes

session workers are gated by `frontend.enableSingleSessionWorkers` and `frontend.enableMultiSessionWorkers`, both default false. A workflow or activity poll may carry `WorkerSessionOptions` with exactly one of `single_session` (requires a non-empty stable identity; the worker polls only its session affinity queue named after that stable identity and sends session options on affinity polls only) or `multi_session` (empty options; the worker polls the normal queue and its affinity queue named after the worker instance key, and sends session options on normal and affinity polls). The poll must carry a worker instance key. The affinity queue name must match the mode's naming rule and must not equal the normal task queue. Only release/build versioning is supported with session workers; legacy build compatibility is rejected.

#### Single-session binding

the first workflow the worker picks up is bound exclusively to it for the worker's lifetime, including across process restarts with the same stable identity and after the workflow completes. `SessionInfo{exclusive_worker, worker_queue}` is recorded on `WorkflowTaskStarted`, and `inherited_session_info` is recorded on `WorkflowExecutionStarted` for a new run that inherits the binding: rollover and retry inherit only when the new run stays on the same task queue, and neither cron runs nor a rollover requesting an initial versioning behavior (upgrade on rollover) inherit; children never inherit. The binding is rebuilt from history during replay/reset. An exclusive binding is never replaced with another worker's queue: setting a different affinity queue is rejected, and clearing the affinity queue releases it only for `BoundWorkerLost` when the Dispatcher reports the bound worker unavailable (the worker was assigned to another workflow or is no longer on the workflow's target version; the reference source notes versioning/session handling here as incomplete), not on workflow close, task failure, cache disable, versioning change or state rebuild. A single-session workflow rejects upgrade-on-rollover with `BadRolloverAttributes`. Versioning overrides on a single-session workflow are limited to `pinned`. Query matching does not acquire a single-session worker. A single-session queue is never drained: its tasks wait for that stable identity to poll. The cluster-wide loaded single-session queue limit per namespace is `matching.maxLoadedSingleSessionQueuesGlobal` (default 1,000; each dispatcher node enforces the limit divided by node count rounded down; a non-positive value disables enforcement); loaded single-session queues are reported in task-queue describe and hooks.

#### Multi-session binding

a multi-session worker can service many sessions. Starting an unbound workflow task binds the workflow to the worker's affinity queue. A non-session worker taking over or a lost bound worker unbinds it. A bound workflow's affinity schedule-to-start timeout is replaced by the workflow run timeout, so its tasks wait for the worker or drain instead of falling back to the normal queue. A binding survives workflow-task failure, cache eviction/disable and state rebuild, and is released on workflow close, versioning change, non-session takeover or worker loss. Upgrade-on-rollover drops a multi-session binding so a worker on the target version binds the new run. Pending workflow-session activities wait for session binding; normal workers cannot start them until the workflow is bound.

#### Dead-worker drain

when a multi-session worker's registry entry expires (or on graceful `ShutdownWorker` after the final heartbeat), the Dispatcher drains the worker's session worker queue across workflow and activity kinds. It drains the backlog by asking History to unbind each backlog task's workflow and drops a task once History accepts the unbind (or reports the workflow/namespace not found), at `matching.sessionWorkerQueueDrainMaxRatePerSecond` (default 100 requests/second), then unloads the queue once the backlog is empty. While draining, new tasks for the affinity queue get `AffinityWorkerUnavailable` so the Engine routes them to the normal queue. A drain stops early if the queue unloads/closes or History reports the namespace is not active on this cluster; a failed or interrupted drain is not automatically retried, so remaining tasks wait until their workflow run timeout (a reference known limitation).

#### Workflow-session activities

the activity placement `workflow_session` (section 7.4) runs the activity on the bound session worker's affinity queue and requires the activity task queue to equal the workflow task queue. Scheduling a workflow-session activity requires the workflow to be bound to a worker servicing sessions when the workflow task completes, otherwise the task fails with `BadScheduleActivityAttributes`. If a scheduled workflow-session activity's workflow is unbound before dispatch, the activity waits without dispatch until rebound, and a binding change reschedules a pending unstarted workflow task and ready workflow-session activities (not paused or retrying activities) to the new location. Updating activity options preserves placement. A regular activity scheduled on the workflow task queue while its workflow is bound to a single-session worker must declare workflow-session placement; a regular activity on another task queue keeps normal routing.

#### Observability and SDK

the server emits counts for workflows bound to and unbound from session workers and for session queue drains, and multi-session workers advertise `session_options` in heartbeats so the server can detect a dead worker. The Go SDK exposes session worker options (single-session with stable identity, multi-session), workflow-session activity placement, and binding semantics. The current reference Go SDK has no server session-worker options (only host sessions), so Chronos implements this surface as a documented SDK extension (audit gap).


### 7.32 Completion pagination, speculative workflow tasks and early workflow task heartbeat (Q16, Q17, W31)

#### Completion pagination (Q16)

workflow task completion can be split into ordered pages. `page_number` is 0-indexed; `intermediate_page=true` marks a non-final page; the final page has `page_number` equal to the number of preceding intermediate pages. Intermediate pages are buffered, return an empty response and do not complete or consume the workflow task attempt; duplicate pages already buffered for the same workflow task are ignored. The final page merges buffered pages `0..N-1` in order before its own commands, and the merged completion is applied atomically. Validation requires `page_number >= 0`, page number below 1,024 (`maxWorkflowTaskCompletionPages`), and at least one command on an intermediate page. A missing page, gap, wrong workflow task/attempt/version or lost buffer returns a typed `CompletionBufferLost` error (API error detail `WorkflowTaskCompletionBufferLostFailure`) that is transient and consumes no event or attempt. The feature is gated by the namespace capability `completion_pagination` and `history.enableWorkflowTaskCompletionPagination` (default false); when disabled, paginated requests (intermediate, or page number above zero) are rejected with `FailedPrecondition`. The per-workflow buffer limit is `history.workflowTaskCompletionBufferSizeLimit` (default 40 MiB; 0 disables the per-workflow limit), exposed as the namespace `completion_size_limit_error` limit. Exceeding it clears that workflow's buffer; on the first attempt of the workflow task the server fails the task with cause `RequestTooLarge` and terminates the workflow because replay would repeat the oversized completion, while on a retried attempt (attempt greater than 1) it returns `InvalidArgument` before recording a task failure or terminating, leaving the task to time out and retry (the reference rule that later attempts are not recorded as failed again). Independently, on a paginated completion the SDK proactively sends `RespondWorkflowTaskFailed` with `RequestTooLarge` when command bytes exceed the advertised namespace limit, only on attempt 1; later attempts time out. The process-wide buffer limit is `history.workflowTaskCompletionBufferTotalSizeLimit` (default 1 GiB; 0 disables), a namespace may hold `history.workflowTaskCompletionBufferNamespaceRatio` (default 0.5) of it, and new pagination admission uses `history.workflowTaskCompletionBufferNewPaginationRatio` (default 0.75; values outside `(0,1]` are treated as 1). Exceeding the process/namespace limit returns `CompletionBufferLost` with reason `new_pagination_limit` or `memory_limit`; missing buffer/page reasons distinguish gaps and lost buffers. Metrics track in-flight buffer bytes, paginated bytes and buffer-lost outcomes. A single non-paginated completion has the normal 4 MiB request cap. The SDK page cap is 3.5 MiB (4 MiB minus 512 KiB), packing only by the sum of command body sizes (all messages, metadata and other fields travel on the final page). It uses up to 3 concurrent intermediate pages; it does not paginate when there are no commands or a single command exceeds the page cap; it sends intermediate pages concurrently through a bounded errgroup (permits acquired before spawning, results buffered by page index, siblings cancelled on first error, backoff sleeps select on the request context), joins them, and only then sends the final page. On `CompletionBufferLost` it resends all pages from page 0 with exponential backoff starting at 100ms, doubling and capped at 5s; the gRPC retry interceptor does not retry buffer-lost errors itself. The workflow task timeout still bounds the overall operation. The reference Go SDK enables automatic completion pagination only against a server that advertises support (reference server 1.32 and later); against an older server it uses a single completion request.

#### Speculative workflow tasks (W31)

a speculative workflow task can exist only in memory without persisted `WorkflowTaskScheduled`/`WorkflowTaskStarted` events. It is created by an update arriving at an idle workflow and is dispatched directly through the Dispatcher; its in-memory schedule-to-start timeout is 5 seconds on normal and session queues and the affinity queue's schedule-to-start timeout on an affinity queue, while its in-memory start-to-close timeout is the workflow task timeout (default 10 seconds, increased on later attempts by the workflow task retry backoff). It converts to a normal persisted task when its transaction closes dirty, or when its completion has commands, `force_create_new_workflow_task`, or a heartbeat trigger. A completion can discard a speculative task without writing `WorkflowTaskCompleted` when the response has no commands, does not force a new workflow task, and carries only update rejection messages. If the SDK does not advertise `discard_speculative_workflow_task_with_events`, discard is allowed only when there are no interleaved events beyond the last completed workflow task started event plus two; if it does advertise the capability, the server still commits the task when interleaved events exceed `history.discardSpeculativeWorkflowTaskMaximumEventsCount` (default 10) so a large event set is not resent indefinitely. On discard, `CompleteWorkflowTask` returns `reset_history_event_id` equal to the last completed workflow task started event ID, and the SDK rewinds its history pointer. The Go SDK always advertises `discard_speculative_workflow_task_with_events`. `GetHistory` includes transient/speculative workflow task events when `history.sendTransientOrSpeculativeWorkflowTaskEvents` is true (default) and hides them when false; a transient task with attempt greater than 1 has its scheduled event ID ahead of the next durable event ID. Speculative state fields and session binding commit in the same transaction as the started event when the state is dirty or bound (a binding change forces commit). Ownership: the speculative task, its map and its in-memory timers have exactly one owner — the per-execution dispatcher mailbox (a single goroutine, or one documented mutex covering map and timers) — timers are stopped on convert/discard, and a restart reconciles in-memory state from the `executions.speculative_workflow_task` row.

#### Early workflow task heartbeat (Q17)

an experimental best-effort notification sent to the worker that currently has a workflow task started when its first eligible buffered input arrives or when an update is admitted while the task is started. The worker advertises `supports_early_workflow_task_heartbeat` in poll/start/eager capabilities and provides `worker_control_task_queue`; the server snapshots the started task token and control queue. Eligible buffered events are workflow signaled, external workflow signaled, signal-external failed, cancel requested, external cancel requested, request-cancel-external failed, timer fired, child workflow started/start failed/completed/failed/timed out/canceled/terminated (starting a child is not eligible), bridge call started/completed/failed/timed out/canceled/cancel-request-completed/cancel-request-failed, and activity completed/failed/timed out/canceled. Only the first buffered input per started task (or the first admitted update when there is no prior buffered input or pending outgoing updates) gets one best-effort attempt. Rollout is controlled by `history.workflowHeartbeatNotificationRolloutPercent` (default 0, stable hash of namespace and workflow ID; 0 selects none and 100 selects all) and dispatch timeout by `history.workflowHeartbeatNotificationDispatchTimeout` (default 600ms). The server enqueues the notification only after the buffering transaction commits, into the bounded service-owned dispatcher (section 18; excess best-effort notifications are dropped or coalesced), which asynchronously dispatches an `EarlyHeartbeat` worker command over the worker control queue carrying task token and execution; the worker returns `ACCEPTED` or `TASK_TOKEN_MISMATCH` with the current task token, and executes the heartbeat. A normal completion with `force_create_new_workflow_task` and `early_heartbeat_triggered=true` records the heartbeat metric with source `early_heartbeat`; the SDK sends that completion for both timer heartbeats and early-heartbeat triggers. Workers without a control queue or capability are unaffected. The current reference Go SDK does not advertise or handle the early-heartbeat command; Chronos implements it in the Go SDK (audit gap).


### 7.33 Update completion callbacks (W30)

#### Request and capability

`UpdateWorkflow` requests carry `request_id`, `completion_callbacks`, `links` and a propagated bridge serialization context. A request with callbacks requires a non-empty request ID. Allowed workflow callback kinds default to `[bridge]` (`workflow.enabledCallbackKinds`). The namespace capability `update_completion_callbacks` is true only when the callback component subsystem is enabled and `history.enableUpdateCallbacks` is true (default false). When the flag is false, callbacks on new updates are not registered, while callbacks already attached to existing updates are still processed and fired; callbacks that cannot attach to an internal component are dropped.

#### Attachment

callbacks are attached at update acceptance or at the attachment event when a request with the same update ID attaches to an already admitted or accepted update. Attachment records the event time and event reference (event type and ID) and keeps it so completion callback links can reference the attachment event. Reusing a request ID is a no-op and attaches nothing. When callback request-ID mirroring is enabled, the attachment also mirrors the request ID. Links carried on Bridge completion callbacks are promoted onto the `UpdateAccepted` event; request-level `links` are deduplicated against those callback links, validated, and stored in the accepted request. Rejecting an update stores the rejection failure on the update so callbacks can resolve the outcome.

#### Firing

callbacks fire when an update reaches a terminal state: completion (success or failure outcome), validator rejection (using the stored rejection failure), or workflow close/rollover. Rollover, retry and cron rollover call `ProcessAllUpdateCloseCallbacks`, which fires update-level callbacks because the update is aborted on the old run while workflow-level close callbacks are inherited by the new run; normal workflow close calls `ProcessCloseCallbacks`, which schedules workflow-level and update-level callbacks in standby state. A callback completion link referencing the update attachment event uses the request-ID reference so readers can resolve the attachment event. Callback states, delivery retry and handler contract are the same as section 7.18 and Appendix B (standby, scheduled, backing-off; retry until success, non-retryable failure or retention; 10-second handler deadline; 1 MiB source context).

#### Limits

callback additions are validated against aggregate limits before the update reaches the worker, including callbacks of other updates still pending or in flight (`ValidateCallbackAddition` reserves in-flight update callbacks). Defaults are 32 callbacks per workflow, 2 MiB total callback size, callback URL at most 1,000 bytes, accumulated callback headers at most 8 KiB, allowed callback kinds and variants; a request for an already completed update returns that outcome synchronously and attaches nothing rather than receiving a limit error. Direct Activity and Direct bridge call callbacks keep their separate 2,000/2 MiB per-execution limits.

#### SDK

the reference Go SDK exposes update callback/link/request-ID fields only on its private update options used by bridge integration and has no public client API for update completion callbacks. Chronos adds public Go client update options for completion callbacks, links and request IDs as a documented extension, with callback handlers following the same contract as Direct bridge call callbacks. The audit records the reference SDK gap.


### 7.34 Poller scaling decisions, automatic poller enrollment and poller groups (Q18)

#### Capabilities and enrollment

namespace capability `poller_autoscaling` is always true in the self-hosted server; `automatic_poller_enrollment` follows `frontend.pollerAutoscalingAutoEnroll` (default false). On worker start the SDK resolves namespace capabilities. If poller autoscaling is supported, pollers use server scaling decisions; if automatic enrollment is true and the poller type was left at its default (neither a fixed poll count nor an explicit poller behavior), workflow, activity and bridge task types enroll in default autoscaling behavior with initial 5, minimum 1 and maximum 100 pollers. The activity behavior also applies to the host-session activity worker while the session-creation worker keeps a fixed single poller. Enrolled pollers mark server scaling support so scale-down decisions are honored.

#### Scaling decisions

poll responses may include `PollerScalingDecision{poll_request_delta_suggestion}`. The server suggests `-1` (scale down) when a poll has waited at least `matching.pollerScalingWaitTime` (default 5s) for a task and the task was not dispatched from the database backlog (this check precedes and is not subject to the decision rate limit); otherwise it holds (no suggestion) when scale-up decisions are rate-limited to `matching.pollerScalingDecisionsPerSecond` (default 10 per second per poller per physical queue manager) or when task queue rate limiting is active. It suggests `+1` (scale up) when the delay signal exceeds `matching.pollerScalingMinimumBacklog` (default 200ms) or the task add-to-dispatch ratio exceeds `matching.pollerScalingTaskAddToDispatchRatio` (default 1.05). The ratio rule applies only to partition-less queues and the root partition of partitioned queues. With `matching.useSignalsV2ForPollerScaling` true (default), the delay signal is task dispatch latency measured from create time instead of backlog age, and the ratio uses the sync-match rate instead of total dispatch rate. When `matching.enablePollerScalingDecisionMetrics` is true (default), the server emits a counter with decision `scale_up`, `scale_down` or `hold` and reason `idle`, `delay`, `ratio`, `rate_limited` or `task_queue_rate_limited`.

#### Worker reporting

poll requests for workflow, activity and bridge tasks carry `PollerPoolInfo{TargetPollers}` (0 when the SDK does not report a target), also reflected as `target_pollers` in worker heartbeat poller info. Worker heartbeat poller info carries current pollers, last successful poll time, autoscaling flag and target pollers. The SDK emits poller autoscaling metrics when enabled.

#### Poller groups

task queue poll responses and `DescribeNamespace` can carry a versioned `PollerGroupsInfo{version, poller_groups[]}` where each group has `id` and `weight`; the older repeated `poller_group_infos` field is deprecated. Poll requests (including workflow query completion) carry wire field `poller_group_id`. The SDK poller-group manager applies only snapshots with a version greater than the last applied version, keeps at least one pending poll for every advertised group (even when its weight is 0), distributes remaining polls weighted by group weight, and sends the selected group ID on each poll. The server routes polls by wire field `poller_group_id` in the task queue routing key. No current reference server code populates `PollerGroupsInfo`, so the namespace response contains no groups by default; Chronos implements the weighted group contract in the SDK (groups remain empty unless supplied) and routes polls by group ID.


---

### 7.35 Bridge operation handler (T35)

#### One handler, one optional backing

every bridge operation can be implemented with a single **bridge operation handler** that receives a context with the operation's 10-second handler deadline, the operation input, a bridge-aware client and start metadata (headers, callback URL/header, request ID and links). The handler either returns a synchronous result (the caller receives it immediately) or starts exactly one asynchronous backing and returns immediately with an async result and operation token. Asynchronous backings are a workflow start (typed or untyped), an update, an update-or-start, or a Direct Activity (typed or untyped); the operation remains open until that backing finishes and delivers its result or failure to the caller through the completion callback path. Starting a second async backing in one invocation is invalid; a failed async start releases the slot so a retry can start it.

#### Async backing rules

update-backed operations must use the accepted wait stage, set an update ID (defaulting to the request ID), pass an explicit callback URL and return an async result with an update token encoding enough information to cancel it; waiting for an update inside the handler is not allowed. Update backing requires reference server 1.32.0 or later and returns a non-retryable `NOT_IMPLEMENTED` handler error against an older server; cancellation of an update-backed operation is not supported and returns `NOT_IMPLEMENTED` (a workflow update cannot be canceled). A Direct Activity backing defaults its task queue to the operation's task queue, requires an activity ID and at least one of start-to-close or schedule-to-close timeout, and supports cancellation through an activity cancellation callback. Workflow starts default the task queue to the operation's task queue and derive the backing workflow ID from a stable request/operation identifier when one is supplied so retries reuse the same execution instead of creating another.

#### Synchronous messaging

a handler may query, signal or signal-or-start existing workflows through the bridge-aware client as part of a synchronous operation, with as many calls as fit inside the handler deadline. Queries for query-backed synchronous operations require reference server 1.33.0 (pre-release on self-hosted). At most one signal may be sent through the bridge-aware workflow client per operation invocation, counting signal and signal-or-start together: while the first signal is in flight or after it succeeds, a second signal returns a handler error; if the first signal returns an error the allowance resets. Signals sent through a separately constructed client are unlimited but are neither link-propagated nor request-ID deduplicated. Signal-or-start requires an explicit workflow ID through the bridge-aware client. Non-retryable `BAD_REQUEST` is reserved for contract-level bad input (for example malformed links or missing callback URL for an update backing); in the current Go SDK, handler validation errors for multiple async backings, multiple signals, signal-or-start without a workflow ID, or a Direct Activity backing without a timeout return a retryable `INTERNAL` handler error (superseding earlier changelog entries that returned `BAD_REQUEST`), so a corrected handler can succeed on retry after deployment.

#### Link and request propagation

the bridge-aware client propagates the caller's bidirectional links and request IDs on every call it makes, including workflow starts, updates, signals, queries and Direct Activities, so the caller execution and handler-side execution are linked in history and UI without manual wiring. A workflow update backing reuses the update request ID for dedupe and links the start and update without mixing their request IDs. A handler may obtain the ordinary workflow client through the bridge-aware client for fallback or advanced work, but executions started through a standalone client have no automatic links or request-ID reuse.

#### Dynamic handlers and cancellation

a dynamic bridge operation handler receives the operation name through handler metadata and its input as a raw payload value, allowing one fallback handler to serve unknown operations; named handlers take precedence. Operation cancellation invokes the handler's cancellation callback with the operation token and context: workflow-run cancellation, update cancellation and Direct Activity cancellation callbacks map to their backing type, and unsupported update cancellation returns the non-retryable `NOT_IMPLEMENTED` error. Invalid cancellation tokens or mismatched operation types fail with the corresponding handler error. The operation token formats and reserved internal naming prefixes are compatibility details recorded in T10/audit; product code uses Chronos names and never exposes reserved reference prefixes.


### 7.36 Bridge handler callback contract (T36)

This section defines the worker-side handler contract for callbacks of kind `bridgeHandler`; attachment, retry and delivery lifecycle are specified with Direct bridge call callbacks in section 7.18 and row T31.

#### Registration and target

a handler registers an ordinary bridge operation on its worker (native or dynamic) in the source Direct bridge call's namespace. A callback is configured with only a task queue, service and operation name (no endpoint), so it is same-namespace by construction; cross-namespace callback targets are invalid and attaching the kind to an unsupported execution returns `InvalidArgument`. A named handler takes precedence over a dynamic handler as with any bridge operation.

#### Completion notification request

when the source call closes for success, failure, timeout or cancellation, the server starts the callback operation and passes a strongly typed completion notification request containing either the success payload or the failure (including timeout, cancellation and application failures) plus optional source context. Source context is encoded and decoded with the client's payload converter/codecs, is bounded at 1 MiB per callback by default (`callback.bridgeHandler.sourceContext.maxSize`), and all callbacks on one execution total at most 2 MiB (`callback.totalMaxSizePerExecution`). The handler returns an empty acknowledgement type. Callback links identify the source operation and are propagated through the callback invocation and back to the source execution.

#### Deadline and delivery

the callback runs with the same 10-second handler deadline as any bridge operation and must return quickly; it should start a workflow or Direct Activity for longer work rather than waiting for it. The callback succeeds as soon as the handler returns an empty acknowledgement, without waiting for any execution it started, and it returns no value. Delivery is at-least-once and retries without a fixed attempt limit until success, a non-retryable handler error, or the source execution's retention period; handler code must be idempotent because a retry can repeat it. Callback state is `Standby` before close, `Scheduled` while being delivered and `BackingOff` between attempts, and is visible through `DescribeBridgeCall` and the UI.

#### Attachment and enabling

callbacks can be supplied at Direct call start (one or more per request). More callbacks can be attached to a running call by sending a start request with the same operation ID, conflict policy `use_existing`, and the additional callbacks; `on_conflict_options` independently controls attaching the request ID, completion callbacks and links, and callback attachment requires a request ID when required by the API. Self-hosted mode defaults callbacks off; enabling requires `bridgeHandler` in `bridge.enabledCallbackKinds` (default empty), and a callback operation backed by a Direct Activity also requires `activity.enableCallbacks=true` and the enabled kind list. The namespace capability `direct_bridge_call_handler_callbacks` is true only when standalone bridge calls are enabled and the `bridgeHandler` kind is enabled. The handler may call bridge operations or start executions itself; its own callbacks must follow the same bounded rules. The docs list Python 1.38.0+, TypeScript 1.28.0+ and .NET 1.23.0+ for the reference feature and say Go and Java do not support it; the current Go SDK has experimental notification request types but not the complete public handler workflow, so Chronos exposes full Go and TypeScript callback handler support as documented extensions (audit sections 3.7/5.1).


### 7.37 Event groups (W32)

#### Marker model

an event group is presentation and debugging metadata, not a new event type or execution control. Commands may carry `event_group_markers`, and the server copies them onto the resulting history event envelope. A marker has one of three variants: an explicit **label group** with an SDK-assigned opaque ID and optional label payload; an **inbound event reference** naming the event ID of a WorkflowExecutionStarted or WorkflowExecutionSignaled event that triggered implicit group creation; or an **inbound update reference** naming the update ID whose handler triggered implicit group creation. An explicit group ID must be nonempty and is stored verbatim; two distinct IDs may share the same label. The ID is never codec-encoded and must not contain secrets. The label is a JSON string payload produced by the default converter and then passed as a raw value through the workflow data converter so codecs run once; the decoded label text is limited to 400 bytes by default, and a label may contain sensitive data protected by the codec. On first use the label payload is stored; later markers referencing an existing ID reuse the stored label and ignore a new label.

#### Explicit group API

the Go SDK exposes `workflow.NewEventGroup(id)`, `workflow.NewEventGroup(id, EventGroupOptions{Label})`, `workflow.WithEventGroups(ctx, groups...)` and per-command `EventGroups` options. Context groups are ambient and additive across scopes: nested `WithEventGroups` inherits parent groups and adds new ones, and groups sharing an ID collapse to the first one seen (including which label is kept). A derived context does not mutate its parent. Per-command options are merged with the ambient groups and also deduplicate by first ID. `EventGroups` is accepted on activity and inline activity options, child workflow start, timer options, side-effect and mutable-side-effect options, signal-external and cancel-external options (via their options structs), upsert indexed attribute and annotation options, rollover options and version-gate options; commands in read-only execution (queries, update validators and side-effect callbacks) cannot create markers or mutate group scope.

#### Implicit groups

every update handler runs with an implicit inbound-update group whose ID is `inbound-update:<updateID>` and whose marker variant carries the update ID rather than an event ID (the acceptance event ID is not known while the workflow task runs). The implicit group replaces, rather than extends, any ambient explicit scope so an update handler never inherits groups that were active when it was registered or when the update was dispatched; a blank update ID fails the workflow task. The Go SDK does not emit implicit groups for inbound signals (other SDKs may emit an inbound-event marker for a signal), so signal handlers do not receive an implicit group in Go; inbound event markers received from other SDKs remain valid API/history data.

#### Merging and UI

an update handler's implicit group is not part of the explicit ID space, so it coexists with any explicit groups created inside the handler. History event markers are preserved across replay and returned by history APIs; the UI uses label markers and inbound references to group related events on the timeline and detail views. A command whose group marker is invalid (empty ID, oversized label, or unsupported variant) fails validation with a typed invalid-argument error or fails the workflow task rather than silently dropping the marker. There is no dedicated workflow capability field for event groups in the reference API; support follows the command and event fields exposed by the service version, and the T10 compatibility layer translates the reference marker fields.


### 7.38 Diagnostic administration tool (T37)

`chronos admin db` is the separate low-level diagnostic/repair tool for operators, distinct from the normal Admin API and CLI (`chronos admin cluster|attribute|apikey`). It connects to the server admin/engine endpoints and the PostgreSQL database, requires system/admin authorization, supports text or JSON output, and accepts global connection options `--address`, `--history-address`, `--namespace`, `--namespace-id`, `--context-timeout`, TLS flags (`--tls-cert-path`, `--tls-key-path`, `--tls-ca-path`, `--tls-disable-host-verification`, `--tls-server-name`), `--yes` and `--color`. Every mutating command prompts for confirmation unless `--yes` is supplied; dry-run/read-only forms never mutate state. Destructive operations require explicit identifiers and emit the affected IDs/counts; failures return a non-zero exit code.

#### Execution commands (`chronos admin db execution`)

`import` reads a JSON history export and writes an execution's history for a workflow ID and run ID; `show` prints raw history for a workflow/run with optional event ID and version bounds, output file and payload JSON decoding; `describe` prints internal mutable state for an execution identifier and optional archetype/archetype ID; `refresh-tasks` asks the server to refresh workflow tasks for one execution or a catalog query, with a reason and optional job ID; `rebuild` rebuilds mutable state from persisted history; `replicate` sends an execution to a target cluster; `delete` removes an execution through the admin path; and `scan-bridge-state` is the read-only scan for running executions with old pending engine-backed bridge calls, supporting catalog query filters, list/describe/history rate limits, worker concurrency, minimum pending age, page size, history page cap, resume token and JSONL output checkpointing. The scan reports candidates for operator review and never repairs or mutates executions.

#### Shard, history host and membership commands

`shard describe`, `shard list-tasks` (task ID/listing-time filters, page size and task category), `shard close-shard` and `shard remove-task` inspect or mutate shard ownership and queue tasks; `history-host describe` and `history-host get-shardid` report ownership routing; `membership list-gossip` and `membership list-db` compare in-memory membership with persisted membership. These commands expose raw internals and are never used by request-path APIs.

#### Task queue, DLQ and release diagnostics

`taskqueue list-tasks`, `taskqueue describe-task-queue-partition`, `taskqueue force-unload-task-queue-partition` and `taskqueue get-user-data` inspect or unload partition tasks, including affinity queue selection; `dlq read|purge|merge|list` and `dlq job describe|cancel` operate on v1/v2 dead-letter queues selected by DLQ version, queue type, task category, subqueue, task/listing bounds, message count and job token; `release describe` prints a release's state derived from the release workflow start event, including run ID, status and build count without querying the workflow; `catalog list|count` reads raw catalog rows with a catalog filter, page size, pagination token and count mode.

#### Schedule migration, audit and delegated batch

`schedule migrate` moves a schedule between workflow-backed and engine-scheduler representations for a single schedule ID or a catalog-selected set, requires `--execute` to change anything (otherwise prints a dry-run plan), accepts target implementation, query override, concurrency, structured output log and resumable execution; `schedule migrate status` reports counts per implementation or one schedule's state; `schedule audit` reports missed runs in a time window per schedule including paused status, lookback bounds, concurrency and resume token; `schedule status` reports one schedule's migration status. `delegated-batch start` delegates destructive workflow/activity termination or deletion selected by catalog query, with lookback start/end, concurrency, request rate limit, delay threshold, include-paused, quiet mode, resume token and output file, using the normal batch job mechanism so progress is observable and stoppable.

#### Decoding and schema tooling

`decode` decodes proto payloads, base64, hex/binary data and encoded task blobs by proto type, encoding and file/data input. The PostgreSQL schema tool commands `setup-schema`, `update-schema`, `create-database` and `drop-database` manage schema version tables and database/schema lifecycle; only PostgreSQL is supported (non-PostgreSQL storage, DLQ or catalog admin tools are excluded by scope). The tool never bypasses authorization, never writes payload secrets to logs, and never substitutes for the normal API audit trail on user-facing commands.

## 8. API

Define everything in protobuf under `api/chronos/v1/`, served with ConnectRPC at `/chronos.v1.<Service>/<Method>`. The same endpoints accept gRPC, gRPC-Web and plain JSON over HTTP, so `curl` works. Errors use Connect codes plus typed details (`WorkflowAlreadyStarted`, `NamespaceNotFound`, `QueryFailed`, `UpdateRejected`, `StaleTaskToken`, `ResourceExhausted`). Auth is `Authorization: Bearer <api key>`. Long-poll methods return an empty response after 60s. On first start with no keys, print a bootstrap admin key once (or read `CHRONOS_BOOTSTRAP_ADMIN_KEY`). Every API is versioned (`v1`), and `buf breaking` runs in CI.

| Service | Methods |
| --- | --- |
| WorkflowService (clients) | StartWorkflow, SignalWorkflow, SignalOrStartWorkflow, QueryWorkflow, UpdateWorkflow (request ID, completion callbacks, links, propagated bridge serialization context; section 7.33), ExecuteMultiOperation (update-or-start), PollUpdate, CancelWorkflow (run ID or first execution run ID, reason, cancellation cause), TerminateWorkflow (run ID or first execution run ID, reason, details), ResetWorkflow (with optional update options), PauseWorkflow, UnpauseWorkflow, UpdateWorkflowOptions (build override, priority, virtual-time config), DescribeWorkflow (including pending activity `PauseInfo`, virtual-time info, pending updates and callbacks, signal request-ID backlinks), GetHistory (paged, long-poll for new events, `skip_archival` archived read, transient/speculative workflow task event inclusion, event group markers), GetHistoryReverse, ListWorkflows, ScanWorkflows (compatibility scan), ListOpenWorkflows and ListClosedWorkflows (legacy aliases), CountWorkflows, DeleteWorkflow, ListArchivedExecutions, GetArchivedHistory, PollWorkflowVirtualTime, CreateActivityRule, DescribeActivityRule, DeleteActivityRule, ListActivityRules, TriggerActivityRule |
| WorkerService (workers) | PollWorkflowTasks (supports eager start, session worker options, early-heartbeat capability, worker control queue, poller scaling decision and poller groups), CompleteWorkflowTask (completion pagination fields, speculative-task discard capability and reset history event ID, early-heartbeat trigger flag, SDK name/version metadata), FailWorkflowTask, CompleteQueryTask, PollActivityTasks (supports eager start, session worker options and placement, poller scaling decision and poller groups), CompleteActivity, FailActivity, CancelActivity, CancelActivityById, RecordHeartbeat, RecordHeartbeatById, CompleteActivityById, FailActivityById, ResetAffinityQueue, RecordWorkerHeartbeat (worker registry fields, session options, activity binding deltas and automatic rescheduling, heartbeat timeout overrides, environment info, plugin versions), ShutdownWorker, ListWorkers, DescribeWorker, CountWorkers, GetWorkerSettings, UpdateWorkerSettings, worker control queue polling with kind `worker_control` (`CancelActivity`, `EarlyHeartbeat` commands and results), DescribeTaskQueue (pollers, loaded single-session queues, backlog, priority and fairness stats, config), ListTaskQueuePartitions, UpdateTaskQueueConfig, GetSystemInfo |
| ActivityService | Unified activity operations: PauseActivity, UnpauseActivity, ResetActivity, UpdateActivityOptions (workflow_id present targets a workflow activity, absent targets a Direct Activity; resource_id and request_id; unified fields in 7.15). Direct Activities: StartActivity (callbacks, links, on_conflict_options, start delay, request_eager_execution returning the first task), ExecuteActivity (streaming start result), DescribeActivity (include_input, include_outcome, include_heartbeat_details, include_last_failure, long_poll_token, callbacks, execution time, total heartbeat count, raw response), PollActivityResult (run ID, outcome, serialization context), ListActivities (execution time), CountActivities, CancelActivity (request cancel), TerminateActivity, DeleteActivity |
| ScheduleService | CreateSchedule, DescribeSchedule (schedule info including virtual-time info), UpdateSchedule (optional conflict_token; full field replacement rules in 7.12), PatchSchedule (pause, unpause, trigger, backfill, virtual_time_config), DeleteSchedule, ListSchedules, CountSchedules, ListScheduleMatchingTimes |
| NamespaceService | RegisterNamespace, DescribeNamespace (returns capabilities, limits, supports_schedules, custom indexed attribute aliases and restore info), UpdateNamespace, ListNamespaces, DeprecateNamespace, DeleteNamespace, FailoverNamespace (graceful handover, forced), SoftDeleteNamespace, RestoreNamespace, DescribeNamespaceRestore |
| ReleaseService | CreateRelease, ListReleases, DescribeRelease, DeleteRelease, CreateBuild, ListBuilds, DescribeBuild, DeleteBuild, SetCurrentBuild, SetRampingBuild, SetReleaseOwner, UpdateBuildMetadata, UpdateBuildComputeConfig, ValidateBuildComputeConfig, GetBuildReachability. Legacy build-compatibility methods (deprecated): GetVersioningRules, UpdateVersioningRules, GetBuildCompatibility, UpdateBuildCompatibility, GetBuildReachabilityLegacy |
| BridgeService | CreateBridgeEndpoint, UpdateBridgeEndpoint, DeleteBridgeEndpoint, GetBridgeEndpoint, ListBridgeEndpoints (endpoint includes access policy, description, target), PollBridgeTasks, CompleteBridgeTask, FailBridgeTask, StartBridgeCall (direct; callbacks of kind `bridge` or `bridgeHandler`, links, on_conflict_options, request-id dedupe), DescribeBridgeCall (callback states, completion callbacks, include input/outcome, long-poll token), PollBridgeCallResult (wait stage, token and serialization context, outcome), ListBridgeCalls (filterable catalog attributes), CountBridgeCalls, RequestCancelBridgeCall, CancelBridgeCall, TerminateBridgeCall, DeleteBridgeCall, and the callback delivery endpoint `POST /namespaces/{namespace}/bridge/callback`. Operations are implemented by bridge operation handlers (sync or one async backing workflow/update/update-or-start/Direct Activity; sections 7.35 and 9.4); `bridgeHandler` callbacks invoke an ordinary registered bridge operation with a completion notification request/acknowledgement (section 7.36) |
| BatchService | StartBatch, StopBatch, DescribeBatch, ListBatches |
| AdminService | AddIndexedAttributes, RemoveIndexedAttributes, ListIndexedAttributes, CreateApiKey, ListApiKeys, RevokeApiKey, GetClusterInfo, ListClusters, AddOrUpdateRemoteCluster, RemoveRemoteCluster, GetReplicationMessages, ListOverrides, GetOverride, SetOverride, DeleteOverride, GetQuota, SetQuota; internal/admin operations RefreshWorkflowTasks and CloseNamespaceRestore for namespace restore |
| AlertService (X10) | ListAlertRules, GetAlertRule, SetAlertRule, DeleteAlertRule, ListAlertEvents |
| JobsService (X01) | EnqueueJob, EnqueueJobs (up to 1000), PollJobs, AckJob, FailJob, HeartbeatJob, GetJob, ListJobs, CancelJob, RetryJob, QueueAdmin |
| ApprovalService (X04) | ListApprovals, GetApproval, DecideApproval |
| TriggerService (X05) | CreateTrigger, ListTriggers, DeleteTrigger, ListDeliveries; inbound endpoint `POST /hooks/{namespace}/{trigger_id}` |
| DefinitionService (X03, X15) | ApplyDefinition, ListDefinitions, DeleteDefinition, ApplyConfig |
| EventsService | SSE endpoint `GET /events?namespace=` streaming execution state changes and queue stats to the UI; SSE endpoint `GET /events/workers?namespace=` for registry changes |

**Extension-only methods.** The 138 parity mappings are exactly the rows of `docs/parity/api-rpcs.csv` (Appendix G). Methods with no inventory row are Chronos extensions: API-key administration, `AlertService`, Jobs/Approvals/Triggers/Definitions/Health services, Direct Activity and Direct bridge-call operations beyond their parity rows, and internal operations (`RefreshWorkflowTasks`, `CloseNamespaceRestore`).

**Authentication principal fields.** Event attribution and Direct Activity principal records use `Principal{type, name, auth_context}` where `auth_context` is opaque bytes supplied by the authorizer and never sensitive because it may be written to history; API responses return `ResolvedPrincipal{type, name_at_write_time}` and never expose current mutable profile data. **Command and event additions:** cancellation requests carry reason and optional cause metadata; workflows, timers, activities, children, external operations and markers accept `event_group_markers`; bridge operation handlers and callback operations use the fields in sections 7.35/7.36. The reference completion-notification endpoint (`notificationservice.OnComplete`) and the built-in system bridge service used by workflow-side signal-or-start are internal worker/service contracts; Chronos exposes them as bridge handler callback invocation and workflow-side signal-or-start rather than adding public service methods, and maps the reference wire service names in T10. The public API method count remains 123 WorkflowService and 15 OperatorService methods.

**Namespace capabilities and limits.** `DescribeNamespace` returns these product fields in addition to the namespace configuration (section 7.30):

| Field group | Fields and behavior |
| --- | --- |
| `NamespaceCapabilities` | `eager_workflow_start`, `sync_update`, `async_update`, `worker_heartbeats`, `reported_problems_attribute`, `workflow_pause`, `direct_activities`, `worker_poll_complete_on_shutdown`, `poller_autoscaling` (always true), `worker_control_channel`, `direct_bridge_calls`, `update_completion_callbacks`, `automatic_poller_enrollment`, `completion_pagination`, `direct_activity_start_delay`, `direct_activity_batch_operations`, `direct_activity_admin_commands`, `direct_bridge_call_batch_operations`, `direct_bridge_call_handler_callbacks`, `automatic_activity_rescheduling` |
| `NamespaceLimits` | `blob_size_limit_error` (payload blob error size), `annotations_size_limit_error` (total annotations error size), `completion_size_limit_error` (workflow task completion error size, equal to the per-workflow completion buffer limit by default) |
| Namespace config and response | `supports_schedules` on the namespace response, and `custom_indexed_attribute_aliases` map on namespace config (field name to alias; custom attributes are checked before default attributes and take precedence over aliases) |

**Compatibility method mappings.** All 123 RPCs of the current reference `WorkflowService` definition and all 15 RPCs of the reference operator service (138 RPCs total) have a Chronos mapping; the complete one-to-one tables are in `docs/PARITY_AUDIT.md`. In summary, indexed-attribute queries map to `AdminService.ListIndexedAttributes`, query-task completion to `CompleteQueryTask`, affinity reset to `ResetAffinityQueue`, the workflow update method to `UpdateWorkflow`, deprecated deployment methods to release/build methods through T10, unified and legacy activity operations to the four Chronos activity methods, rule methods to activity-rule methods, worker configuration methods to worker-settings methods, standalone call methods to bridge call methods including `ListBridgeCalls` and `PollBridgeCallResult`, and the virtual-time poll method to `PollWorkflowVirtualTime`. The reference operator service's three indexed-attribute methods map to the AdminService indexed-attribute methods, namespace delete and soft-delete/restore/describe-restore map to the NamespaceService methods, the three remote-cluster methods map to AdminService, and the five endpoint methods map to BridgeService endpoint methods.

**API design rules (section 18):** `buf lint` runs the standard category set plus the naming rules of section 2.1's vocabulary (resource-oriented method names, no reference names); field numbers are never reused, removed fields are `reserved`, and `buf breaking` compares against the last released tag with a `FILE`+`PACKAGE` policy. Pagination uses opaque cursor tokens (keyset on `(sort_key, id)`); list methods are idempotent reads, and mutating methods accept the `request_id` idempotency key already carried by start/signal/update operations. Server timeouts: every `net/http` server timeout is set explicitly from config and validated at startup — `ReadHeaderTimeout` and `IdleTimeout` must be non-zero; `WriteTimeout` stays unset because long-poll (60s) and SSE handlers own their deadlines through the request context; request bodies are capped by the Appendix A size limits. Graceful shutdown order: stop accepting, drain (existing 30s bound), close pools. Wire names keep their protobuf spelling (`CompleteActivityById`, `CreateApiKey`); SDK Go names map `ById`→`ByID` and `ApiKey`→`APIKey` (section 9.7).

The complete method catalog is Appendix G.

Provide `/healthz`, `/readyz` and `/metrics`, and generate API reference docs from the protobuf files into `docs/api/`.

---

## 9. Go SDK

The SDK is a **separate Go module** (`github.com/<owner>/chronos/sdk`) so that applications do not pull in server dependencies. Public packages: `client`, `worker`, `workflow`, `activity`, `testsuite`, `interceptor`, `converter`, `approval`, `jobs`, `local`, `lint`, `bridge`, `session`, `streams`, `offload`, `virtualtime`, `agent`, `integrations/otel`, `integrations/agents`, `integrations/secrets/aws`, `integrations/observability/datadog`, `integrations/config/env`, `integrations/system`, `integrations/metrics/tally`, `integrations/tracing/open`, `integrations/check` (the standalone checker adapter behind `chronos check`), and serverless worker adapters `integrations/lambda` and `integrations/cloud`, plus the separate `adk` integration module (T34). Optional integration packages under `integrations/**`, the `local` package, and `adk` are nested modules per section 17 so their optional dependencies stay out of the core SDK module graph; their public import paths remain under `github.com/<owner>/chronos/sdk`. First-party payload-offload drivers are shipped as S3-compatible and Google Cloud Storage extension packages. The API is idiomatic Go: `context.Context` first, small interfaces, options structs for configuration (functional options only for the composable `local.Start`, section 9.7), a dynamic `any` core with generic typed facades, typed errors usable with `errors.Is` and `errors.As`, no panics in public API except the documented `MustX` family, and doc comments with a runnable example per package, per constructor, and per non-obvious method.

### 9.1 Programming model example (the README hero example)

```go
// Workflow: deterministic, replayed from history. No I/O, no time.Now, no raw goroutines.
func OrderWorkflow(ctx workflow.Context, order Order) (receipt Receipt, err error) {
    ctx = workflow.WithActivityOptions(ctx, workflow.ActivityOptions{
        StartToCloseTimeout: 30 * time.Second,
        RetryPolicy: &workflow.RetryPolicy{InitialInterval: time.Second, BackoffCoefficient: 2, MaximumAttempts: 5},
    })

    plan := workflow.NewCompensationPlan()
    defer plan.RunOnFailure(ctx, &err) // runs registered compensations in reverse order on failure

    payment, err := workflow.ExecuteActivityAs[PaymentResult](ctx, ChargeCard, order).Get(ctx)
    if err != nil {
        return Receipt{}, err
    }
    plan.Add(RefundCard, payment)

    // Wait for human approval or a 24h timeout, whichever comes first.
    decision := approval.Request(ctx, approval.Options{Title: "Approve high-value order", Timeout: 24 * time.Hour})
    if order.Total > 10000 && !decision.Approved() {
        return Receipt{}, workflow.NewApplicationError("rejected", "OrderRejected")
    }

    // Fan out to child workflows and wait for all.
    futures := make([]workflow.Future, 0, len(order.Items))
    for _, item := range order.Items {
        futures = append(futures, workflow.ExecuteChildWorkflow(ctx, FulfillItem, item))
    }
    for _, f := range futures {
        if _, err = f.Get(ctx); err != nil {
            return Receipt{}, err
        }
    }

    // Live state: a query handler.
    if err = workflow.SetQueryHandler(ctx, "status", func() (string, error) { return "fulfilled", nil }); err != nil {
        return Receipt{}, err
    }
    return Receipt{PaymentID: payment.ID}, nil
}
```

The hero example must be a real, tested file in `examples/order/` that the conformance suite runs. Adjust names so it compiles. Required properties: activities with retry options, a compensation plan that runs in reverse order on failure, an approval with timeout, child workflows in a fan-out, and a query handler.

### 9.2 Workflow API surface (all required unless marked)

`ExecuteActivity`, `ExecuteInlineActivity` (T2), `ExecuteChildWorkflow`, `ExecuteBridgeCall` (T3), `Sleep`, `NewTimer`, `NewSignalChannel`, `NewSelector`, `Go` (deterministic coroutine), `NewChannel`, `NewFuture`/`NewSettable`, `Await`, `AwaitWithTimeout`, `Recorded` (recorded effect), `RecordedRefreshable` (refreshable effect), `VersionGate`, `ChangeGate`, `Now`, `Logger`, `Info` returning `ExecutionInfo` (including `IsRolloverSuggested`, `TargetBuildChanged`, pause state from workflow pause as reflected in describe, run metadata, serialization context; the type is not named `Info` because a type and a function cannot share a name in one package — the same reason `activity` returns `AttemptInfo`), `CurrentMetadata`, `SetCurrentMetadata`, `WithCancelCause`, `Cause` (cancellation causes), `IsReadOnly`, `RandomStream` (deterministic named ChaCha8 stream from `NewRandomStream`, `WorkflowRandomStream`), `NewLocalVar` (run-local in-memory handle rebuilt on replay), `NewEventGroup`, `WithEventGroups`, `SignalWithStartWorkflow` (workflow-side signal-or-start with `SignalWithStartWorkflowOptions`), `SetQueryHandler`, `SetUpdateHandler` with validator, `UpsertIndexedAttributes`, `UpsertAnnotations`, `SignalExternalWorkflow`, `RequestCancelExternalWorkflow`, `NewRolloverError` with `RolloverErrorOptions{InitialBehavior: following}`, `IsRolloverSuggested`, `NewCancellationScope`, `NewDetachedContext`, `NewMutex`, `NewWaitGroup`, `NewCompensationPlan`, `WithActivityOptions`, `WithChildOptions`, plus per-command event group options (`EventGroups`) on activities, inline activities, child workflows, timers, effects, external signal/cancel, indexed-attribute and annotation upserts, rollover and version gates, and typed errors (`ApplicationError` created with `NewApplicationError(message, errType, ApplicationErrorOptions{...})` supporting `NextRetryDelay`, `NonRetryable` and `Category` normal/expected, `CanceledError`, `TimeoutError`, `ChildWorkflowError`, `ActivityError`, `ServerError`, `BridgeCallError`, `BridgeHandlerError`).

**Deterministic scheduler requirement:** each workflow coroutine runs on its own goroutine, but only one is runnable at a time. A dispatcher resumes coroutines in a fixed order, and each blocks on SDK primitives (futures, channels, selectors, timers) that yield control back. This gives deterministic interleaving without OS-level nondeterminism. Panics in workflow code are recovered and reported as workflow task failures, never as process crashes.

### 9.3 Activity, client, worker, test and replay API

- **Activity:** `activity.RecordHeartbeat(ctx, details...)`, `activity.HasHeartbeatDetails`, `activity.HeartbeatDetails`, `activity.Info` returning `AttemptInfo` (attempt, info, heartbeat details, bridge serialization context, pause/reset detection), `activity.ShutdownChannel`, return `activity.ErrCompletionPending` for async completion, and `client.CompleteActivity` (taking `CompleteActivityOptions`) or `CompleteActivityByID` to finish it; completion and heartbeat options accept the bridge serialization context from activity info when completing a handler-started Direct Activity asynchronously. `context.Cause(ctx)` reports `activity.ErrPaused` or `activity.ErrReset` after an operator action; `activity.Logger`. Direct Activity handles from `StartActivity`/`ActivityHandle` expose `ID`, `RunID`, `Get` (wait for result), `Describe` (input, outcome, heartbeat details, last failure, callbacks, raw response, execution time, total heartbeat count, static details), `Cancel`, `Terminate`, `Pause`, `Unpause`, `UpdateOptions` and `RestoreOriginalOptions`; start options include completion callbacks, links, on-conflict attach options, start delay, static summary/details and eager execution; option changes use pointer-wrapped fields so unset and zero values are distinguishable and `UpdateOptions` returns effective options while `RestoreOriginalOptions` is a separate call; list and count support the catalog filter; `PollActivityResult` exposes the serialized outcome with run ID and serialization context. Payload codec failures can return `converter.WorkflowTaskFailureError`; local activity results use an activity serialization context marked local; `converter.NewPayloadValidationError(details)` creates a non-retryable payload-validation application error with optional structured details.
- **Client:** `client.New(client.Options{...}) (*client.Client, error)` — lazy, no network I/O until the first RPC, so it takes no context — with `client.Options{PayloadConverter, FailureConverter, Interceptors, MetricsHandler, Logger, Headers, WorkerHeartbeatInterval, Extensions, ExternalStorage (converter.ExternalStorage), RPCTimeout, SDKName, SDKVersion, DisableWorkerEnvironmentInfo, ...}` and config/env loading (`LoadClientOptions`, `MustLoadDefaultClientOptions`, `LoadDefaultClientOptions`). `RPCTimeout` caps the default RPC timeout and can raise it above 10 seconds; shorter caller deadlines still win and calls with dedicated timeouts are unchanged. gRPC retries honor a positive retry-info minimum wait and skip retrying when the wait cannot fit before the call deadline. `ExecuteWorkflow` returning a handle with `Get`, `ID`, `RunID`, `FirstExecutionRunID`; `WorkflowExecutionDescription.RawResponse` exposes the full describe response; `Workflow`, `SignalWorkflow`, `SignalOrStartWorkflow`, `QueryWorkflow`, `UpdateWorkflow`, `UpdateOrStartWorkflow` (with wait stage), `CancelWorkflow`, `TerminateWorkflow` (run ID or first execution run ID, reason, termination details), `PauseWorkflow`, `UnpauseWorkflow`, `UpdateWorkflowOptions` (build override, priority, virtual-time config), `ListWorkflows`, `ScanWorkflows` (compatibility), `ListOpenWorkflows`/`ListClosedWorkflows` (legacy), `CountWorkflows`, `ResetWorkflow` (with reset reapply options and optional build override), `DescribeWorkflow` (including pending activity `PauseInfo`, virtual-time info, pending updates and callbacks, raw response), `WorkflowHistory` (iterator, long poll, archived read option), `Schedules()` (create, describe, update, patch, delete, list, list matching times), `Namespaces()` (including `SoftDeleteNamespace`, `RestoreNamespace`, `DescribeNamespaceRestore` and capabilities/limits), `Releases()` (current/ramping builds, metadata, owner, compute config, compute-config validation), `Activities()` (Direct Activities and unified activity operations), `Bridge()` (endpoint management and direct calls including links, callbacks, conflict attach options, long-poll describe and poll result), `Workers()` (list, describe, count, shutdown, settings get/update), `TaskQueue()` (describe, update config), `Batch()`, `Jobs()`, `Alerts()`, `ActivityRules()` (create, describe, delete, list, trigger). `ErrorWhenAlreadyStarted` defaults to false so starting an already-running workflow returns its handle rather than an error unless enabled. `proxy.NewHandler(client, proxy.Options{...})` (section 9.7) returns an `http.Handler` serving the WorkflowService Connect API by forwarding every request to the configured workflow client; `proxy` is the only SDK package that imports `gen/`; incoming request headers are forwarded to the outgoing request unless `DisableHeaderForwarding` is true, and server/client interceptors can adjust requests and responses; it is a supported helper for local bridges/proxies and is independent of the excluded companion gRPC proxy. SDK clients support HTTP CONNECT proxies: Go honors `HTTPS_PROXY`/`HTTP_PROXY` for gRPC through the standard proxy environment (loopback targets bypass the proxy per Go runtime behavior and should be documented), TypeScript honors `grpc_proxy` or explicit proxy configuration, and the Python, Java and .NET SDKs expose explicit proxy connection options including target host and optional Basic Auth; TLS server-name override remains effective through the proxy tunnel. Update options include `RequestID`, `CompletionCallbacks`, and `Links` (Chronos extension in Go for W30); update callback handlers receive the update result or failure with source context and follow the callback handler contract of section 7.18.
- **Worker settings and virtual time:** a worker fetches its settings at startup and applies pushed `GetWorkerSettings`/`UpdateWorkerSettings` updates over the worker control channel, changing workflow cache size and poller behavior (simple max pollers or autoscaling min/max/initial) without restart. `virtualtime` exposes `FastForwardWorkflow`, `FastForwardSchedule`, `SetScheduleVirtualTime`, `PollWorkflowFastForward`, `PollScheduleFastForward`, `WorkflowVirtualTimeInfo`, `ScheduleVirtualTimeInfo`, `WorkflowCurrentTime`, `ScheduleCurrentTime`, `FastForwardWorkflowOptions{Duration, EnableFastForwardPropagation}`, `FastForwardScheduleOptions{Duration, EnableFastForwardPropagation}`, `PollWorkflowFastForwardOptions{FastForwardID}`, `PollScheduleFastForwardOptions{FastForwardID}`, `SetScheduleVirtualTimeOptions{Config}`, `FastForwardPollResult{Completed, FailedReason, FastForwardInfo}` and `FastForwardInterruptedError{FastForwardID, TargetID, Reason}`; client types `VirtualTimeConfig`, `FastForwardConfig`, `VirtualTimeInfo`, `FastForwardInfo`, `VirtualTimeConfigChange`; `WorkflowExecutionOptionsChanges` carries `VersioningOverride` and `VirtualTimeConfig`.
- **Worker:** `worker.New(client, taskQueue, worker.Options{...}) (*worker.Worker, error)`; all option-validation failures are returned as errors. Options: `Identity`, `WorkerStopTimeout` (graceful shutdown), max concurrent workflow tasks and activities (`MaxConcurrentWorkflowTaskExecutionSize`, `MaxConcurrentActivityExecutionSize`), workflow cache size, affinity schedule-to-start timeout, `ReleaseOptions{UseVersioning, Build{ReleaseName, BuildID}, DefaultBehavior}`, activities-per-second limit, interceptors, payload converter, capacity governors (cannot be combined with the max-concurrent options; combining causes an error at worker initialization), host session concurrency (`MaxConcurrentSessions` on a session worker), **server session worker options** (`Options.SessionMode`, a sealed interface implemented only by `SingleSessionOptions{StableIdentity}` and `MultiSessionOptions{}`, exactly one mode selected; section 7.31), metrics handler, integration packages, `InterruptChannel()`, `PreferredVersionProvider` (version selection for a new version gate marker; section 7.10), eager activity options (`MaxEagerActivityReservationsPerWorkflowTask` default 3 and must be positive, `DisableEagerActivities`, `MaxConcurrentEagerActivityExecutionSize` default 0 unlimited), and stable poller behaviors (`WorkflowTaskPollerBehavior`, `ActivityTaskPollerBehavior`, `BridgeTaskPollerBehavior`, mutually exclusive with maximum poller counts; combining them returns an error from `worker.New`). Activity options carry `SessionPlacement` (`SessionPlacementWorkflowSession` for Q15 placement) and event groups. `worker.Info` returns a concurrent-safe slot-usage snapshot by task kind; a plugin can report a version with `SimplePluginOptions.Version` or `Version()`; environment info is reported once on the first accepted heartbeat unless the client disables it. A child workflow may set `VersioningOverride` (reference server 1.32+). The worker automatically handles completion pagination (3.5 MiB pages, up to 3 concurrent intermediate pages, typed buffer-lost retry, enabled only against reference server 1.32+), speculative-task discard capability, early-heartbeat capability and control-queue command handling (`CancelActivity`, `EarlyHeartbeat`), activity binding-change reports on heartbeats, poller scaling decisions, automatic poller enrollment and weighted poller-group snapshots. `RegisterWorkflow` (with `RegisterOptions{Behavior}`), `RegisterActivity` (struct methods supported), `RegisterBridge` (sync and workflow-run handlers), `Run(ctx)`, `Stop()`, `WorkflowReplayer`; worker-scoped integration extensions (including the T34 agent plugin contract) can be registered on a worker only, never shared through client options that fan out to multiple workers.
- **Test suite:** `testsuite.WorkflowTestEnvironment` and `TestActivityEnvironment` with mocked activities, automatic time skipping, delayed callbacks for signals and queries, child workflow mocks, `SetTestTimeout`, `SetOnActivityHeartbeatListener`, `RegisterDelayedCallback`, assertions on history (`AssertExpectations`), `RegisterDynamicActivity` on the activity environment, and plugin support through one `SetWorkerOptions(worker.Options{Plugins: ...})` call (a second call is rejected; plugin cleanup obeys the same limits and deadlock warning as a real worker); test environments do not hash the executable when scheduling activities; unit tests can mock SDK imports.
- **Replayer:** `worker.NewWorkflowReplayer()` with `ReplayWorkflowHistoryFromJSONFile` and `ReplayWorkflowHistory`, used in CI against the corpus in `testdata/histories/`; replay failures name the event and mismatch.

### 9.4 Additional SDK parity (T16 to T20)

- **Embedded server (T16):** `local.Start(ctx, opts)` runs the server in-process for tests and local development. Options are `WithConfig`, `WithConfigLoader(configDir, env, zone)`, `WithDynamicConfigClient`, `ForServices(services)` (including `DefaultServices`), `InterruptOn(channel)` (`Start` without it is non-blocking; `InterruptOn(nil)` blocks until the process is killed; a custom channel blocks until signaled and then performs graceful stop), `WithAuthorizer`, `WithTLSConfigFactory`, `WithClaimMapper`, `WithTokenProvider`, `WithLogger` and `WithCustomMetricsHandler`. The default config path is `./config/development.yaml`; a missing dynamic-config client uses defaults. Outbound multi-cluster bearer tokens require TLS on remote clusters or a TLS factory, and remote-cluster auth fails closed and refuses to start when required but no token provider is supplied. Chronos uses a Postgres-backed test default (with an in-process/in-memory test driver option) rather than a production SQLite store, and is not for production.
- **Client configuration and environment:** CLI flags override environment variables which override a TOML config file. `CHRONOS_CONFIG_FILE` selects the file (reference name mapped in T10) and `CHRONOS_PROFILE` selects the profile (default `default`). Connection keys cover address, namespace, API key (which automatically enables TLS), authority (Chronos reads `CHRONOS_CLIENT_AUTHORITY`; the reference CLI's client-authority flag reads only the flag), TLS enable/disable with client certificate/key path or data (path and data mutually exclusive per item), server CA path/data, server name and host-verification disable. Reference legacy CLI-only TLS environment variables override config and current variables and have no flag or TOML key; Chronos maps them in T10 and documents `CHRONOS_TLS_*` equivalents. gRPC metadata environment variables use a prefix and lowercase their suffix with underscores converted to hyphens; the CLI flag is `--meta` (mapping the reference `--grpc-meta`). Codec endpoint and authorization settings are supported by both clients and the CLI. Named environment presets use a separate environment-variable namespace and YAML file (Chronos `chronos env`), and Chronos prefixes every environment variable with `CHRONOS_`.
- **Metrics (T17):** a metrics handler interface with Prometheus, StatsD and OpenMetrics implementations, emitting client and worker metrics with the names and tags in Appendix I.2.
- **Worker tuning (T18, Q18):** poller behaviors `WorkflowTaskPollerBehavior`, `ActivityTaskPollerBehavior` and `BridgeTaskPollerBehavior` are stable options and are mutually exclusive with fixed maximum poller counts; combining them returns an error from `worker.New`. Capacity governors (fixed and resource-based) and poller autoscaling; a resource-based governor targets CPU and memory utilization and respects container memory limits; custom capacity governors are allowed. Pollers honor server `PollerScalingDecision` suggestions within min/max bounds, enroll automatically when the namespace capability requires it and the poller type is left at its default (initial 5, min 1, max 100), report `PollerPoolInfo{TargetPollers}` on poll requests and worker heartbeats, and consume versioned weighted poller-group snapshots keeping at least one pending poll per advertised group (even weight 0) and tagging polls with wire field `poller_group_id`.
- **Dynamic handlers (T19):** catch-all workflow, activity, signal, query and update handlers.
- **Cancellation and handlers (T20):** cancellation scopes, detached contexts, wait conditions, and a warning when a workflow ends while signal or update handlers are still running unless an unfinished-handler policy allows it.
- **Options:** priority and fairness (Q07, Q08), start delay (W21), user metadata (W23, including current details), behavior per workflow type (Q05), task queue configuration (Q12), worker settings (Q14), activity rules (W28), virtual time (W29), and Direct Activity client methods (A11).
- **Bridge (T13, T14, T31, T32, T35, T36):** `bridge` package with a unified **bridge operation handler** (`NewOperation`, `MustNewOperation`, `NewDynamicOperation`, `MustNewDynamicOperation`, options carrying the operation name and typed input/output) that returns a sync result (`NewSyncResult`) or one async backing through a bridge-aware client: `StartWorkflow`, `StartUntypedWorkflow`, `StartUpdateWorkflow`, `StartUpdateWithStartWorkflow`, `StartActivity` and `StartUntypedActivity`. The bridge-aware client exposes `WorkflowClient` and propagates links and request IDs; it enforces one async backing and one signal per invocation (signal and signal-or-start share the limit), requires a workflow ID for signal-or-start, defaults async backing task queues to the operation task queue, requires an activity ID plus start-to-close or schedule-to-close timeout for a Direct Activity backing, and returns retryable `INTERNAL` for handler validation errors and non-retryable `NOT_IMPLEMENTED` for unsupported update cancellation or servers older than 1.32. Operation cancellation callbacks cover workflow run, workflow update and Direct Activity executions (`CancelWorkflowRun`, `CancelWorkflowUpdate`, `CancelActivityExecution`; `ErrCannotCancelWorkflowUpdate`). Handler context carries endpoint, service, operation and bridge serialization context; typed and dynamic handlers use the same contract. The package also exposes `HandlerError` (retryable and non-retryable), `UnsuccessfulOperationError`, `OperationStartResult`, link converters between bridge operations/callbacks/workflows/events/activities and common links, and client methods for endpoints and Direct calls including completion callbacks of kind `bridge` and `bridgeHandler`, links, on-conflict attach options, long-poll describe and poll-result stages. Callback handler operations use a completion notification request (success payload or failure plus source context) and empty acknowledgement types, receive the source operation's links and context, have a 10-second deadline, return no value, and are identified by state (`Standby`, `Scheduled`, `BackingOff`). Callback support is required in the Go SDK (Chronos extension; the reference docs do not support Go/Java and the current reference Go SDK only adds experimental notification types) and the Tier 2 TypeScript SDK. Direct bridge call callbacks are bounded at 2,000 per execution and 2 MiB total with 1 MiB source context; Direct Activity callbacks use kind `bridge` and require `activity.enableCallbacks` and `[bridge]` enabled, while Direct bridge call handler callbacks use kind `bridgeHandler` and require `bridgeHandler` in the bridge-enabled callback kinds.
- **Sessions, streams, offload, extensions:** `session` package (`session.Create`, `session.Complete`, `session.ErrFailed`; required `CreationTimeout` and `ExecutionTimeout`, `HeartbeatTimeout` default 20 seconds, heartbeat interval capped at 10 seconds, `MaxConcurrentSessionExecutionSize` default 1000), server session-worker options and workflow-session activity placement (Q15; single-session stable identity, multi-session, binding lifecycle and client-side session queue behavior), `streams` package (publish buffer, subscribe iterator, truncate, rollover helper), `offload` package (`converter.StorageDriver`, `StorageDriverClaim`, `StorageDriverSelector`, `StorageDriverWorkflowInfo`, `StorageDriverActivityInfo`, `StorageDriverBridgeInfo` mapped to bridge operation info, `StorageDriverStoreContext`/`SelectContext`/`RetrieveContext`, `StorageDriverLimiter`, `NoopStorageDriverLimiter`, `ExternalStorageConcurrency{MaxDriverOperations, MaxOperationsPerMessage}`, `ExternalStorage{Drivers, PayloadSizeThreshold, DriverSelector, Concurrency}`, `PayloadCodecProvider`, `PayloadHTTPHandlerOptions{Codecs, ExternalStorage}`, `WorkflowTaskFailureError`; S3-compatible with multi-region access points and Google Cloud Storage first-party drivers plus a local-disk development driver; defaults 256 KiB threshold, 0 means threshold default and 1 offloads all, 50 MiB max payload, 64 max driver operations and 8 per message when concurrency zero, SHA-256 verify on retrieve). Storage references are encoded with payload codecs and readable by clients without storage; store, selector and retrieve methods take a `context.Context` plus a request struct (namespace on store/selector; no caller values on retrieve), and no context is ever stored inside a request struct (section 9.7). Extensions register interceptors, context propagators, converters, codecs, definitions and hooks; payload codecs support `CodecContextPropagator`/`EncodeHeaders` opt-in header encoding and serialization contexts for workflow, activity and bridge payloads. Context propagators carry headers from client to workflow and workflow to activities and children. AI/agent plugin contract and Google ADK adapter are in section 7.27 (T34).
- **Integration packages (T15, T33, T34):** ship and document the current reference Go integration equivalents: AWS Lambda worker adapter (`integrations/lambda`, per-invocation lifecycle with Lambda-tuned defaults and deadline-aware graceful shutdown), Google Cloud Run worker bootstrap/config and OpenTelemetry defaults (`integrations/cloud`), first-party S3-compatible and Google Cloud Storage payload-offload drivers (`integrations/offload/s3`, `integrations/offload/gcs`), AWS Secrets Manager secret source for connector/config secrets (`integrations/secrets/aws`), Datadog tracing (`integrations/observability/datadog`), environment/config loading helper (`integrations/config/env`), cgroup-aware system information (`integrations/system`), Tally/Prometheus metrics adapter (`integrations/metrics/tally`), OpenTelemetry v1/v2 and OpenTracing tracing integrations, determinism analyzer (`integrations/check`, wrapped by `chronos check`), Live streams client helpers (`streams`), and Google ADK adapter (`adk`). Paths are Chronos package names; the audit maps them one-to-one to the reference module paths.
- **Payloads and failures:** payload converters (composite order: nil, byte slice, proto JSON, proto, JSON, transfer-type conversion support via `NewTransferTypeConverter`), a codec interface for compression or encryption (ship an AES-GCM example) with a codec endpoint the UI can call (T08; encode, decode, download), a failure converter with encodable common attributes (message and stack trace moved into an encoded payload), typed indexed-attribute keys, and interceptors for client, workflow and activity (T07), including an OpenTelemetry interceptor that propagates trace context in headers and an OpenTelemetry v2 extension. Tracing/propagation options expose `EncodeHeaders` and `CodecContextPropagator`: only opted-in producers encode header values through the configured codec and receiving consumers use a private decoded view; user-supplied wire-ready headers remain unchanged. The tracing interceptor package backs the v2 integration.

### 9.5 Determinism linter (X09)

`chronos check ./...` is a `go/analysis` analyzer shipped in the SDK module (`sdk/lint`). In functions registered as workflows it flags: `time.Now`/`time.Sleep`/`time.After`, `math/rand` and `crypto/rand`, `go` statements, `select` on non-SDK channels, `range` over maps (unless sorted), `os` and `net` imports, and calls to functions that transitively do those things when they can be resolved. Provide a `//chronos:allow` comment escape hatch. Test it with `analysistest`.

### 9.6 TypeScript SDK (Tier 2)

Package `@chronos/sdk` with the same concepts. Workflows run in a `node:vm` context with `Date`, `Math.random`, `setTimeout` and `crypto` replaced by deterministic implementations backed by the replay engine. The same conformance scenarios run against it, written once as language-neutral specs.

### 9.7 Go API shape rules (sign-off for section 9)

These rules pin the ambiguous corners of sections 9.1–9.6; the compiled form is `docs/design/sketches/`. They change no behavior, numbers, or parity meanings.

- **Two context types, never interchangeable.** Inside workflow code, APIs take `workflow.Context` (the trusted, replay-safe context: no cancellation deadlines from the network, deterministic primitives only). Everywhere else — client, worker, activities, testsuites, storage drivers — APIs take `context.Context` first. `workflow.Context` is not convertible to `context.Context`. Storage-driver methods are signed `Store(ctx context.Context, req StoreRequest) error` etc.; request structs carry namespace/values but never a stored context. Constructors that do no blocking I/O (`client.New`, `worker.New`) take no context and return errors; `Run(ctx)`/`Stop()` are the worker lifecycle (`Stop` is idempotent and bounded by the existing `WorkerStopTimeout`).
- **Options.** One function per operation, taking its `Options` struct (`CancelWorkflow(ctx, ..., CancelWorkflowOptions)`); no `*WithOptions` duplicates. `Options` structs are the rule; functional options are used only by `local.Start`, where options are composable overlays on a zero-required-arguments constructor. Patch/update structs (activity option updates, schedule patch) use pointer fields so unset ≠ zero; constructor structs document per-field zero semantics at the field (0=default, 0=unlimited, negative=disable) and `Validate()`/constructors reject invalid combinations with errors — never panics. The only panicking public API is the `MustX` family (`MustNewOperation`, `MustLoadDefaultClientOptions`), documented at each declaration following the stdlib `template.Must` convention.
- **Generics and iteration.** The registration/replay core is dynamic (`any`, func values, names) because replay must match recorded commands by activity/workflow type name. Typed ergonomics are generic facades over that core: `workflow.ExecuteActivityAs[T](ctx, fn, args...) Future[T]` with `Get(ctx) (T, error)`, and typed client helpers (`ExecuteWorkflowAs[T]`, `QueryWorkflowAs[T]`, `UpdateWorkflowAs[Req, Resp]`). No other generic surface: internal engine/store code is not generic. History iteration is `iter.Seq2[Event, error]` and stream subscription is `iter.Seq2[Message, error]`; both stop promptly when the caller's context is cancelled between yields. The hero example (9.1) uses the generic facade.
- **No wire leakage.** No public core-SDK signature references `gen/chronos/v1` or Connect/gRPC types. `RawResponse` fields are `[]byte` (protojson bytes). The workflow-service proxy is `proxy.NewHandler(client, proxy.Options{...}) (http.Handler, error)` in the leaf package `sdk/proxy` — the only SDK package importing generated code — mounting the Connect handler so applications do not pull server types into client code. Snake_case appears only in `.proto`, JSON and SQL; Go fields are `TargetPollers`, `AuthContext`, `EventID`. Wire→SDK spelling map: `…ById`→`…ByID`, `ApiKey`→`APIKey`; RPC names themselves are unchanged. Bridge handlers return `bridge.HandlerError{Retryable bool}` and the gateway alone translates it to wire codes.
- **Error mapping (wire detail → Go).** Every typed Go error unwraps so `context.Canceled`/`context.DeadlineExceeded` remain detectable with `errors.Is` through the typed wrapper. `WorkflowAlreadyStarted` → `client.ErrWorkflowAlreadyStarted` (completes the `ErrorWhenAlreadyStarted=false` handle return); `NamespaceNotFound` → `client.ErrNamespaceNotFound`; `QueryFailed` → `*workflow.QueryError`; `UpdateRejected` → `*workflow.UpdateRejectedError`; `StaleTaskToken` → `client.ErrStaleTaskToken` (retryable precondition); `ResourceExhausted` → `client.ErrResourceExhausted` (retryable, honors server retry delay); all other details → `*client.ServerError{Code, Detail, Cause}` with `errors.Is` against `client.ErrServer`. `workflow.ApplicationError` has unexported fields (`message`, `errType`, `nonRetryable`, `nextRetryDelay`, `category`) with accessors and typed categories `ApplicationErrorNormal`/`ApplicationErrorExpected`; `converter.WorkflowTaskFailureError` is a marker error an activity returns to fail the workflow task with a cause instead of scheduling a retry. Typed errors are created by constructors (`NewApplicationError`), never struct literals.

---

## 10. Chronos+ Feature Specs

### 10.1 Jobs fast path (X01)

For high-volume fire-and-forget work that does not need durable orchestration. Jobs have no event history, just a row and an attempts log, so they reach 10x the throughput of workflows.

- Table `jobs` with: ID, namespace, queue, kind, payload, state (`scheduled`, `available`, `running`, `completed`, `retryable`, `dead`, `cancelled`), priority, attempt and max attempts, `run_at`, timeout, `unique_key`, `idempotency_key`, tags, lease expiry, last error.
- Claim with `FOR UPDATE SKIP LOCKED` ordered by priority, then `run_at`. Lease with heartbeats, a reaper requeues expired leases, retries use exponential backoff with full jitter, and exhausted jobs go to the dead state (dead-letter queue) and can be retried from the UI.
- Unique-key dedupe against live jobs, idempotency keys dedupe within retention, bulk enqueue up to 1000 in one transaction.
- SDK: `jobs.Register(worker, "email.send", handler)`, `client.Jobs().Enqueue(ctx, ...)`. Jobs can start a workflow, and a workflow can enqueue jobs from an activity.
- Shown in the same UI under Queues, with the same concurrency group and rate limit controls (X02).

### 10.2 Concurrency groups (X02)

A group is a key expression (for example `customer_id` from an indexed attribute or job tag) with `max_running`, `rate_per_sec` and `burst`. Workflow starts and jobs that exceed the cap wait in a fair queue (round-robin across keys, using the fairness scheduler of section 7.14). Configure per namespace and per task queue through the API, CLI and UI. Add a fairness test: one noisy tenant with 10,000 tasks and 10 quiet tenants with 10 tasks each; the quiet tenants' p99 wait must stay below a documented bound.

### 10.3 Declarative workflows (X03)

A YAML or JSON document registers a workflow type. A built-in interpreter worker (`chronos worker --declarative`) executes it using the same engine and history. Schema (versioned `apiVersion: chronos/v1`):

```yaml
name: onboard-customer
input: { email: string }
steps:
  - id: create
    http: { method: POST, url: https://api.example.com/users, body: "{{ input }}", retry: { max_attempts: 5, backoff: 2 } }
  - id: wait_verify
    wait_signal: { name: email_verified, timeout: 48h }
  - id: branch
    if: "{{ steps.wait_verify.timed_out }}"
    then: [ { id: remind, http: { method: POST, url: https://api.example.com/remind } } ]
  - id: fanout
    parallel:
      - { id: crm, http: { method: POST, url: https://crm.example.com/leads } }
      - { id: welcome, sleep: 1h }
output: "{{ steps.create.response }}"
```

Step kinds: `http`, `activity` (call a registered activity by name), `connector` (X13), `sleep`, `wait_signal`, `approval`, `if`, `parallel`, `foreach`, `child`, `set`. The expression language is a small safe subset (use `expr-lang/expr`) with no side effects. Validate definitions on upload with precise error positions. The UI has a definitions page with a read-only graph.

### 10.4 Approvals (X04)

`approval.Request(ctx, opts)` creates an approval row keyed by workflow ID, run ID and request ID (idempotent per key), waits on a signal or timeout, and returns the decision with the decider's identity, comment and time. `approval.Options{Title, Details, Timeout, Approvers, RequiredApprovals}` has a default timeout of 24 hours and an optional list of allowed approver principals/roles; approvals may require one or more decisions. `DecideApproval` is idempotent per approval for the same decision and returns a conflict error for a conflicting decision or after the approval closed; the decision is recorded as a signal in workflow history. API: `ListApprovals` (filter by namespace, status, workflow ID and type), `GetApproval`, `DecideApproval` (approve or reject with comment). UI: an inbox with filters, one-click decisions, expiry countdown and a full audit trail. Test: timeout, duplicate decision, concurrent conflicting decisions, and history replay after a decision.

### 10.5 Triggers (X05)

Inbound webhooks start or signal a workflow with a payload mapping, verified with HMAC-SHA256 in `X-Chronos-Signature` computed over the raw body with a per-trigger secret; the verification rejects a timestamp older than 5 minutes to prevent replay (`X-Chronos-Timestamp`). The trigger maps JSON fields to workflow input, workflow ID (with a template and optional dedupe key so a retried webhook does not start twice), namespace and task queue, and records a delivery row with status. Outbound webhooks fire on workflow events (started, completed, failed, timed out, terminated) with retries (exponential backoff, at most 10 attempts, then dead-lettered and shown in the UI) and a delivery log with response status and latency. Secrets are stored encrypted or referenced, never returned in list responses or written to history.

### 10.6 Visual debugging (X06)

The history page has: a compact event timeline grouped by activity, timer and child; a waterfall showing duration and gaps; a parent and children tree; a replay stepper (previous and next event, showing pending activities, timers and buffered signals at each point, computed from the history in the browser); and a side-by-side diff of two executions of the same type that highlights the first diverging event. The stepper must handle histories up to 10,000 events in the browser without blocking the main thread for more than 100ms.

### 10.7 Developer experience extras (X08, X11, X12, X13, X14, X15)

- **Time-skipping dev server (X08):** `chronos dev --skip-time` advances the server clock only for timers, workflow task timers, retries and schedule next-fire calculations by a configurable step (default 1 hour per `--skip-time-step`), never for real wall-clock timestamps recorded in new events; each skip is logged and exposed on `/healthz`. It is disabled unless the flag is present and never runs in production mode.
- **Scaffolding (X11):** `chronos new <name> --lang go|ts` generates a service with one workflow, one activity, a test using the test environment, a Dockerfile and a README. Generated Go code builds with `go test ./...` and the scaffold prints the next command to run.
- **Deadlines (X12):** a workflow calls `workflow.Deadline(ctx, workflow.DeadlineOptions{At, Escalation})` or declares a deadline in its start options. Escalation kinds: signal a handler, call a webhook, raise priority to a configured key, or fail the workflow with a timeout error. The engine stores the deadline as a timer independent of workflow code so it fires even if the workflow is blocked or no worker is polling; one escalation per deadline; idempotent on replay. Test: deadline fires with a stopped worker.
- **Connectors (X13):** `sdk/connectors` provides activities for HTTP (default start-to-close 30s, retries 3 with exponential backoff), Postgres SQL (30s, 3 retries), S3-compatible storage (5m, 3 retries), SMTP email (30s, 5 retries) and Slack webhook (10s, 3 retries), each overridable per call. Secrets come from references (`secret://name`) resolved on the worker, never stored in history; missing secrets fail the activity with a non-retryable configuration error.
- **Config as code (X15):** `chronos apply -f dir/` reads YAML for namespaces, task queues, releases, indexed attribute definitions, schedules, concurrency groups, triggers, quotas, alert rules and declarative definitions, computes a diff, and applies it idempotently (`--dry-run` prints the diff). Resources are keyed by namespace and name, unknown kinds or fields fail validation before any change, and each apply records a revision in the definitions table. `chronos apply --prune` deletes managed resources absent from the files with confirmation.
- **Quotas and metering (X14):** per-namespace limits on concurrent executions, actions per second (starts, signals, updates and schedule actions count as actions), and stored bytes, enforced by the gateway and background jobs; exceeding a quota rejects the request with `ResourceExhausted` cause `QuotaExceeded` or pauses schedule actions. Usage counters (actions, storage bytes, concurrent executions, per workflow type) are updated transactionally and exposed through `GetQuota`/`SetQuota`, metric names, a CLI, and a dashboard page with the current period and limits. Test: quota exhaustion blocks starts and recovers after the window resets.

### 10.8 Alert rules (X10)

An alert rule is a namespace-scoped record with a unique name and: a filter expression over workflow attributes (using the catalog filter language), a rule kind `duration_exceeded` with a threshold duration or `failure_rate` with a count and window (for example at least 5 failures in 10 minutes), a destination webhook (URL, HMAC secret reference, optional Slack-compatible payload), a cooldown (default 15 minutes) and enabled flag. The background evaluator runs every 30 seconds, evaluates enabled rules, and fires an alert event when the condition matches; it records at most one open alert per rule and workflow (or per rule for a rate condition) and suppresses repeats during the cooldown. Delivery uses the outbox with exponential backoff, at most 10 attempts, then marks the delivery failed and shows it in the UI. `ListAlertRules`, `GetAlertRule`, `SetAlertRule`, `DeleteAlertRule`, `ListAlertEvents` expose management and history; metric `chronos_alert_rules_fired_total{rule,kind}` counts fires. UI: an alert rules page with a test-fire action and an open alert list. Test: a long-running workflow triggers once, a failing burst triggers a rate alert once per cooldown, and delivery retries to the dead state.

---

**Cross-cutting Chronos+ requirements.** Every Chronos+ feature is namespace-scoped, authorized through the same role and authorizer model as parity APIs, rate-limited through the same gateway limits, and exposed through the corresponding service, CLI and UI pages named above. Mutating extras that touch workflow state or catalog-visible records write the state change, catalog update and outbox event in one transaction (X07). All externally callable mutating APIs accept an idempotency key or request ID where retry can repeat work, and all list APIs use opaque keyset pagination with a 1,000-row maximum page. Extras must not bypass event history, payload codecs, indexed-attribute limits, principal attribution, retention or replication rules: for example an approval decision is a signal in workflow history, a trigger start uses the normal start policies, and a deadline escalation uses normal signal/priority APIs. Each extra has at least one conformance scenario named after its X-row and concrete metrics where listed in Appendix I.1. No additional X rows are added in this pass: the sixteen existing rows are specified at a level that can be implemented and tested without ambiguity.

## 11. Web UI

React 19 and TypeScript 7, dark and light themes, responsive, keyboard friendly, accessible (Lighthouse accessibility 90 or higher). Lists update live over SSE through TanStack Query invalidation. A login screen takes an API key.

1. **Namespace switcher** in the header, remembered per browser. Time format toggle (UTC, local, relative). System-worker toggle for operator views.
2. **Workflows:** filter bar using the catalog filter language with autocomplete for attribute names, query validation errors with position, sortable columns, multi-select bulk actions (cancel, terminate, signal, reset, pause, unpause, update options, delete), count with a progress indicator for large sets, and **saved views** stored per browser (at most 20 views, names at most 255 characters, default view per page, shareable URL; relative time expressions such as `NOW() - '1h'` stay relative while the picker can save an absolute range). A **failure watchlist** view lists workflows with repeated workflow-task problems (default threshold 5 consecutive workflow-task failures, dynamic config; 0 disables the view) and shows the latest failure cause.
3. **Workflow detail:** summary (status, type, task queue, run chain, timings, annotations, indexed attributes, build, principal, virtual-time info and fast-forward controls when enabled), **start workflow like this one** action prefilled from the current start event, input and result viewers (JSON tree with copy), **pending activities** (attempt, last failure, next retry, heartbeat details, pause, reset and update-options controls; paused and reset state badges; who performed an operation, when and why, and whether `PauseInfo` came from a manual operation or an activity rule with rule ID; `PauseInfo` shown in workflow describe and the pending-activity filter; activity operation actions produce no history events and leave no record after the activity completes or the workflow closes), pending children, pending updates, failure details with stack traces. Panels to send signals, run queries (including stack trace and metadata), send updates, cancel, terminate, pause, unpause and reset, with JSON editors. A **metadata tab** shows static summary and details and dynamically updated current details (sanitized Markdown), plus links and completion callbacks (including bridge handler callback state and completion notifications).
4. **History:** Timeline, All, Compact and raw JSON views, event grouping using event group labels and inbound update/signal references, waterfall, child and parent relationships (`@xyflow/react`), replay stepper and execution diff (X06), export and download, and import of a history file at `/import/events` for local development (one workflow at a time, disabled in production).
5. **Schedules:** list, create and edit form with a next-5-runs preview and matching-times picker, pause and unpause with notes, trigger with overlap policy, backfill, recent actions, last completion result and last failure, and virtual-time info and fast-forward controls when enabled on a schedule.
6. **Task queues:** pollers with last access time, builds, current/target poller counts, autoscaling state and poller group, loaded single-session queue count, backlog size and oldest task age, priority and fairness statistics, task queue configuration editor (rate limits, reasons, fairness weight overrides).
7. **Jobs and queues (X01, X02):** depth, running, dead-letter view grouped by error, concurrency group editor, bulk retry.
8. **Releases:** builds, current and ramping (set or clear ramp with percentage and confirmation), `pinned` executions, drainage status and last checked time, build metadata, compute configuration for on-demand workers.
9. **Direct Activities, Bridge, Archival, Replication, Principal views:** list and detail pages for Direct Activities (including callbacks and links, eager/paused/reset state, and a Principals section showing started by, last worker with identity, closed by when at least one principal has a name), bridge endpoints and calls with callback states, links, poll stages and circuit breaker status, an archive browser, namespace replication and failover status with a handover or forced failover action, and namespace restore status showing state, host cluster, start/close time, job run ID, processed/total executions and ETA with restore progress refresh.
10. **Approvals inbox (X04), declarative definitions (X03), webhooks (X05), alert rules and open alerts (X10), quotas (X14).**
11. **Admin:** namespaces (including capabilities and limits, soft delete, restore, and restore status; soft-deleted namespaces can be filtered and restored), indexed attributes and custom aliases, API keys, codec endpoint setting, dynamic configuration editor, worker registry with worker-settings editor (cache size, poller behavior), worker session options, poller pool/activity binding details and session worker drain state, activity rules page (list, create, delete, trigger, force-scan status, expired and active states), cluster info.
12. **Local example workbench and agents page:** `/namespaces/:namespace/catalog` and `/namespaces/:namespace/catalog/:exampleId` are a local-development-only example workbench (available only when the UI runs in development mode with local runtime settings; otherwise the route returns 404). It browses example descriptions, supports filters synced to the URL, shows the example's worker start command and resolved namespace/task queue, and opens a detail page to run the example; it is not the workflow catalog/listing. `/namespaces/:namespace/agents` is an informational agent-integration page with no runtime controls; durable agent features remain the T34 plugin contract and X16 toolkit.

**Demo mode:** `chronos dev --demo` seeds a namespace with realistic data: an order workflow with approval and compensation, a cron report schedule, a long-running subscription that uses rollover, a failing workflow with retries, a declarative onboarding workflow, and a job stream, plus built-in workers so the dashboard always looks alive.

**UI action controls and configuration:** `disableWriteActions` disables all action controls and overrides per-action switches, and the UI server rejects write requests to its HTTP API while query endpoints remain usable; per-action switches (workflow terminate, cancel, signal, update, reset, pause, batch actions, start workflow, activity commands) default false. The UI reads configuration from environment variables and a config file (Appendix I.3). Write-action flags and OIDC/CORS/TLS settings apply to the server-side UI API, not only visual controls.

---

## 12. CLI (`chronos`)

Command groups are named after the capability (not the reference CLI's branding). Appendix H is the complete command and flag catalog for T26; no capability in the reference command surface is omitted, and every command below maps to a service method in Appendix G.

- **Server and dev:** `chronos server`, `chronos dev [--demo] [--skip-time]` (starts Postgres through Docker or uses `CHRONOS_DATABASE_URL`, runs migrations, serves server and UI on one port), `chronos migrate`, `chronos new`, `chronos apply -f`, `chronos bench`, `chronos check ./...`, `chronos offload gc`.
- **Workflows:** `chronos workflow cancel|count|delete|describe|execute|execute-update-or-start|fix-history-json|list|metadata|pause|query|reset|result|show|signal|signal-or-start|stack|start|start-update-or-start|terminate|trace|unpause|update|update-options|export|import|replay`. Bulk-capable commands accept `--query`, `--reason`, `--rps` and `--yes`. `workflow reset` has the `with-update-options` subcommand. Chronos extends `workflow update execute|start` and the update-or-start commands with `--completion-callback` and `--link` flags for W30; update callbacks are otherwise exposed through the Go SDK extension.
- **Activities:** `chronos activity start|execute|describe|list|count|result|cancel|terminate|delete` target Direct Activities only (workflow activities live inside their workflow); `complete|fail|pause|unpause|reset|update-options` target a workflow activity with `--workflow-id` or a Direct Activity without it (the unified API targeting of 7.15). `pause` is single-activity only (no `--query`); reset, unpause and update-options accept `--query` for workflow activities, while Direct Activity batch forms are cancel, terminate and delete only. `complete` targets either kind by activity ID; `fail` targets either kind by activity ID. Direct Activity start/execute accept completion callbacks, links, on-conflict attach options and eager execution flags.
- **Activity rules:** `chronos activity-rule create|describe|delete|list|trigger` (`--id`, `--description`, `--expiration-time`, `--workflow-filter`, `--activity-predicate`, `--action pause-activity`, `--force-scan`, `--identity`, `--reason`, `--yes`). Activity rules are namespace-scoped and gated by the activity-rules feature flag.
- **Schedules and batch:** `chronos schedule create|describe|list|update|toggle|trigger|backfill|delete|list-matching-times`, `chronos batch describe|list|terminate`. Bulk workflow and activity operations are started by passing `--query` to the workflow or activity command; batch jobs report progress and can be terminated.
- **Routing and releases:** `chronos task-queue describe|list-partitions|config get|config set` (describe reports pollers, backlog and 30-second rates with `--report-config`, `--report-priority-stats` and `--report-reachability`; config requires `--task-queue` and `--task-queue-type workflow|activity|bridge`), `chronos release create|delete|list|describe|create-build|delete-build|describe-build|set-current-build|set-ramping-build|owner set|owner unset|update-build-metadata|update-build-compute-config|validate-build-compute-config|compute-config` (provider subcommands for on-demand workers; `compute-config` supports scaling-group `--region-id`, describe displays provider identifiers without AWS external IDs, and legacy worker-deployment aliases are deprecated/hidden except through T10), `chronos worker list|describe|count|settings get|settings set`.
- **Bridge:** `chronos bridge endpoint create|update|delete|get|list`, `chronos bridge call start|execute|describe|list|count|result|poll|cancel|terminate|delete` (`poll` waits for a stage; `start`/`execute` accept `--callback`, `--link`, `--attach-on-conflict` options).
- **Admin:** `chronos namespace create|describe|list|update|delete|failover|soft-delete|restore|describe-restore`, `chronos admin cluster describe|health|list|remove|system|upsert`, `chronos admin attribute create|list|remove`, `chronos apikey create|list|revoke`, `chronos dynamicconfig list|get|set`, `chronos config get|set|delete|delete-profile|list`, `chronos env get|set|delete|list`, and the low-level diagnostic group `chronos admin db ...` (section 7.38, T37) covering execution history show/describe/import/rebuild/replicate/delete/refresh-tasks/bridge-state scan, shard/history-host/membership/task-queue diagnostics, DLQ operations, schedule migration/audit/status, delegated batch, release state describe, catalog list/count, payload/task decode and PostgreSQL schema setup/update/create/drop database. The diagnostic tool requires system/admin authorization, confirms destructive actions unless `--yes`, and maps only PostgreSQL backends; non-PostgreSQL admin tools are excluded. `namespace soft-delete|restore|describe-restore` are Chronos extensions because the reference CLI has no soft-delete or restore command; they target the global namespace or accept `--namespace`/`--namespace-id`, and restore waits by default for cluster convergence and reports the started restore job.
- **Chronos+:** `chronos jobs enqueue|list|retry|cancel`, `chronos definition apply|list|delete`, `chronos approval list|decide`, `chronos quota get|set`, `chronos alert list|set|delete|test`, `chronos triggers list|delete`, `chronos offload gc`.

Output is a readable table by default and `--output json|jsonl` for scripts. Provide shell completion.

The complete command catalog with flags is Appendix H.

---

## 13. Observability

- **Prometheus:** the service metric families in Appendix I.1 and the complete service metric name catalog in Appendix I.5.1, all prefixed `chronos_`: per-service requests, latency and errors by type/cause; workflow task schedule-to-start and replay latency, attempts and completion; completion pagination inflated bytes, buffer-lost and paginated bytes; early workflow task heartbeat buffered input, results, dispatch latency and inflight attempts; speculative workflow task commit/discard metrics; activity schedule-to-start, execution and end-to-end latency; task queue backlog, oldest age, poll success/timeout, no-poller tasks, queue handoff latency and dispatch; poller scaling decisions by decision and reason; session worker binding/unbinding and queue drain; timer lag; history events appended and size at close; schedule actions, missed catch-up windows, buffer overruns and rate-limiting; workflow success, failure, cancel, terminate, timeout and rollover; namespace restore refresh failures, throttled refreshes and skipped executions; replication stream health, lag, backlog, applied tasks, discarded errors, catchup/handover readiness; client redirection; bridge requests, latency, preprocessing errors, completion callbacks, circuit breaker state, dynamic worker pool scheduler, outbound operation and callback metrics; worker registry heartbeats and worker settings updates; activity rule matches; virtual-time transitions, skipped duration and session skip count; alerts fired; payload offload; live streams; job and quota metrics (`chronos_job_*`, `chronos_quota_*` equivalents). Appendix I.5 lists every mapped service and SDK metric name. Ship Grafana dashboards in `deploy/grafana/` and a compose profile `monitoring`.
- **Tracing:** OpenTelemetry spans for every API call and task, with trace context stored in workflow headers so a trace follows a workflow across activities and children; OpenTelemetry v2 extension (metrics and traces with context propagation) as the reference integration (T33).
- **Logging:** structured `slog` JSON with `namespace`, `workflow_id`, `run_id`, `task_queue`, `event_id`. Never log payload contents by default.
- Expose `pprof` endpoints on a separate admin listener, off by default, loopback-only unless explicitly overridden and behind the same admin authentication; handlers are mounted manually on the admin mux only when enabled (never blank-import `net/http/pprof`, which would also expose them on the public listener).

---

## 14. Non-Functional Requirements

| Area | Requirement |
| --- | --- |
| Durability | A committed state change survives crashes of any server or worker. No event loss and no duplicate event IDs. |
| Consistency | Strong: catalog, history and mutable state change in one transaction. |
| Delivery | Workflows effectively exactly-once through replay; activities at-least-once; jobs at-least-once. |
| Throughput targets (4 vCPU, Postgres in Docker, report honest results) | 1,000 workflow starts per second; 2,000 workflow tasks per second; 3,000 activity completions per second; 10,000 jobs per second on the fast path |
| Latency | Idle schedule-to-start p99 under 50ms with NOTIFY wakeups; timer firing within 100ms of due time under normal load |
| Replay | Replaying a 10,000-event history in the Go SDK takes under 500ms |
| Security | Hashed API keys with scopes, constant-time compare, request size limits, no payload logging, codec-based encryption, SQL built only from parameterized queries, outbound URLs validated by one shared SSRF policy (https-only; private, link-local and reserved ranges — including cloud metadata addresses — denied by default; redirects re-validated; DNS resolved-and-pinned; timeout and body caps) with an explicit dev-only `allowPrivateURLs` escape |
| Operations | Config by env vars, flags and file, validated at startup. Graceful shutdown drains in under 30s (stop accepting → drain → close pools). `GOMEMLIMIT` is set from the container memory limit in `internal/app` (≈90% of the limit) and `GOMAXPROCS` is passed through to the runtime's container-aware default, never hard-coded. Postgres 15, 16, 17 in the CI matrix. Zero-downtime rolling restarts of server replicas. |

---

## 15. Testing Strategy

1. **Unit tests:** backoff math, retry policy, cron and calendar next-run (including DST), filter language parser, token bucket, stride scheduler, expression evaluation.
2. **Conformance suite** (`test/conformance`): one scenario per parity row, named by ID, run against a real server and Postgres through the shared harness of item 8 below (one container per package, one schema per test), so conformance and integration are one suite, not two. `docs/PARITY.md` is generated from its results. This suite is the definition of done for each row.
3. **Replay corpus:** record histories from every conformance scenario and from the examples into `testdata/histories/`. CI replays all of them with the current SDK. Add a deliberate-breaking-change test that proves non-determinism is detected.
4. **Property tests** (`rapid`): random sequences of commands and external events against the state machine never violate invariants I1 to I7, and mutable state always equals the state rebuilt from history.
5. **Torture test** (`make torture`): run a fleet of 10,000 workflows that mix activities with random failures, timers, signals, updates, child workflows and rollover, while a chaos script kills and restarts server replicas and workers, pauses Postgres connections with `toxiproxy`, and skews clocks. Assert at the end: every workflow completed with the expected result, every activity ran at least once, none ran after its workflow completed, no history has gaps, and no task rows leaked.
6. **Concurrency tests:** 50 pollers contending for tasks never claim a task twice, concurrency limits are never exceeded, and two replicas never both fire the same schedule or timer.
7. **Replication tests (T11):** two servers with two Postgres instances, failover and failback under partitions.
8. **Integration tests** with `testcontainers-go` for every API method, auth scope check and retention path, behind the `integration` build tag. One shared container per package (started once in `TestMain`), a unique schema (or database) per test created from a template, and `CHRONOS_TEST_DATABASE_URL` to reuse a compose Postgres locally; the full matrix runs on Postgres 17 per PR with 15/16 as nightly smoke (section 19).
9. **Naming check:** `scripts/check-naming.sh` fails CI if a reference-branded name appears in code, protobuf, SQL, UI strings or docs outside the four allowed locations: the glossary (`docs/prd/01-tech-stack-and-glossary.md`), `docs/PARITY_AUDIT.md`, `docs/parity/**` and the compatibility layer (`internal/compat/**`). The generated `PRD.md` mirror is exempt only for lines copied from allowed files. Run `scripts/check-naming.sh` before every commit.
10. **Web UI:** Vitest for components, Playwright end to end (login, start a workflow through the API, watch it appear live, signal it, see it complete, reset a failed one, decide an approval).
11. `make test` runs unit tests with `-race -count=1`. Use `goleak` in `TestMain` of every package that starts goroutines, with an explicit ignore list for pgxpool and `net/http` background goroutines (options in section 18). Timing-sensitive suites (the 100ms timer target) run in a separate job without `-race`, whose distortion would make the assertion meaningless. Coverage gate: at least 80% on core `internal/` packages via `go test -coverpkg=./internal/...` excluding `gen/`, `internal/compat/` and migrations, enforced in CI (section 18).

---

12. **Source-complete reference pass scenarios (2026-12-18):**
- **T37 diagnostic admin tool:** `TestConformance_T37_*` covers execution show/describe bounds and payload decoding, import/rebuild/replicate round trip against PostgreSQL, refresh-tasks by ID/query, read-only bridge-state scan checkpoint/resume, shard/history-host/membership/task-queue diagnostics, DLQ read/purge/merge/list and job describe/cancel, schedule migrate dry-run versus `--execute`, migrate status, missed-run audit/resume, delegated batch start/resume/stop, release describe, catalog list/count, payload/task decode variants, destructive confirmation/`--yes`, authorization failure, and PostgreSQL schema setup/update/create/drop; non-PostgreSQL admin tools are absent.
- **Reference catalog attributes and events:** offloading/retrieving payloads updates `ExternalPayloadCount`/`ExternalPayloadSizeBytes` in the same transaction and filters see the new values; `ParentRunId`/`RootRunId` populate catalog filters; reserved names (`NamespaceId`, `NamespaceDivision`, `Annotations`, `AnnotationsEncoding`, `CatalogTaskKey`) are rejected for custom registration and filters; event enum tests prove update rejection writes no event and compatibility property events are never emitted by normal operations; every failure cause in Appendix D.5 maps from a server condition and appears in diagnostics/metrics where applicable.
- **Configuration and metrics catalogs:** every key in Appendix A.1 loads/validates with its scope and default and the excluded non-PostgreSQL key is rejected; every metric in Appendix I.5 has the documented type/suffix and can be registered without conflicts; dynamic config constraints (`namespace`, `taskQueueName`, `taskType`) select the most specific match and reload metrics update.
- **CLI and controller corrections:** `compute-config` scaling-group `validate`/create/update/describe/remove tests cover `--region-id` replacement/removal limitation, multiple groups/regions, provider identifier output and absence of AWS external IDs, legacy worker-deployment alias deprecation/hidden status and T10 mapping; release-controller tests cover `Release`/`BuildResourceTemplate`/`Connection`/`ClusterConnection` reconcile, worker groups, Manual/AllAtOnce/Progressive/gate/rollback/sunset, conditions, ownership claim/set/unset, limits and legacy alias rejection; pre-release/experimental controller features are exercised behind build flags.
- **SDK proxy and UI informational routes:** service proxy server tests forward headers by default, honor `DisableHeaderForwarding` and pass through interceptors; HTTP CONNECT proxy tests cover Go environment behavior (including the loopback caveat), TypeScript `grpc_proxy` and explicit language proxy options with Basic Auth and TLS server-name override; UI tests prove the local example workbench returns 404 outside development+local settings and otherwise filters/runs examples, and the agents page renders informational content without runtime controls.
13. **Behaviour-verification scenarios (Phase 3):** every semantic rule in sections 5-10 and Appendices A-J has a named conformance or integration scenario proving observable behaviour, not only catalog mapping.
- **Update and query semantics (W05, W06, W19, W30, W31, W32):** validators accept or reject deterministically, wait-for-accepted and wait-for-completed return the documented outcome, a rejected update never appears in history, update-or-start starts the workflow even when the update is rejected or cannot attach, update completion callbacks validate aggregate limits and fire on completion, rejection, close and rollover, speculative workflow tasks convert or discard with the correct history pointer, and event-group markers add context and inbound update groups with first-ID-wins deduplication. Queries honour server-managed buffering or direct dispatch, rejection conditions, max buffered events and the built-in stack-trace query.
- **Reset, reapply and activity reset (W15, W25, W27, A09):** workflow reset returns to a chosen workflow-task boundary with history rebuilt from the new point; reset options reapply signals and updates using all, signals-only, none and exclusion sets; batch reset accepts first workflow task, last workflow task, last rollover and build targets; activity reset returns to attempt 1, keeps heartbeat details and heartbeat history unless cleared, re-arms per-attempt timeouts, discards retry backoff, leaves the schedule-to-close deadline unchanged, unpauses unless asked to stay paused and emits no history event; reset with move to another build rejects unknown builds and moves the execution as specified.
- **Release and build versioning (Q05, Q09, W22, W25):** current and ramping builds split by hash, 100% does not make a ramping build current, `pinned` and `following` behaviors, build overrides (`pinned`, `one_time`, `following`, `unspecified`), drain status refreshed from open pinned work, 100-build limit with oldest-drained garbage collection, reachability queries, poller and task-queue checks, and moving pinned work through rollover. Option updates on running executions change build override or priority with the documented immediate or next-task effect.
- **Priority and fairness (Q07, Q08, Q12, X02):** priority keys 1 to 5 dispatch lower values first for workflows, activities and schedules with default 3; fairness keys up to 64 bytes and weights 0.001 to 1000 shape dispatch; per-queue default fairness-key rate limits and weight overrides (up to 1,000 keys) use get/set APIs and dynamic-config fallbacks; a concurrency-group test proves one noisy tenant cannot starve quiet tenants and enforces `max_running` and `rate_per_sec` per key.
- **Affinity queues, workflow cache and host/session placement (Q03, Q15, T12, A14):** affinity task queues and workflow cache deliver tasks to the worker holding the execution, reset affinity queues clear ownership correctly, session-worker single and multi-session binding, exclusivity, inheritance, dead-worker drain and unbind follow section 7.31, workflow-session activity placement rejects incompatible task queues and waits while unbound, host sessions pin activities and detect host failure, and shard ownership leases prevent two engines from owning the same shard during membership changes.
- **Schedules (S01-S04, W17, W29):** cron and interval specs, calendar specs with exclusions, jitter and time zones including DST, pause/unpause, trigger, delete, overlap policies, catch-up window, backfill, update field replacement and conflict tokens, upcoming actions in describe, and schedule action workflow IDs. Cron-on-start re-runs after close with the same backoff timer, never combines with start delay, and virtual time skips schedule next-fire calculations according to section 7.12 and 7.29.
- **Batch operations (V03, V04, T37):** batch terminate, cancel, signal, reset, delete and activity operations validate filters, enforce page/cap limits, support pause/resume/stop by job ID, report failures per item and continue retryable work; count by execution status returns approximate grouped counts and rejects unsupported group-by attributes; delegated admin batch operations require authorization and confirmation rules.
- **Archival (N05):** closed workflow histories and catalog records archive to filesystem, S3-compatible and Google Cloud Storage drivers, read APIs return archived histories and listings with fallback, external-storage failures map to `OffloadFailure` and `ExternalStorageError`, and the archival deletion task retries indefinitely after successful archive without losing records.
- **Replication and failover (T11, N07, N09, N06):** two engines on separate PostgreSQL instances propagate histories and catalogs, active-passive global namespaces fail over and fail back under network partitions without double execution, remote-cluster management and namespace replication records converge, namespace soft-delete/restore propagates across clusters, restore jobs refresh every execution and expose progress or ETA, and namespace capabilities and limits follow section 7.30.
- **Bridge operations and callbacks (T13, T14, T31, T32, T35, T36):** endpoint registry create/describe/update/delete enforces unique names, synchronous and asynchronous calls route cross-namespace and cross-cluster, standalone direct calls honor documented limitations and default enablement, per-endpoint caller allowlist defaults to deny, serialization-context propagation encodes and decodes every payload category in the section 7.18 table, the bridge operation handler backs operations synchronously or with one asynchronous backing, supports dynamic handlers and cancel callbacks, enforces one signal per invocation and version gates, and bridge handler callbacks deliver completion notifications at least once with idempotent acknowledgement, links and 10-second deadline.
- **Task queue behavior and partitioning (Q01, Q02, Q06, Q13, Q16, Q17, Q18):** long-poll dispatch, describe task queue pollers/backlog, partition routing and gradual partition movement, eager handoff to a local worker with queue fallback and ignoring build pinning, completion pagination with intermediate/final page validation and buffer-lost errors, per-workflow/process/namespace memory limits and attempt-sensitive overflow behavior, early workflow-task heartbeat best-effort notification and trigger attribution, and poller scaling decisions, automatic poller enrollment and weighted poller-group snapshots.
- **Rate limits and quotas (L01, L02, A07, Q12, X14):** gateway per-namespace and per-API rate limits reject with the retry contract and do not leak tokens across namespaces, task-queue rate limits and per-task-queue activity rate limits take precedence over worker-side limits, system limits warn at warning thresholds and fail or terminate at error thresholds for payloads, history size/count, pending activities/children/signals/cancel requests and per-execution signals/updates, and quota metering counts actions/bytes/concurrent executions transactionally and rejects over-quota starts with `ResourceExhausted` while recovering after window reset.
- **Dynamic configuration scoping and worker settings (D01, Q10, Q11, Q14, N08):** each key in Appendix A.1 loads with its scope and default and reloads live; overrides resolve most-specific namespace, task queue and task type precedence; constraints reject invalid scopes; worker settings get/update use partial field masks for cache size and poller behavior; release owner changes require the owner identity; principal attribution records type/name at write time on events and Direct Activity state and never exposes `auth_context` or stores it in the catalog.
- **Catalog, listing and filtering (V01, V02, V05, W14, W23, X07):** SQL-like filter grammar, ordering, keyset pagination and 1,000-row maximum page across workflow listings and compatibility `ScanWorkflows`/legacy list APIs; custom typed indexed attributes validate types and limits; upsert annotations and indexed attributes from workflow code; count by status; strongly consistent catalog updates in the same transaction as state changes; offload row count/size updates transactionally; reserved and system attribute names rejected; metadata query name and user metadata exposure follow sections 7.6, 7.11 and Appendix E.
- **Cron and start-delay interaction (W17, W21, S01):** cron-on-start creates sequential runs with same workflow ID, applies backoff on close, rejects combination with start delay, records retries and guards overlap; start delay holds only the initial run and signal-or-start/update-or-start bypasses remaining delay while a plain signal is recorded without interrupting it.
- **Retry and timeout defaults (A01, A02, A05, A08, A10, T30, D01):** activity retry policy computes next interval with coefficient, maximum interval, max attempts and non-retryable error types; schedule-to-start, start-to-close, schedule-to-close and heartbeat defaults and validation match Appendix B; heartbeat details resume; cancellation through heartbeat honors try-cancel, wait-cancel and abandon; pause/unpause counts toward schedule-to-close; option updates change timeouts, retry policy and task queue immediately or at next attempt; worker graceful shutdown stops dispatch and redelivers quickly.
- **History, rollover and limit enforcement (W09, L02, Q16, W27):** rollover finishes the current run and starts a new run with the same ID and fresh history while preserving run chain; history size and event count warning/error thresholds terminate at error; payload size warning/error and 4 MiB request cap; pending activity, child, outgoing signal and cancel-request limits; execution signal and update limits; completion pagination memory limits and attempt-dependent overflow behavior prove no history divergence.
- **Indexed-attribute definitions and limits (V02, W14, A11, Appendix E):** each supported type (Keyword, Text, Int, Double, Bool, Datetime, KeywordList) round-trips, reserved and system names cannot be registered or filtered, per-namespace limits and query operator matrix enforce allowed comparisons and reject unsupported queries, and invalid attribute values fail the workflow task or update deterministically.
- **Payload and failure handling (T08, T10, D02, A13, A03, Q17):** payload converters, codecs, encryption at rest and codec endpoints round-trip workflow inputs/results and external-storage references; offload thresholds default to 256 KiB and map failures to `OffloadFailure`/`ExternalStorageError`; expected activity errors are excluded from error metrics and error logs while still recorded in history; failure causes and typed API errors match Appendices D and D.6; bridge serialization contexts preserve encoding; reference wire compatibility smoke tests pass for supported SDKs and feature flags gate experimental surfaces.
- **Authorization hooks and security boundaries (N02, N03, N04, N06, T21, T32):** role and namespace-scoped authorization enforces read/write/worker/admin permissions and system role distinctions, JWT/OIDC and mTLS authentication work for client and inter-service connections, pluggable authorizer and claim-mapper interfaces receive documented claims, principal attribution and bridge caller allowlists enforce default-deny, admin/destructive endpoints require authorization and explicit confirmation, and UI write-disable controls prevent write calls while allowing reads.
14. **Fuzzing:** a nightly timed fuzz job (5–10 minutes per target, corpora committed under `testdata/fuzz`) for the catalog filter parser, the cron/calendar parser, history import/export decoding, TOML/YAML config loading, the declarative expression evaluator and the payload codecs. Plain `go test` runs only seed corpora; discovery of a failing input promotes it to a regression seed. Rapid property-test check budgets are fixed per target in section 18.
- **Web UI and CLI behaviour (T01, T02, T26, T27, T37):** browser tests cover login, workflow start and live event stream, signal/update/query, reset, approvals, release pages, Direct Activity pages, bridge pages, archival and namespace replication status, alert rules and virtual time; CLI command groups mirror API behaviors including `chronos admin db` destructive confirmation/`--yes`, schema setup/update/create/drop and query/options output modes; legacy command aliases remain hidden and mapped only through compatibility.
## 16. Benchmarks (portfolio centerpiece)

`chronos bench` (a CLI subcommand only — there is no HTTP load-generator endpoint) produces `docs/BENCHMARKS.md` with machine specs, Postgres version and settings, and the commit hash. Scenarios: (a) workflow start throughput, (b) end-to-end throughput of a workflow with 5 sequential no-op activities, (c) fan-out of 1,000 parallel activities, (d) timer-heavy load (100,000 workflows each sleeping 1 to 60 seconds) with timer lag, (e) signal throughput, (f) replay cost versus history length (100, 1,000, 10,000 events) with and without affinity routing, (g) jobs fast path throughput versus workflows, (h) fairness under a noisy tenant. Include a tuning section: indexes, `fillfactor` and autovacuum settings for hot tables, pool sizing, batch sizes, and what the bottleneck was in each scenario. Never include numbers you did not measure. Compare against other systems only if you can run them yourself fairly. Protocol: a fresh schema per scenario; fixed repetitions per scenario recorded with the scenario; report p50/p99 latency (not only means) and, for `testing.B` micro-benchmarks of hot paths (filter parser, replay, retry/backoff math), `-benchmem` allocations compared with `benchstat`; a nightly job runs the suite so regressions appear as diffs, and the absolute section 14 targets are reported next to any relative claim (e.g. jobs-fast-path speedup).

---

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
├── PRD.md                        # generated verbatim mirror of docs/prd/*.md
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
│   ├── clock/                    # injectable time source for deterministic engine and tests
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
│   ├── sync-prd.sh               # regenerates PRD.md from docs/prd/*.md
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
- **Domain packages (`internal/engine` and feature packages such as `catalog`, `rules`, `virtual`, `releases`, `bridge`, `alerts`, `offload`, `provision`, `registry`, `sessions`, `completion`, `heartbeat`, `control`, `restore`, `queue`, `principal`, `jobs`, `groups`, `approvals`, `declarative`, `archival`, `quotas`)** contain deterministic business rules and state-machine logic. They use `clock` and injected ID/clock/queue ports, accept `context.Context` first, and remain testable without HTTP, a database or a running server. Every state change is applied by one transaction function with expected `db_version`; the decision logic lives in the engine, while SQL execution lives in the persistence adapter.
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
- Make time and identity deterministic at the edges: inject `clock.Clock` and ID generators into engine/domain code, use UTC timestamps in persistence, and keep replay paths free of wall-clock, network and randomness dependencies.
- Generated code is isolated: protobuf output under `gen/chronos/v1/` is produced by `buf generate` from `api/` and sqlc output lives under `internal/store/postgres/queries/`; generated files are committed, marked as generated, never hand-edited and checked by CI (`make generate` produces no diff). Protobuf changes pass `buf lint` and `buf breaking` against the previous released tag.
- Tests live next to the code in `_test.go` files; package tests use the external `_test` package where they exercise public behavior, with table-driven tests and subtests. Cross-package conformance scenarios live under `test/conformance/` named by parity row ID, chaos harnesses under `test/torture/`, browser flows under `test/e2e/`, and dependency rules under `test/architecture/`. Race/fuzz/property tests run in `make test`/CI as required by section 15, and the architecture test enforces module boundaries including the nested-module rules above.
- Build, lint and generation are reproducible through `Makefile` and the Nix flake: `make generate`, `make test`, `make lint`, `make conformance`, `make torture`, `make bench`; the canonical lint configuration is `docs/design/golangci.yml` (section 18.1), validated with `golangci-lint config verify`. `scripts/check-naming.sh` and `scripts/sync-prd.sh` run in CI and before commits; `PRD.md` is always regenerated from `docs/prd/*.md` and never edited directly.
## 18. Go Engineering Standards

These rules are normative for all Go code (server, SDK, controller, examples, sketches). They change no product behavior; where a rule touches behavior-adjacent ground (timeouts, pool sizes) the numbers remain the existing config/Appendix A values. Full compilable patterns are in section 18a (`20a-go-reference-patterns.md`); the compiled proof is `docs/design/sketches/`. Lint enforcement is `docs/design/golangci.yml` (section 18.1).

### 18.1 Packages, modules and naming

- **Layout** (section 17): commands thin under `cmd/`, private code under `internal/`, public code only in the SDK modules. No `pkg/`, and no dumping-ground packages named `utils`, `common`, `helpers`, `types`, `models`, `interfaces` or `base` (CodeReview). One composition root (`internal/app`); feature packages named by responsibility, not by layer. Every package has a `doc.go` package comment; every exported identifier has a doc comment that is a full sentence starting with the identifier name (CodeReview).
- **Package names:** short, lowercase, singular, no underscores, no stutter (`package.Type` reads well: `engine.Engine` ok, `engine.EngineService` not). Rename on import only to avoid a collision, preferring to rename the local package.
- **Initialisms** are always all-upper or all-lower, never mixed: `ID`, `URL`, `HTTP`, `HTTPS`, `SQL`, `JSON`, `XML`, `API`, `SDK`, `RPC`, `TLS`, `UUID` (CodeReview). So `SDKName`, `userID`, `CompleteActivityByID`, `ReplayWorkflowHistoryFromJSONFile`. Generated protobuf code is exempt; the SDK mapping `ById`→`ByID`, `ApiKey`→`APIKey` is stated in section 9.7. Simple accessors have no `Get` prefix (`Info(ctx)`, `ID()`, `RunID()`); RPC names keep their wire spelling (`GetWorkflowSettings` is a proto method, not a Go accessor).
- **Receivers:** one or two letters, consistent per type (`c` Client, `w` Worker, `f` Future); never `self`/`this`/`me`. Pointer receivers for types with mutexes or mutation, consistently for all methods (CodeReview).
- **Errors:** sentinels are `ErrX`; error types are `XError` or a noun type implementing `error` (`ApplicationError`, `QueryError`). Error strings are lowercase, no trailing punctuation.
- **Generated code** under `gen/` and sqlc output is committed, header-marked, never hand-edited; CI fails on any `make generate` diff.

### 18.2 Interfaces and construction

- **Interfaces are defined by the consumer**, in the consumer's package, only when a second implementation, a boundary, or a test seam needs one (CodeReview). Accept interfaces, return concrete types. No giant `Store` interface: each consumer declares the narrow port it calls (e.g. engine's `ExecutionStore`, dispatcher's `TaskSource`); `internal/store` holds no shared ports package. The engine core is pure: deterministic functions on values, no I/O, no `time.Now`, no goroutines; I/O lives at the edges (gateway, store adapter, backgrounds).
- **Constructors:** `New(deps, opts)` with required dependencies as parameters and an `Options` struct for optional configuration (canonical example in 18a). Constructors that validate return `(T, error)`; the only panicking public API is the documented `MustX` family. Zero values are useful where reasonable; no package-level mutable state, no `init()` side effects, no global loggers/clients, no DI framework — hand wiring in `internal/app`. Functional options (`type Option func(*options)`) are used only where options are composable overlays on a constructor with no required arguments (only `local.Start` in the SDK).
- **Generics** only at the SDK boundary where they remove real duplication (typed facades over the dynamic core, section 9.7); never in engine/store internals. Public APIs avoid `any`/`interface{}` except the documented dynamic registry core.

### 18.3 Context

- `context.Context` is the first parameter of every blocking or fallible exported function, is propagated to every blocking call, and is **never stored in a struct** (CodeReview, ContextPkg). The one distinction: workflow-internal code takes `workflow.Context`, which is not a `context.Context` (section 9.7).
- Deadlines are set at boundaries (RPC handlers, store calls, outbound HTTP); `context.WithoutCancel` is for bounded cleanup only (e.g. releasing a lease during shutdown), never for new work. Long polls and SSE streams select on `ctx.Done()`. Cancellation causes use `context.WithCancelCause`/`context.Cause`; sentinel causes (`activity.ErrPaused`) are wrapped, never string-matched.

### 18.4 Errors

- Wrap with context and `%w` (`fmt.Errorf("claim task: %w", err)`); never log-and-return the same error; never discard errors with `_`. Classify with `errors.Is`/`errors.As`, never string matching. Sentinel vs typed: sentinels (`ErrStaleTaskToken`) when callers branch on identity; typed structs (`*QueryError`) when they need fields. Multi-error joins use `errors.Join` (shutdown paths). Public errors map to wire codes/details only at the gateway (section 9.7 table); internal errors never leak payloads or secrets. Retryable vs permanent is decided at the boundary that owns the retry (store helper, dispatcher, SDK client) and encoded once. Panics are for programmer errors in `main`/tests and recovered workflow code only — the `MustX` exception aside, public APIs return errors (CodeReview).

### 18.5 Concurrency and lifecycle

- Every goroutine has an owner (`errgroup` or an explicit lifecycle type with `Close`/`Stop`), a stop condition and an error path (canonical example in 18a). Channels: owner/sender closes, direction is typed in signatures, buffer sizes are justified at the declaration. Concurrency is bounded everywhere: worker pools, semaphore acquired **before** spawning, `errgroup.SetLimit`; backpressure instead of unbounded queues; parallel results are collected by index, never by completion order (determinism). Shared state prefers confinement/message passing; mutexes guard small critical sections with the invariant documented at the type; atomics only for counters/flags/snapshots. Lock ordering is canonical (section 4.2). Timers use `time.Timer`/`AfterFunc` with `Stop` on every exit path — no leaked tickers. The deterministic workflow scheduler contract is section 18a.4 (single dispatcher goroutine, per-coroutine resume channels).
- Shutdown order (section 4.2): stop accepting → drain (existing 30s bound) → close pools/listeners. `-race` and `goleak` are CI gates (section 15).

### 18.6 Time

- One standard: the injected `clock.Clock` (`Now() time.Time; NewTimer(d) Timer`) is the time source for engine, dispatcher, backgrounds and store lease logic (18a). `testing/synctest` is restricted to pure in-process unit tests with no DB/network/`t.Parallel`. No `time.Sleep` in tests; no `time.Now` in engine/domain packages (enforced by `forbidigo` in 18.1). Lease/timer comparisons in SQL use database time (section 6). Workflow `Now(ctx)` is deterministic replay time, never wall-clock.

### 18.7 Database access

- Native pgx only, no ORM; sqlc for static queries, hand-written transaction functions in `internal/store/postgres`. Parameterized queries only. Every query carries a context with a timeout.
- **Transaction helper contract** (`RunInTx`, canonical form in 18a): runs `fn` at Read Committed; retries only SQLSTATE `40001` (serialization) and `40P01` (deadlock) — plus `55P03` when a `lock_timeout` is set — with a bounded attempt count and context-aware exponential backoff with jitter; `fn` is **transaction-pure**: it may write only through the supplied `pgx.Tx` and must not perform external effects (NOTIFY is in-transaction SQL, which is safe; handoffs, metrics and RPCs happen once, after commit). Composite work reuses the one `pgx.Tx` — never acquire a second pooled connection inside a transaction. `LIMIT`/batch claims use `pgx.Batch`; bulk loads use `COPY`.
- **Pool:** `pgxpool` sized from config with a documented per-replica budget against PostgreSQL `max_connections` (replicas × pool ≤ budget, recorded in `docs/DECISIONS.md` when changed); acquire timeouts set; connection lifetime/idle limits set. One dedicated non-pooled connection per `LISTEN` subscriber and per session-advisory-lock holder. Advisory locks: session-level only on those dedicated connections, `pg_try_advisory_lock`, fail-closed on loss; correctness for task/timer/outbox claims comes from `FOR UPDATE SKIP LOCKED` inside the claim transaction (G-001). Migrations run under a session advisory lock on a dedicated connection; zero-downtime rules (additive-first, `lock_timeout` on DDL) live with the migration files.

### 18.8 HTTP, RPC and API

- Every `http.Server` timeout field is set explicitly from config and validated at startup (`ReadHeaderTimeout`, `IdleTimeout` non-zero; `WriteTimeout` unset for long-poll/SSE, whose handlers own deadlines via request context); bodies capped by Appendix A limits; middleware order auth → rate limit → logging/tracing → handler; panic recovery at the gateway boundary; request IDs and trace context propagated to every outbound call. Protobuf: `buf lint` standard categories, opaque cursor pagination, `request_id` idempotency on mutations, reserved field numbers forever, `buf breaking` against the last release tag in CI (section 8).

### 18.9 Configuration, logging, observability

- **Config:** one struct tree (`internal/config`) with defaults applied in one `Validate()`-able constructor; precedence flag > env > file (sections 9.4/12); no global config access — the tree is passed to constructors. Secrets come from env/file only, never logged, never in `cmdline` examples; API keys are generated with `crypto/rand` (≥256-bit), stored SHA-256-hashed (safe only because input entropy is high — stated at the hashing site), compared in constant time.
- **Logging:** `log/slog` with an injected `*slog.Logger` (nil → `slog.Default()` at the composition root only); structured keys from the fixed vocabulary (`namespace`, `workflow_id`, `run_id`, `task_queue`, `event_id`, plus component keys in `internal/telemetry`); levels per section 11; payloads, credentials and raw secrets are never logged.
- **Metrics/traces:** names/labels per Appendix I with bounded cardinality (no workflow/run IDs as labels); instrumentation at boundaries via middleware/interceptors, not scattered through engine logic. `pprof` per section 13 (loopback, admin-authenticated, off by default).

### 18.10 Performance and resources

- Hot paths (claim, poll, completion apply, replay, filter parse) carry benchmarks with `-benchmem` per section 16; allocation discipline (no reflection or `fmt` in hot loops, preallocation where sizes are known) is enforced by benchmark evidence, not taste. Caches (workflow cache, completion buffers) are memory-bounded with eviction and counted in process limits. `debug.SetMemoryLimit` from the container limit and container-aware `GOMAXPROCS` are set in `internal/app` (section 14). PGO is evaluated from captured profiles at release time, never guessed.

### 18.11 Testing

Table-driven tests with subtests, `t.Parallel()` where the section 15 rules allow, `t.Helper()` in helpers, `t.Cleanup`, `t.Context(t)` in Go 1.27 tests, golden files in `testdata/`, external `_test` packages for public behavior. Fuzz targets and property tests per section 15 item 14; deterministic time via injected `clock.Clock` (fake in tests) with `synctest` only where section 18.6 allows. Testcontainers: one container per package, one schema per test, `CHRONOS_TEST_DATABASE_URL` shortcut (section 15). `make test` = `-race -count=1` unit tests; `goleak` in `TestMain` with the pgx/http ignore list; coverage gate per section 15 item 11. Public SDK packages ship runnable `Example` functions compiled in CI.

### 18.12 Build, release, security

- Modules: never hand-edit `go.mod`/`go.sum`/`go.work` — `go get`, `go get -tool`, `go work use|sync|edit`, `go mod tidy` (sections 2/17). CI builds every module standalone with `GOWORK=off`. `CGO_ENABLED=0`, `-trimpath`, version from `runtime/debug.ReadBuildInfo`, reproducible GoReleaser builds with SBOM; `govulncheck` + license check in CI. API-diff gate: `apidiff` per module against the last release tag (sdk tags `sdk/vX.Y.Z`); deprecations carry `// Deprecated:` for one minor release before removal (v0.x: remove only in a minor bump with changelog note).
- **Security:** `crypto/rand` for secrets, constant-time comparisons, no custom crypto; all SQL parameterized; Markdown/HTML sanitized at render; outbound HTTP through the shared SSRF-validating transport (section 14); expression/filter evaluation bounded in time, memory and steps; secrets referenced, never embedded in payloads, logs or errors.

### 18.13 Lint configuration (specification artifact)

The enforced configuration is normative text in this chapter: the implementation agent materializes it as the root `.golangci.yml` (golangci-lint v2, validated with `golangci-lint config verify`) and keeps the two in sync through `docs/DECISIONS.md`. No config file ships with this specification.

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
| `depguard` | Encodes the §17.2 dependency graph | deny rules: server → `sdk/**`; core SDK → root `internal/**` and `gen/**` (except `sdk/proxy`); any package named `utils`/`common`/`helpers`/`types` |
| `forbidigo` | Banned calls at review time | forbid `fmt.Print*` (use injected `*slog.Logger`), `time.Now`/`time.Sleep` outside `internal/clock` and tests, `panic` outside `main`/tests/`MustX` files |
| `contextcheck`, `noctx` | Context propagated, never dropped; HTTP requests carry ctx | default |
| `bodyclose`, `sqlclosecheck`, `rowserrcheck` | Response bodies and rows always closed; `rows.Err()` checked | default |
| `exhaustive` | Switches over enums are total | check `switch` and `mapliteral`; `gen/` excluded |
| `paralleltest`, `tparallel` | Tests declare parallelism correctly | per-path exclusions where §15 rules forbid it (shared containers, synctest bubbles) |
| `misspell`, `unparam`, `ineffassign`, `unused` | Spelling, dead parameters/values/code | default; sketches/tests excluded per §15 |

Per-path exclusions: `gen/**` (generated protobuf — exhaustive/style cannot be hand-fixed), `internal/compat/**` (wire spellings), migrations (SQL data), generated sqlc output. Makefile targets (`make lint` over every module with the same config) run this table verbatim.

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
        - { pattern: 'fmt\.Print.*', msg: "use the injected *slog.Logger" }
        - { pattern: '\btime\.Now\b', msg: "use the injected clock.Clock" }
        - { pattern: '\btime\.Sleep\b', msg: "use clock timers or context" }
    depguard:
      rules:
        sdk-must-not-import-server:
          deny:
            - { pkg: 'github.com/<owner>/chronos/internal/**', desc: "core SDK never imports server internals" }
formatters:
  enable: [gofumpt, goimports]
```

### 18.14 Review checklist

1. Does the change keep history/catalog/tasks/timers/outbox in one transaction with expected `db_version`?
2. Does every new goroutine have an owner, stop path, bound and error return? Channel closed by sender?
3. Context first, never stored; deadlines at boundaries; `WithoutCancel` only for bounded cleanup?
4. Errors wrapped with `%w` and classified by `Is`/`As`? No panic outside tests/`main`/`MustX`?
5. Interfaces consumer-defined and narrow; constructor returns `(T, error)` on validation failure?
6. SQL parameterized, context-timed, lock order canonical, retry only via `RunInTx`?
7. Names: initialisms, no `Get` accessors, no stutter, receivers short and consistent?
8. Tests: table-driven, `t.Helper`, deterministic clock fake, `goleak`-clean, conformance row named?
9. No payloads/secrets logged; outbound URLs through the SSRF transport; no new unbounded cache/queue?
10. `make generate` produces no diff; `go mod tidy` clean; naming check passes?

---
## 18a. Go Reference Patterns

Canonical, complete patterns for section 18. The compiled, lint-clean copies live in `docs/design/sketches/` (promote them into the real packages; change only via a `docs/DECISIONS.md` entry). Snippets here are the same shapes with bodies marked where the product implementation belongs.

### 18a.1 Options struct constructor (client/worker shape)

```go
package client

import (
	"errors"
	"fmt"
	"log/slog"
	"time"
)

// Options configures a Client. The zero value is valid; each field's
// zero semantics are documented at the field.
type Options struct {
	Namespace string
	Logger    *slog.Logger // nil means slog.Default()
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
		logger = slog.Default()
	}
	return &Client{opts: opts, logger: logger}, nil
}

// Client is a Chronos client. The receiver name is always c.
type Client struct {
	opts   Options
	logger *slog.Logger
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

// ExecutionStore is engine's narrow view of persistence. It is declared
// here (by the consumer), not by the store package. Implementations
// live in internal/store/postgres and are wired by internal/app.
type ExecutionStore interface {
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
// wait for drains inside a bounded grace context (section 14: 30s).
func RunAll(ctx context.Context, services []Service, grace time.Duration) error {
	g, ctx := errgroup.WithContext(ctx)
	for _, svc := range services {
		svc := svc // per-iteration capture (Go 1.22+ makes this automatic; keep style uniform)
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

// httpService adapts an http.Server to the Service lifecycle.
type httpService struct{ srv *http.Server }

func (s httpService) Name() string { return "gateway" }

func (s httpService) Run(ctx context.Context) error {
	errCh := make(chan error, 1) // buffered: the goroutine never blocks on send
	go func() { errCh <- s.srv.ListenAndServe() }()
	select {
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
		defer cancel()
		if err := s.srv.Shutdown(shutdownCtx); err != nil {
			return fmt.Errorf("gateway shutdown: %w", err)
		}
		return <-errCh
	case err := <-errCh:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return fmt.Errorf("gateway serve: %w", err)
	}
}
```

Rules illustrated: the spawning goroutine (errgroup) owns the child; the buffered error channel lets the server goroutine always exit; cleanup uses `WithoutCancel` + a fresh bounded timeout, never the cancelled ctx; every exit path stops the timer/server.

### 18a.5 Deterministic scheduler contract (workflow coroutines)

The SDK scheduler (`sdk/internal/scheduler`) has exactly one dispatcher goroutine. Invariants:

- Each workflow coroutine runs on its own goroutine but is **parked** on its private `resume chan struct{}` (unbuffered) whenever it is not running. Only the dispatcher ever sends on it — that send is the happens-before edge that makes the single-runnable invariant race-free (Memory Model).
- A coroutine yields by sending a `yield{kind}` message on the shared `events` channel and then receiving from its `resume` channel. SDK primitives (futures, channels, selectors, timers, `Sleep`) are the only legal blocking points; workflow code never blocks on a real channel, mutex or `time.Sleep` (enforced by `chronos check`, section 9.5).
- The dispatcher processes events in a fixed order (ready queue FIFO by spawn order; timer wakeups by (deadline, sequence)), so interleaving is deterministic for a given history.
- Panics are recovered in the coroutine wrapper and sent to the dispatcher as `panicked{v}`; the dispatcher converts them to a workflow-task failure. They never escape the goroutine.
- Task teardown (completion, failure, cancellation): the dispatcher aborts every parked coroutine — each primitive's park select includes the task `done` channel, so coroutines unwind to the wrapper, report `done`, and the scheduler joins them with a `WaitGroup` before returning. `goleak` in tests proves zero survivors.
- Cancellation is a scope close broadcast: primitives select on `scope.Done()` while parked, so a cancelled coroutine wakes, runs deferred cleanup (e.g. compensation plans), and yields `done`.

`iter.Seq` coroutines were evaluated and rejected: pull iteration cannot express push-style blocking workflow code (`future.Get()` in the middle of user code) without rewriting user workflows into generator form. Explicit state machines were rejected for the same reason (DECISIONS §12).

### 18a.6 Transaction helper contract (store)

```go
package postgres

import (
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// RunInTx runs fn in one Read Committed transaction on one pooled
// connection. fn is transaction-pure: it may write only through tx and
// must not perform external effects; side effects happen once, after
// commit, in the caller. Retries are bounded; only serialization
// failures (40001) and deadlocks (40P01) are retried.
func RunInTx(ctx context.Context, pool *pgxpool.Pool, fn func(tx pgx.Tx) error) error {
	const maxAttempts = 5
	var lastErr error
	for attempt := 0; attempt < maxAttempts; attempt++ {
		if attempt > 0 {
			if err := sleepBackoff(ctx, attempt); err != nil {
				return err
			}
		}
		err := runOnce(ctx, pool, fn)
		if err == nil {
			return nil
		}
		lastErr = err
		if !isRetryable(err) {
			return fmt.Errorf("run tx: %w", err)
		}
	}
	return fmt.Errorf("run tx after %d attempts: %w", maxAttempts, lastErr)
}

func runOnce(ctx context.Context, pool *pgxpool.Pool, fn func(tx pgx.Tx) error) error {
	tx, err := pool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadCommitted})
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	defer tx.Rollback(ctx) //nolint:errcheck // already rolling back on every path
	if err := fn(tx); err != nil {
		return fmt.Errorf("tx work: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit tx: %w", err)
	}
	return nil
}

func isRetryable(err error) bool {
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) {
		return false
	}
	return pgErr.Code == "40001" || pgErr.Code == "40P01" || pgErr.Code == "55P03"
}

// sleepBackoff waits with exponential backoff and full jitter, honoring ctx.
func sleepBackoff(ctx context.Context, attempt int) error {
	d := time.Duration(1<<attempt) * 10 * time.Millisecond
	d = time.Duration(rand.Int64N(int64(d) + 1)) //nolint:gosec // jitter only, never secrets
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return fmt.Errorf("retry backoff: %w", ctx.Err())
	case <-t.C:
		return nil
	}
}
```

### 18a.7 Clock, config, logging

```go
package clock

import "time"

// Clock is the single time standard (section 18.6). Implementations:
// realClock (production) and fakeClock (tests, section 15).
type Clock interface {
	Now() time.Time
	NewTimer(d time.Duration) Timer
}

// Timer mirrors time.Timer's surface.
type Timer interface {
	Chan() <-chan time.Time
	Stop() bool
	Reset(d time.Duration) bool
}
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
// internal/app (flags > env > file, section 12) and passed to
// constructors; nothing reads globals.
type Config struct {
	Server  ServerConfig
	Store   StoreConfig
	History HistoryConfig
}

type ServerConfig struct {
	Addr              string
	ReadHeaderTimeout time.Duration // required non-zero (section 8)
	IdleTimeout       time.Duration // required non-zero
	// WriteTimeout is deliberately unset: long-poll/SSE handlers own
	// deadlines via request context.
	ShutdownGrace time.Duration
}

type StoreConfig struct {
	DSN          string // from env/file only; never logged
	MaxConns     int32
	MinConns     int32
	AcquireTimeout time.Duration
}

type HistoryConfig struct {
	MaxPageSize int
}

func (c Config) Validate() error {
	if c.Server.Addr == "" {
		return errors.New("config: server.addr is required")
	}
	if c.Server.ReadHeaderTimeout <= 0 {
		return errors.New("config: server.readHeaderTimeout must be positive")
	}
	if c.Store.MaxConns <= 0 {
		return fmt.Errorf("config: store.maxConns must be positive, got %d", c.Store.MaxConns)
	}
	if os.Getenv("CHRONOS_DEV") == "" && c.Store.DSN == "" {
		return errors.New("config: store DSN is required (secret via env/file only)")
	}
	return nil
}
```

Logging is `slog` with an injected logger and fixed keys:

```go
logger := slog.New(slog.NewJSONHandler(os.Stderr, nil)).With(
	"component", "dispatcher",
	"namespace", namespaceID,
	"workflow_id", workflowID,
	"run_id", runID,
)
logger.InfoContext(ctx, "task claimed", "event_id", eventID, "task_queue", queue)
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

### 18a.9 Testing pattern (fake clock + goleak + table-driven)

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

Helpers call `t.Helper()` first; tests use the injected fake `clock.Clock`, never `time.Sleep`; timing-sensitive suites run without `-race` (section 15).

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

	"chronos/internal/engine"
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

Every server timeout is explicit from config and validated (section 18.8); `WriteTimeout` stays unset because long-poll/SSE handlers own deadlines via request context.

```go
package gateway

import (
	"errors"
	"net/http"

	"chronos/internal/config"
)

// NewServer builds the gateway HTTP server with validated timeouts.
func NewServer(cfg config.ServerConfig, handler http.Handler) (*http.Server, error) {
	if cfg.ReadHeaderTimeout <= 0 {
		return nil, errors.New("gateway: ReadHeaderTimeout must be positive")
	}
	if cfg.IdleTimeout <= 0 {
		return nil, errors.New("gateway: IdleTimeout must be positive")
	}
	return &http.Server{
		Addr:              cfg.Addr,
		Handler:           handler,
		ReadHeaderTimeout: cfg.ReadHeaderTimeout,
		IdleTimeout:       cfg.IdleTimeout,
		MaxHeaderBytes:    1 << 20,
	}, nil
}
```

---
## 19. Delivery and DevEx

- `docker compose up` starts Postgres, the server with demo data, and example workers. UI and API at `http://localhost:8080`.
- `make dev` runs the server with reload, the Vite dev server with proxy, and Postgres. `make generate` runs buf and sqlc. `make test`, `make conformance`, `make torture`, `make bench`, `make lint`.
- `flake.nix` provides `nix develop` with Go, buf, sqlc, golang-migrate, Node and Playwright dependencies, and `nix build` for the binary.
- **CI:** per-module jobs with `GOWORK=off` (build + test for the root module, the SDK module, every nested module, `examples` and `deploy/controller`, so no broken satellite hides behind the workspace); golangci-lint against `docs/design/golangci.yml`, eslint and `tsc --noEmit`, `buf lint` and `buf breaking`, generated-code diff check, naming check, `govulncheck`, unit and integration tests (full suite on Postgres 17 per PR; 15/16 nightly smoke), conformance suite, replay corpus, per-module `apidiff`, web UI tests, Playwright smoke, Docker build. Nightly jobs run torture, replication, timed fuzz and benchmark (`benchstat`) suites.
- **Release:** tag `v*` triggers GoReleaser for linux and darwin on amd64 and arm64, a GHCR image, a changelog and an SBOM. Tag `v0.1.0` after M12, `v0.2.0` after M13, `v1.0.0` after M14.
- **Live demo:** deploy to Fly.io or Render with managed Postgres in demo mode and a read-only API key shown on the login page. Put the URL at the top of the README.

---

## 20. Milestones and Acceptance Criteria

Complete in order. Do not start a milestone until the previous one passes its checks. Write the conformance test for each parity row before implementing it. Commit at the end of each milestone with a conventional commit message.

| Milestone | Scope | Accept when |
| --- | --- | --- |
| M0 Scaffolding and audit | Repo layout from section 17, Makefile, flake, buf and sqlc setup, compose Postgres, config, migrations runner, health endpoints, CI skeleton, naming check, the parity audit of section 3.3 committed as docs/PARITY\_AUDIT.md | `make test` and `docker compose up` work, per-module `GOWORK=off` CI green, audit committed |
| M1 Persistence core | Schema, namespaces, start workflow with ID policies, history append with CAS, mutable state, describe and history read, API key auth, system limits (W01, W02, N01, N02, L02) | Property test: mutable state equals state rebuilt from history; ID policy tests pass |
| M2 Workflow tasks and replay | Dispatcher poll and claim, workflow task lifecycle, buffered events, SDK deterministic scheduler and replay engine, hello-world workflow (W03, Q01, Q02, T05) | Hello workflow completes; changing workflow code against a recorded history raises non-determinism; 50 concurrent pollers never double-claim |
| M3 Activities | Schedule, poll, complete, fail, retry policy, four timeouts, heartbeat, async completion, cancellation (A01 to A05) | Chaos test kills workers mid-activity and every activity still completes; timeout scenarios pass |
| M4 Timers | Timer processor, sleep, workflow timeouts, workflow task timeout (W07, W13 timeouts) | 10,000 timers fire within 100ms of due time at idle and survive a server restart |
| M5 Messaging and state | Signals, signal-or-start, queries, updates with validators, recorded effects, version gates, annotations and indexed attributes (W04, W05, W06, W11, W12, W14) | Each row's conformance test passes, including a version gate migration scenario |
| M6 Composition | Child workflows, parent close policies, external signal and cancel, cancel and terminate, rollover with limits, workflow retry policy (W08, W09, W10, W13, W16) | Fan-out of 1,000 children completes; history limit guard triggers the rollover suggestion |
| M7 Catalog and operations | Catalog table and filter language, count, typed indexed attributes, reset, history export, import and replay (V01, V02, W15) | Filter parser fuzz test passes; reset produces a runnable new run; 100k-row list query meets a documented latency |
| M8 Schedules | Cron and interval schedules, pause, trigger, delete (S01) | Two replicas never double-fire; schedule survives restarts |
| M9 Web UI core | Pages 1 to 6 and 11 of section 11, SSE updates, embedded build (T01) | Playwright smoke passes; accessibility score 90 or higher |
| M10 Chronos+ core | Jobs fast path, concurrency groups, approvals, declarative workflows, visual debugging, strongly consistent catalog (X01, X02, X03, X04, X06, X07) | Fairness test passes; jobs reach at least 5x workflow throughput; declarative sample runs in the UI |
| M11 Tooling | CLI, dev mode, Go SDK test environment with time skipping, metrics and tracing (T02, T03, T04, T06) | A new user runs the quick start in under 60 seconds; the test environment skips a 30-day timer instantly |
| M12 Hardening and ship v0.1.0 | Torture test, all Tier 1 conformance rows (W01, W02, W03, W04, W05, W06, W07, W08, W09, W10, W11, W12, W13, W14, W15, W16, A01, A02, A03, A04, A05, Q01, Q02, N01, N02, L02, V01, V02, S01, T01, T02, T03, T04, T05, T06, X01, X02, X03, X04, X06, X07), generated PARITY.md, benchmarks per the section 16 protocol, docs, README with GIF, release pipeline, demo deployed | All Tier 1 rows pass; torture test passes 3 consecutive runs; `v0.1.0` tagged |
| M13a Tier 2 execution depth | W17, W18, W20, W21, W22, W23, W26, W27, W28, W29, W31, W32, W33, A06, A07, A08, A09, A10, A11, A12, A13, A14, Q03, Q04, Q05, Q07, Q08, Q10, Q11, Q12, Q13, Q15, Q16, Q17, Q18, V03, V04, V05, S02, S03, S04 | Each row's conformance test passes; affinity routing cuts replay cost in the benchmark |
| M13b Tier 2 platform and extras | N03, N06, N08, D01, D02, L01, Q14, T07, T08, T09, T16, T17, T18, T19, T20, T21, T22, T26, T27, T28, T30, T33, T34, X05, X08, X09, X11, X12, X13, X14, X15, X16, T37 | Each row's conformance test passes; linter catches all seeded violations; `v0.2.0` tagged |
| M14 Full parity (Tier 3) | W19, W24, W25, W30, Q06, Q09, N04, N05, N07, N09, T10, T11, T12, T13, T14, T15, T23, T24, T25, T29, T31, T32, T35, T36, X10: bridge and direct bridge calls with access policy, serialization context and callbacks, unified bridge operation handlers and bridge handler callbacks, namespace soft delete and restore, update completion callbacks, multi-cluster replication with failover and failback, archival, mTLS, shard ownership leases, task queue partitioning, update-or-start, links and completion callbacks, reset with move, rollover onto new builds, reference-platform wire compatibility (T10), Python, Java, .NET, PHP, Ruby and Rust SDKs (native or through T10), on-demand workers and the release controller, catalog migration (T29), alert rules (X10), a second parity audit | All Tier 3 rows pass; replication and failover tests pass; the final audit has no unmapped feature; `v1.0.0` tagged, the only release allowed to claim 100% parity |

M14 starts only after M13b is green. Re-run the parity audit (section 3.3) before starting M14 and again before tagging v1.0.0.

---

## 21. README Requirements (this is what recruiters read)

In this order: name, one-line pitch, badges (CI, coverage, release, license); live demo link and a 15-second GIF of the dashboard; **Why Chronos** in three bullets; quick start (`docker compose up`, then the 30-line order workflow and a `chronos workflow start` command); a parity summary table generated from `docs/PARITY.md` (Tier 1, 2, 3 counts and links) stating plainly what is and is not supported and the date of the last parity audit; Chronos+ features; benchmark summary linking to the full page; architecture diagram with a short explanation of event sourcing, replay, task claiming and timers; delivery guarantees and idempotency advice; design decisions and trade-offs (why Postgres, why JSONB events, why no shard ownership in Tier 1, known limits); roadmap and contributing.

---

## 22. Agent Working Rules

- Work milestone by milestone. After each, run lint, the full test suite and the conformance suite, fix failures, update `docs/PARITY.md` and `docs/DECISIONS.md`, then commit.
- Test first for parity rows: write the failing conformance scenario, then implement.
- Follow the naming policy and Go engineering standards. Run `make lint` and the naming check before every commit.
- Never fabricate benchmark numbers, test results or parity claims. `PARITY.md` is generated from test results.
- When behavior is ambiguous, consult the reference platform's public documentation, observable behavior and public MIT-licensed source code, choose the safest interpretation, record the decision in `docs/DECISIONS.md`, and keep the resulting requirement self-contained in Chronos names. Reading source and tests is permitted; copying source code, protobuf files, comments, strings, UI assets or branding into this repository is forbidden.
- Keep handlers thin. State transitions live in `internal/engine` and are testable without HTTP or a database.
- Every state change goes through one transaction function that takes the expected `db_version`. No code path updates executions, history, tasks and the catalog separately.
- Handle every error with context. Keep dependencies minimal and justify each in `DECISIONS.md`.
- If a requirement is infeasible or contradictory, choose the smallest safe interpretation, document it, and continue.
- **Definition of done (v0.1.0):** all Tier 1 rows pass in the conformance suite, the torture test passes, CI is green on Postgres 15, 16 and 17, benchmarks and docs are complete with real numbers, the README is finished, `v0.1.0` is tagged, and the demo is deployed (or its deployment config and instructions are committed if credentials are unavailable).
- **Definition of done (v1.0.0, parity complete):** every row in section 3.1 passes its conformance test, the final audit finds no unmapped feature, the torture and replication tests pass, benchmarks are refreshed, and the README states the date of the audit.

---

## 23. Beyond Parity and Exclusions

All Tier 3 parity rows ship in M14, so none is a stretch goal. Beyond parity, after v1.0.0: table partitioning for `history_events` and `queue_tasks`, an embedded-Postgres zero-dependency dev mode, and further SDKs. Out of scope: the exclusions listed in section 3.3.

---

## Appendix A. Limits and Defaults

Every value is a dynamic configuration key (D01) with this default. Warning thresholds log a warning and set a flag. Error thresholds reject the operation or fail the task.

| Limit | Default |
| --- | --- |
| Single payload size | warn at 512 KiB, error at 2 MiB (per payload; configurable) |
| Single API request message | 4 MiB hard cap |
| One engine transaction (all events and tasks written together) | 4 MiB |
| History size | warn at 10 MiB, error at 50 MiB (the execution is terminated) |
| History event count | warn at 10,240, error at 51,200 (the execution is terminated) |
| Total updates recorded in history per execution | 2,000 (terminates above) |
| Signals received per execution | 10,000 (terminates above) |
| In-flight updates per execution | 10 |
| Pending activities per workflow | 2,000 |
| Pending child workflows per workflow | 2,000 |
| Pending outgoing signals to other workflows | 2,000 |
| Pending outgoing cancel requests to other workflows | 2,000 |
| Pending bridge calls per workflow | 30 (documented default; current newer workflow-state configuration uses 2,000 as its default, so Chronos uses the documented 30 as the safer legacy-compatible default and records the source divergence in the audit/decisions) |
| Completion callbacks attached per workflow | 32 (`system.maxCallbacksPerWorkflow` default 32; allowed update kinds default `[bridge]`, `workflow.enabledCallbackKinds`) |
| Completion callbacks per Direct Activity or Direct bridge call | 2,000 max and 2 MiB total per execution (`callback.maxPerExecution` 2,000; `callback.totalMaxSizePerExecution` 2 MiB); callback URL at most 1,000 bytes; accumulated callback headers at most 8 KiB; Direct Activity callback kinds default `[bridge]` (`activity.enabledCallbackKinds`) when `activity.enableCallbacks` is true |
| Callback source context and total callback size | 1 MiB per callback (`callback.bridgeHandler.sourceContext.maxSize`); 2 MiB total per execution; callback request timeout 10 seconds; bridge handler callback kinds off by default (`bridge.enabledCallbackKinds` default empty; adding `bridgeHandler` enables worker callbacks; standalone bridge calls enabled by default by `bridge.enableStandalone`) |
| Bridge operation handler and completion callbacks (T35, T36) | handler deadline 10 seconds; at most one async backing per invocation; one signal per invocation through the bridge-aware workflow client; query-backed sync operations require reference server 1.33.0; update-backed operations require 1.32.0 and update cancellation returns `NOT_IMPLEMENTED`; handler validation errors return retryable `INTERNAL`; Direct Activity backing requires activity ID plus start-to-close or schedule-to-close timeout; callback target same namespace only with task queue/service/operation; callback notification returns empty acknowledgement; at-least-once delivery |
| Event groups (W32) | explicit group ID nonempty and stored verbatim (never codec-encoded); label decoded text at most 400 bytes default; explicit/per-command groups additive with first-ID-wins; update handler implicit `inbound-update:<updateID>` group replaces ambient explicit scope; no limit on event type or dedicated capability field |
| Links | at most 10 links per API request; 4,000 bytes per link; at most 2,000 links and 2 MiB total per Direct Activity or Direct bridge call |
| Activity rules (W28) | 10 rules per namespace by default (`rule.maxActivityRulesPerNamespace`; reference default 10); feature flag default false |
| Virtual time (W29) | workflow and schedule feature flags both default false; default max skips per session 200; maximum accumulated skipped duration 10 years (3,650 days); fast-forward duration must be positive and below the accumulated cap; schedule enabling requires a bounded fast-forward |
| Worker settings (Q14) | feature flag default true; workflow cache size and simple (`max_pollers`) or autoscaling (`min_pollers` >= 1, `max_pollers` >= min, `initial_pollers` between min and max) poller behavior |
| Namespace soft delete and restore (N09) | soft-delete flag `frontend.enableNamespaceSoftDelete` default false; restore convergence wait 5s (`frontend.namespaceRestoreConvergenceWait`), convergence poll 200ms; restore job page size 1,000; refresh rate 100 requests/second (`worker.namespaceRestoreRefreshRPS`); refresh concurrency 20 (`worker.namespaceRestoreRefreshConcurrency`); activity heartbeat timeout 1 minute with heartbeat checkpoint every 15 seconds and after each page; refresh activity retry initial 10s, coefficient 1.7, max 5m; per-cluster refresh retry 1s doubling to max 1m; one restore record per namespace |
| Session workers (Q15) | single-session flag `frontend.enableSingleSessionWorkers` default false; multi-session flag `frontend.enableMultiSessionWorkers` default false; single-session loaded queues cluster-wide limit 1,000 per namespace (`matching.maxLoadedSingleSessionQueuesGlobal`, divided by node count rounded down per node, non-positive disables); dead multi-session queue drain max 100 requests/second (`matching.sessionWorkerQueueDrainMaxRatePerSecond`); exclusive single-session binding is never replaced and is cleared only for reported bound-worker loss; bound workflows' affinity schedule-to-start timeout equals the workflow run timeout; a failed drain is not retried |
| Completion pagination (Q16) | flag `history.enableWorkflowTaskCompletionPagination` default false; 0-indexed pages, max 1,024 pages; intermediate page requires at least one command; per-workflow buffer 40 MiB (`history.workflowTaskCompletionBufferSizeLimit`, 0 disables per-workflow limit), process total 1 GiB (`history.workflowTaskCompletionBufferTotalSizeLimit`, 0 disables), namespace share 0.5 (`history.workflowTaskCompletionBufferNamespaceRatio`), new-pagination admission ratio 0.75 (`history.workflowTaskCompletionBufferNewPaginationRatio`, values outside `(0,1]` treated as 1); non-paginated request cap 4 MiB; per-workflow overflow clears buffer, fails task with `RequestTooLarge` and terminates only on attempt 1 (later attempts return `InvalidArgument` and time out); SDK page cap 3.5 MiB, at most 3 concurrent intermediate pages, buffer-lost retry 100ms doubling capped 5s |
| Speculative workflow tasks (W31) | in-memory schedule-to-start timeout 5s on normal/session queues and affinity queue schedule-to-start timeout on affinity queues; in-memory start-to-close timeout = workflow task timeout (default 10s, extended on retry attempts by workflow task retry backoff); discard allowed only for no commands/force-new/heartbeat and only update rejections; without capability discard only when no interleaved events beyond last completed started event + 2; with capability commit when extra interleaved events exceed `history.discardSpeculativeWorkflowTaskMaximumEventsCount` default 10; `history.sendTransientOrSpeculativeWorkflowTaskEvents` default true |
| Early workflow task heartbeat (Q17) | experimental best-effort notification; rollout `history.workflowHeartbeatNotificationRolloutPercent` default 0 (stable hash of namespace and workflow ID; 0 none, 100 all); dispatch timeout `history.workflowHeartbeatNotificationDispatchTimeout` default 600ms; at most one attempt for the first eligible buffered input or first admitted update per started workflow task; requires worker capability and control queue |
| Update completion callbacks (W30) | flag `history.enableUpdateCallbacks` default false; namespace capability true only when callback subsystem enabled and flag true; allowed workflow callback kinds default `[bridge]` (`workflow.enabledCallbackKinds`); callbacks require non-empty request ID and are aggregated across pending/in-flight updates; 32 callbacks per workflow and 2 MiB total; callback URL at most 1,000 bytes; callback headers at most 8 KiB total; existing callbacks still fire when flag disabled |
| Poller scaling and poller groups (Q18) | `poller_autoscaling` capability always true; automatic enrollment flag `frontend.pollerAutoscalingAutoEnroll` default false; auto-enrolled default autoscaling initial 5, min 1, max 100; scale-down wait `matching.pollerScalingWaitTime` default 5s for tasks not from the database backlog (check precedes rate limit); scale-up decision rate limit `matching.pollerScalingDecisionsPerSecond` default 10 per second per poller per physical queue manager; scale-up delay threshold `matching.pollerScalingMinimumBacklog` default 200ms; add/dispatch ratio `matching.pollerScalingTaskAddToDispatchRatio` default 1.05; decision metrics enabled true; v2 scaling signals enabled true; poller groups weighted snapshots with version monotonic check and at least one pending poll per advertised group (even weight 0) |
| Worker control channel | dedicated per-worker control queue (`chronos-system/worker-control/<namespace>/<groupingKey>`), poll kind `worker_control`; activity-cancel command flag `system.enableCancelActivityWorkerCommand` default true; ordinary command dispatch timeout `system.workerCommandsDispatchTimeout` default 5s (with debug multiplier); transport retry attempts 30; early heartbeat direct dispatch timeout `history.workflowHeartbeatNotificationDispatchTimeout` default 600ms; Matching uses `matching.latencySensitiveMinDispatchTimeout` default 100ms for worker-command queues |
| Activity binding changes (Q10) | heartbeat `activity_info` carries cumulative `ADD`/`REMOVE` task-token operations since last acknowledged version; only when capability `automatic_activity_rescheduling` is true and only on `RecordWorkerHeartbeat`; lease expiry while bound may fail the attempt without waiting for activity timeout; `worker.durableHeartbeatsEnabled` default false, minimum heartbeat timeout 2 minutes, group retention 24h |
| Standalone activity feature flags | `activity.enableStandalone` true; `activity.startDelayEnabled` true; `activity.enableEagerStart` true; `activity.enableCallbacks` false; `activity.enabledCallbackKinds` default `[bridge]` (reference kind mapping in the audit); `engine.standaloneActivityOperatorCommandsEnabled` default false; batch operations for standalone activities and standalone bridge calls default false |
| Host sessions (A14) | `CreationTimeout` and `ExecutionTimeout` required (no default); `HeartbeatTimeout` default 20 seconds; heartbeat interval capped at 10 seconds; `MaxConcurrentSessionExecutionSize` default 1,000 |
| Identifier length (workflow ID, workflow type, activity ID and type, timer ID, signal, query and update names and IDs, task queue name, indexed attribute names, namespace, failure reason, identity, request ID) | 1,000 characters (`limit.maxIDLength`); a deployment may lower it (the reference development sample sets 255) |
| Failure reason and identity strings | bounded by the identifier limit (1,000 characters) |
| Indexed attribute value size | 2 KiB, with at most 255 characters for a string value |
| Total indexed attribute size per execution | 40 KiB |
| Custom indexed attributes per namespace (per type) | Bool 3, Datetime 3, Double 3, Int 3, Keyword 10, KeywordList 3, Text 3 (configurable, raise them freely on Postgres) |
| Namespace retention after close | default 72 hours; minimum 1 hour for a local namespace and 24 hours for a global namespace; 0 is rejected |
| Catalog page size | capped at 1,000 per page |
| Long-poll duration | 60 seconds |
| Workflow task timeout | default 10 seconds, maximum 120 seconds |
| Workflow task retry backoff cap | 10 minutes |
| Affinity schedule-to-start timeout | 5 seconds |
| Heartbeat throttle (SDK) | 80% of the heartbeat timeout; inline activity workflow-task heartbeat at about 80% of the 10-second workflow task timeout |
| Task queue partitions | 4 read and 4 write partitions per task queue by default |
| Task queue poller expiry | removed after 5 minutes without a poll; last access over 1 minute may indicate a worker at capacity or shutting down |
| Service request-rate limits (RPS, per host) | gateway total `frontend.rps` 2,400 requests/second; gateway per-namespace `frontend.namespaceRPS` 2,400; concurrent long-running requests (long polls and queries) `frontend.namespaceCount` 1,200 per namespace per host per API method (0 fails all long-running requests); `frontend.globalNamespaceRPS` default 0 means unset, and when set applies per namespace across all hosts and overrides the per-host namespace RPS; internal gateway `internal-frontend.globalNamespaceRPS` default 0 (unset); history service `history.rps` 3,000; dispatcher `matching.rps` 1,200 |
| Persistence QPS limits (per host) | gateway `frontend.persistenceMaxQPS` 2,000; history `history.persistenceMaxQPS` 9,000; dispatcher `matching.persistenceMaxQPS` 3,000; background worker `worker.persistenceMaxQPS` 500; catalog/listing store read 9,000 and write 9,000. A per-namespace override of `0` uses the host limit |
| Dynamic configuration refresh | poll interval default 10 seconds, configured minimum 5 seconds |
| Batch operation concurrency | 1 batch job at a time per namespace by default in self-hosted mode |
| Release builds per release | 100; when creating the 101st, garbage-collect the oldest drained build with no pollers in the last 5 minutes, otherwise fail with `ReleaseLimits` |
| On-demand worker controller instances | 100 per namespace by default (`workercontroller.maxInstances`, constrainable per namespace); on-demand scaling is disabled by default and enabled by dynamic config |
| Payload offload threshold (D02) | 256 KiB default; a serialized payload at or above the threshold is offloaded (0 is interpreted as the 256 KiB default; a threshold of 1 offloads every payload); maximum payload size 50 MiB |
| External payload catalog attributes (D02) | `ExternalPayloadCount` (Int) and `ExternalPayloadSizeBytes` (Int) are maintained on the catalog execution in the same transaction as offload reference changes; both are 0 when no payload is externalized |
| Release controller resources (T15) | release name and build ID at most 63 characters; worker-group name at most 24 characters (`default` reserved); generated Kubernetes Deployment names at most 47 characters (hash-shortened); rollback detection window defaults to 1h (`0s` disables, `Manual` suppresses); sunset scale-down delay defaults to 1h and delete delay to 24h after drained |
| Priority key (Q07) | 1 to 5, default 3, lower runs first |
| Fairness key and weight (Q08) | key up to 64 bytes, weight 0.001 to 1000, default 1; fairness-key weight overrides up to 1,000 per task queue (Q12) |
| Live streams (W26) | batch interval 2s, publisher dedupe TTL 15 minutes, publish retry window 10 minutes (must be below the TTL), poll response cap about 1 MiB, poll cooldown 100ms, one stream per workflow |
| Schedule catch-up window (S03) | default 1 year, minimum 10 seconds, measured from the jitter-adjusted action time |
| Schedule description lists | next 10 action times, last 10 actions; jitter random 0 to max bounded by the next action |
| Bridge call limits (T13, T14) | single request timeout 10 seconds; minimum remaining request timeout 1.5 seconds; minimum remaining dispatch timeout 1 second; 30 concurrent pending operations per workflow (documented default; newer source default 2,000 noted above); service and operation names at most 1,000 bytes; operation token at most 4,096 bytes; total headers at most 8,192 bytes; request headers `request-timeout` and server-disallowed headers rejected; retry initial 1 second, max 1 hour, no expiration; synchronous handler deadline 10s; schedule-to-close maximum default 0 = unlimited (Chronos configurable; managed reference caps it at 60 days); schedule-to-start and start-to-close default none (zero); handler callback deadline 10s; callback retries unlimited until success, non-retryable error or retention; callback source context 1 MiB per callback and 2 MiB total per execution; circuit breaker opens after 5 consecutive retryable errors, stays open 60s, allows 1 probe |
| Worker registry (Q10) | heartbeat interval default 60 seconds (client option 1s–60s inclusive or negative to disable); entry TTL 5 minutes, eviction scan 1 minute, minimum eviction age 1 minute, maximum 1,000,000 entries across namespaces; durable heartbeat flags off by default with minimum heartbeat timeout 2 minutes and group retention 24 hours |
| Schedule idle auto-deletion (S01/S04) | default idle wait 7 days (`scheduler.idleTime`); deadline anchored to last event time; paused schedules and pending backfills hold it open; create, update, trigger or action restarts the wait |
| Workflow pause flag (W20) | default false |
| Fairness flag (Q08) | default false |
| Release build limit (Q05) | default 100 (`matching.maxVersionsInDeployment`) |
| User metadata (W23) | static summary at most 200 bytes (single line); static details at most 20,000 bytes (multi-line); activity and timer summary at most 200 bytes |

---

<!-- BEGIN GENERATED A.1 DYNAMIC CONFIG -->
### A.1 Dynamic configuration reference (D01)

Every key is a Chronos dynamic configuration key with its scope and default. Keys may be overridden by file or `dynamic_config` table entries, constrained by `namespace`, `taskQueueName` and `taskType` (`workflow` or `activity`) with most-specific constraint winning. A deployment that lowers an error threshold rejects operations or fails tasks with the corresponding cause in Appendix D; warning thresholds log and set a flag. The one reference key excluded for using a non-PostgreSQL listing backend is recorded in `docs/parity/dynamic-config.csv` with its exclusion reason.

| Key | Scope | Default |
| --- | --- | --- |
| `admin.enableDescribeMutableStateRateLimit` | global | `false; classification=user-facing` |
| `admin.enableListHistoryTasks` | global | `true; classification=user-facing` |
| `admin.matchingNamespaceTaskqueueToPartitionDispatchRate` | task queue | `1000; classification=user-facing` |
| `admin.matchingNamespaceToPartitionDispatchRate` | namespace | `10000; classification=user-facing` |
| `chasm.maxLinksPerComponent` | namespace | `2000; classification=user-facing` |
| `dynamicconfig.subscriptionPollInterval` | global | `1m; classification=internal` |
| `frontend.ListWorkersEnabled` | namespace | `true; classification=user-facing` |
| `frontend.MaxConcurrentAdminBatchOperation` | global | `10; classification=user-facing` |
| `frontend.MaxConcurrentAdminBatchOperationPerNamespace` | namespace | `1; classification=user-facing` |
| `frontend.MaxConcurrentBatchOperationPerNamespace` | namespace | `1; classification=user-facing` |
| `frontend.MaxExecutionCountBatchOperationPerNamespace` | namespace | `1000; classification=user-facing` |
| `frontend.WorkerCommandsEnabled` | namespace | `false; classification=user-facing` |
| `frontend.WorkerHeartbeatsEnabled` | namespace | `true; classification=user-facing` |
| `frontend.WorkflowPauseEnabled` | namespace | `false; classification=user-facing` |
| `frontend.allowDeleteNamespaceIfBridgeEndpointTarget` | global | `false; classification=user-facing` |
| `frontend.allowedExperiments` | namespace | `empty list; classification=operational-tuning` |
| `frontend.blockOldVersioningPollers` | namespace | `false; classification=user-facing` |
| `frontend.bridgeForwardRequestUseEndpointDispatch` | global | `false; classification=user-facing` |
| `frontend.bridgeRequestHeadersBlacklist` | global | `ConvertWildcardStringListToRegexp; classification=user-facing` |
| `frontend.callbackHeaderMaxLength` | namespace | `8*1024; classification=user-facing` |
| `frontend.callbackURLMaxLength` | namespace | `1000; classification=user-facing` |
| `frontend.catalogArchivalQueryMaxPageSize` | global | `10000; classification=user-facing` |
| `frontend.catalogMaxPageSize` | namespace | `1000; classification=user-facing` |
| `frontend.contextMetadataSetTrailer` | global | `false; classification=operational-tuning` |
| `frontend.deleteNamespaceConcurrentDeleteExecutionsActivities` | global | `4; classification=user-facing` |
| `frontend.deleteNamespaceDeleteActivityRPS` | global | `100; classification=user-facing` |
| `frontend.deleteNamespaceDeletePageSize` | global | `1000; classification=user-facing` |
| `frontend.deleteNamespaceNamespaceDeleteDelay` | global | `0*1h; classification=user-facing` |
| `frontend.deleteNamespacePagesPerExecution` | global | `256; classification=user-facing` |
| `frontend.deleteNamespaceUseChasmDeleteExecution` | global | `false; classification=user-facing` |
| `frontend.disableListCatalogByFilter` | namespace | `false; classification=user-facing` |
| `frontend.disabledScheduleValidations` | namespace | `empty list; classification=user-facing` |
| `frontend.enableBatchOperationsForStandaloneActivities` | namespace | `false; classification=user-facing` |
| `frontend.enableBatcher` | namespace | `true; classification=user-facing` |
| `frontend.enableCancelWorkerPollsOnShutdown` | namespace | `true; classification=user-facing` |
| `frontend.enableMatchingFanOutForPollCancellation` | namespace | `true; classification=user-facing` |
| `frontend.enablePrincipalHeader` | namespace | `true; classification=user-facing` |
| `frontend.enablePrincipalPropagation` | namespace | `false; classification=user-facing` |
| `frontend.enableSchedules` | namespace | `true; classification=user-facing` |
| `frontend.enableServerVersionCheck` | global | `os.Getenv("Chronos_VERSION_CHECK_DISABLED") == ""; classification=user-facing` |
| `frontend.enableTokenNamespaceEnforcement` | global | `true; classification=user-facing` |
| `frontend.enableUpdateWorkflowExecution` | namespace | `true; classification=user-facing` |
| `frontend.enableUpdateWorkflowExecutionAsyncAccepted` | namespace | `true; classification=user-facing` |
| `frontend.exposeAuthorizerErrors` | global | `false; classification=operational-tuning` |
| `frontend.globalInternalPerNSNamespaceCount` | namespace | `0; classification=internal` |
| `frontend.globalNamespaceCount` | namespace | `0; classification=user-facing` |
| `frontend.globalNamespaceRPS` | namespace | `0; classification=user-facing` |
| `frontend.globalNamespaceRPS.catalog` | namespace | `0; classification=user-facing` |
| `frontend.globalNamespaceRPS.namespaceReplicationInducingAPIs` | namespace | `10; classification=user-facing` |
| `frontend.globalNamespaceWorkerDeploymentReadBurstRatio` | namespace | `10; classification=user-facing` |
| `frontend.globalNamespaceWorkerDeploymentReadRPS` | namespace | `50; classification=user-facing` |
| `frontend.globalRPS` | global | `0; classification=user-facing` |
| `frontend.historyHostErrorPercentage` | global | `0.5; classification=user-facing` |
| `frontend.historyMaxPageSize` | namespace | `primitives.GetHistoryMaxPageSize; classification=user-facing` |
| `frontend.httpAllowedHosts` | global | `ConvertWildcardStringListToRegexp; classification=operational-tuning` |
| `frontend.indexed_attributesNumberOfKeysLimit` | namespace | `100; classification=user-facing` |
| `frontend.indexed_attributesSizeOfValueLimit` | namespace | `2*1024; classification=user-facing` |
| `frontend.indexed_attributesTotalSizeLimit` | namespace | `40*1024; classification=user-facing` |
| `frontend.internalPerNSNamespaceCount` | namespace | `1200; classification=internal` |
| `frontend.keepAliveMaxConnectionAge` | global | `5*1m; classification=user-facing` |
| `frontend.keepAliveMaxConnectionAgeGrace` | global | `70*1s; classification=user-facing` |
| `frontend.keepAliveMaxConnectionIdle` | global | `2*1m; classification=user-facing` |
| `frontend.keepAliveMinTime` | global | `10*1s; classification=user-facing` |
| `frontend.keepAlivePermitWithoutStream` | global | `true; classification=operational-tuning` |
| `frontend.keepAliveTime` | global | `1*1m; classification=operational-tuning` |
| `frontend.keepAliveTimeout` | global | `10*1s; classification=user-facing` |
| `frontend.linkMaxSize` | namespace | `4000; classification=user-facing` |
| `frontend.maskInternalErrorDetails` | namespace | `true; classification=internal` |
| `frontend.maxBadBinaries` | namespace | `10; classification=user-facing` |
| `frontend.maxWorkflowRulesPerNamespace` | namespace | `10; classification=user-facing` |
| `frontend.maxlinksPerRequest` | namespace | `10; classification=user-facing` |
| `frontend.namespaceBurstRatio` | namespace | `2; classification=user-facing` |
| `frontend.namespaceBurstRatio.catalog` | namespace | `1; classification=user-facing` |
| `frontend.namespaceBurstRatio.namespaceReplicationInducingAPIs` | namespace | `10; classification=user-facing` |
| `frontend.namespaceCount` | namespace | `1200; classification=user-facing` |
| `frontend.namespaceRPS` | namespace | `2400; classification=user-facing` |
| `frontend.namespaceRPS.catalog` | namespace | `10; classification=user-facing` |
| `frontend.namespaceRPS.namespaceReplicationInducingAPIs` | namespace | `1; classification=user-facing` |
| `frontend.persistenceDynamicRateLimitingParams` | global | `DefaultDynamicRateLimitingParams; classification=user-facing` |
| `frontend.persistenceGlobalMaxQPS` | global | `0; classification=user-facing` |
| `frontend.persistenceGlobalNamespaceMaxQPS` | namespace | `0; classification=user-facing` |
| `frontend.persistenceMaxQPS` | global | `2000; classification=user-facing` |
| `frontend.persistenceNamespaceMaxQPS` | namespace | `0; classification=user-facing` |
| `frontend.pollerAutoscalingAutoEnroll` | namespace | `false; classification=user-facing` |
| `frontend.reachabilityQuerySetDurationSinceDefault` | global | `5*1m; classification=user-facing` |
| `frontend.resourceExhaustedRetryDelayFloor` | namespace | `0; classification=operational-tuning` |
| `frontend.rps` | global | `2400; classification=user-facing` |
| `frontend.rps.namespaceReplicationInducingAPIs` | global | `20; classification=user-facing` |
| `frontend.sendRawWorkflowHistory` | namespace | `false; classification=user-facing` |
| `frontend.shutdownDrainDuration` | global | `0*1s; classification=user-facing` |
| `frontend.shutdownFailHealthCheckDuration` | global | `0*1s; classification=user-facing` |
| `frontend.throttledLogRPS` | global | `20; classification=user-facing` |
| `frontend.workerVersioningDataAPIs` | namespace | `false; classification=user-facing` |
| `frontend.workerVersioningRuleAPIs` | namespace | `false; classification=user-facing` |
| `frontend.workerVersioningWorkflowAPIs` | namespace | `true; classification=user-facing` |
| `frontend.workflowRulesAPIsEnabled` | namespace | `false; classification=user-facing` |
| `history.ChasmStandbyTaskDiscardDelay` | engine task type | `24*1h; classification=user-facing` |
| `history.EnableHistoryReplicationRateLimiter` | namespace | `convertHistoryReplicationRateLimiterSettings; classification=user-facing` |
| `history.EnableReplicationReaderGroup` | global | `false; classification=user-facing` |
| `history.EnableReplicationReceiverSlowSubmissionFlowControl` | global | `false; classification=user-facing` |
| `history.EnableReplicationTaskBatching` | global | `false; classification=user-facing` |
| `history.EnableReplicationTaskTieredProcessing` | global | `false; classification=user-facing` |
| `history.MaxBufferedQueryCount` | global | `1; classification=user-facing` |
| `history.ReplicationDLQMaxRetryAttempts` | global | `0; classification=user-facing` |
| `history.ReplicationEnableDLQMetrics` | global | `true; classification=user-facing` |
| `history.ReplicationEnableRateLimit` | global | `true; classification=user-facing` |
| `history.ReplicationEnableRateLimitShadowMode` | global | `false; classification=user-facing` |
| `history.ReplicationEnableUpdateWithNewTaskMerge` | global | `false; classification=user-facing` |
| `history.ReplicationExecutableTaskErrorRetryBackoffCoefficient` | global | `1.2; classification=user-facing` |
| `history.ReplicationExecutableTaskErrorRetryExpiration` | global | `10*1m; classification=user-facing` |
| `history.ReplicationExecutableTaskErrorRetryMaxAttempts` | global | `80; classification=user-facing` |
| `history.ReplicationExecutableTaskErrorRetryMaxInterval` | global | `5*1s; classification=user-facing` |
| `history.ReplicationExecutableTaskErrorRetryWait` | global | `1*1s; classification=user-facing` |
| `history.ReplicationLowPriorityProcessorSchedulerWorkerCount` | global | `128; classification=user-facing` |
| `history.ReplicationLowPriorityTaskParallelism` | global | `1; classification=user-facing` |
| `history.ReplicationMultipleBatches` | global | `false; classification=user-facing` |
| `history.ReplicationProcessorSchedulerQueueSize` | global | `128; classification=user-facing` |
| `history.ReplicationProcessorSchedulerWorkerCount` | global | `512; classification=user-facing` |
| `history.ReplicationProgressCacheMaxSize` | global | `128000; classification=user-facing` |
| `history.ReplicationProgressCacheTTL` | global | `1h; classification=user-facing` |
| `history.ReplicationReceiverLivenessMultiplier` | global | `3; classification=user-facing` |
| `history.ReplicationReceiverMaxOutstandingTaskCount` | global | `500; classification=user-facing` |
| `history.ReplicationReceiverSlowSubmissionWindow` | global | `10*1s; classification=user-facing` |
| `history.ReplicationReceiverSubmissionLatencyThreshold` | global | `1*1s; classification=user-facing` |
| `history.ReplicationResendMaxBatchCount` | global | `10; classification=user-facing` |
| `history.ReplicationStreamEventLoopRetryMaxAttempts` | global | `100; classification=user-facing` |
| `history.ReplicationStreamMaxLifetime` | global | `0; classification=user-facing` |
| `history.ReplicationStreamMaxLifetimeJitter` | global | `0.1; classification=user-facing` |
| `history.ReplicationStreamReadBufferSize` | global | `0; classification=user-facing` |
| `history.ReplicationStreamSendEmptyTaskDuration` | global | `1m; classification=user-facing` |
| `history.ReplicationStreamSenderErrorRetryBackoffCoefficient` | global | `1.2; classification=user-facing` |
| `history.ReplicationStreamSenderErrorRetryExpiration` | global | `3*1m; classification=user-facing` |
| `history.ReplicationStreamSenderErrorRetryMaxAttempts` | global | `80; classification=user-facing` |
| `history.ReplicationStreamSenderErrorRetryMaxInterval` | global | `3*1s; classification=user-facing` |
| `history.ReplicationStreamSenderErrorRetryWait` | global | `1*1s; classification=user-facing` |
| `history.ReplicationStreamSenderHighPriorityQPS` | global | `100; classification=user-facing` |
| `history.ReplicationStreamSenderLivenessMultiplier` | global | `10; classification=user-facing` |
| `history.ReplicationStreamSenderLowPriorityQPS` | global | `100; classification=user-facing` |
| `history.ReplicationStreamSenderSkipStuckTask` | global | `false; classification=user-facing` |
| `history.ReplicationStreamSyncStatusDuration` | global | `1*1s; classification=user-facing` |
| `history.ReplicationTaskApplyTimeout` | global | `20*1s; classification=user-facing` |
| `history.ReplicationTaskConverterLowPriorityLockMaxAttempts` | global | `3; classification=user-facing` |
| `history.ReplicationTaskFetcherAggregationInterval` | global | `2*1s; classification=user-facing` |
| `history.ReplicationTaskFetcherErrorRetryWait` | global | `1s; classification=user-facing` |
| `history.ReplicationTaskFetcherParallelism` | global | `4; classification=user-facing` |
| `history.ReplicationTaskFetcherTimerJitterCoefficient` | global | `0.15; classification=user-facing` |
| `history.ReplicationTaskProcessorCleanupInterval` | shard ID | `1*1m; classification=user-facing` |
| `history.ReplicationTaskProcessorCleanupJitterCoefficient` | shard ID | `0.15; classification=user-facing` |
| `history.ReplicationTaskProcessorErrorRetryBackoffCoefficient` | shard ID | `1.2; classification=user-facing` |
| `history.ReplicationTaskProcessorErrorRetryExpiration` | shard ID | `5*1m; classification=user-facing` |
| `history.ReplicationTaskProcessorErrorRetryMaxAttempts` | shard ID | `80; classification=user-facing` |
| `history.ReplicationTaskProcessorErrorRetryMaxInterval` | shard ID | `5*1s; classification=user-facing` |
| `history.ReplicationTaskProcessorErrorRetryWait` | shard ID | `1*1s; classification=user-facing` |
| `history.ReplicationTaskProcessorHostQPS` | global | `1500; classification=user-facing` |
| `history.ReplicationTaskProcessorNoTaskInitialWait` | shard ID | `2*1s; classification=user-facing` |
| `history.ReplicationTaskProcessorShardQPS` | global | `30; classification=user-facing` |
| `history.SkipReapplicationByNamespaceID` | namespace ID | `false; classification=user-facing` |
| `history.TaskDLQEnabled` | global | `true; classification=user-facing` |
| `history.TaskDLQErrorPattern` | global | `""; classification=user-facing` |
| `history.TaskDLQInternalErrors` | global | `false; classification=internal` |
| `history.TaskDLQUnexpectedErrorAttempts` | global | `70; classification=user-facing` |
| `history.acquireShardConcurrency` | global | `10; classification=user-facing` |
| `history.acquireShardInterval` | global | `1m; classification=user-facing` |
| `history.alignMembershipChange` | global | `0*1s; classification=user-facing` |
| `history.allowResetWithPendingChildren` | namespace | `true; classification=user-facing` |
| `history.archivalBackendMaxRPS` | global | `10000.0; classification=user-facing` |
| `history.archivalProcessorArchiveDelay` | global | `5*1m; classification=user-facing` |
| `history.archivalProcessorMaxPollHostRPS` | global | `0; classification=user-facing` |
| `history.archivalProcessorMaxPollInterval` | global | `5*1m; classification=user-facing` |
| `history.archivalProcessorMaxPollIntervalJitterCoefficient` | global | `0.15; classification=user-facing` |
| `history.archivalProcessorMaxPollRPS` | global | `20; classification=user-facing` |
| `history.archivalProcessorPollBackoffInterval` | global | `5*1s; classification=user-facing` |
| `history.archivalProcessorSchedulerWorkerCount` | global | `512; classification=user-facing` |
| `history.archivalProcessorUpdateAckInterval` | global | `30*1s; classification=user-facing` |
| `history.archivalProcessorUpdateAckIntervalJitterCoefficient` | global | `0.15; classification=user-facing` |
| `history.archivalQueueMaxReaderCount` | global | `2; classification=user-facing` |
| `history.archivalTaskBatchSize` | global | `100; classification=user-facing` |
| `history.businessIDReuseBurstRatio` | namespace | `1.0; classification=user-facing` |
| `history.businessIDReuseLimiterCacheSize` | global | `10000; classification=user-facing` |
| `history.businessIDReuseLimiterCacheTTL` | global | `60*1s; classification=user-facing` |
| `history.businessIDReuseRate` | namespace | `0; classification=user-facing` |
| `history.cacheBackgroundEvict` | global | `DefaultHistoryCacheBackgroundEvictSettings; classification=user-facing` |
| `history.cacheNonUserContextLockTimeout` | global | `500*1ms; classification=user-facing` |
| `history.cacheSizeBasedLimit` | global | `false; classification=user-facing` |
| `history.cacheTTL` | global | `1h; classification=user-facing` |
| `history.catalogProcessorEnableCloseWorkflowCleanup` | namespace | `false; classification=user-facing` |
| `history.catalogProcessorEnsureCloseBeforeDelete` | global | `false; classification=user-facing` |
| `history.catalogProcessorMaxPollHostRPS` | global | `0; classification=user-facing` |
| `history.catalogProcessorMaxPollInterval` | global | `1*1m; classification=user-facing` |
| `history.catalogProcessorMaxPollIntervalJitterCoefficient` | global | `0.15; classification=user-facing` |
| `history.catalogProcessorMaxPollRPS` | global | `20; classification=user-facing` |
| `history.catalogProcessorPollBackoffInterval` | global | `5*1s; classification=user-facing` |
| `history.catalogProcessorRelocateAttributesMinBlobSize` | namespace | `0; classification=user-facing` |
| `history.catalogProcessorSchedulerActiveRoundRobinWeights` | namespace | `nil; classification=user-facing` |
| `history.catalogProcessorSchedulerStandbyRoundRobinWeights` | namespace | `nil; classification=user-facing` |
| `history.catalogProcessorSchedulerWorkerCount` | global | `512; classification=user-facing` |
| `history.catalogProcessorUpdateAckInterval` | global | `30*1s; classification=user-facing` |
| `history.catalogProcessorUpdateAckIntervalJitterCoefficient` | global | `0.15; classification=user-facing` |
| `history.catalogQueueMaxReaderCount` | global | `2; classification=user-facing` |
| `history.catalogTaskBatchSize` | global | `100; classification=user-facing` |
| `history.chasmDLQScheduledPureTaskOnValidation` | namespace | `false; classification=user-facing` |
| `history.chasmLogicalTaskCountAlertThreshold` | engine task type | `0; classification=user-facing` |
| `history.chasmMaxInMemoryPureTasks` | global | `32; classification=user-facing` |
| `history.chasmSchedulerCreationRolloutPercent` | namespace | `0; classification=user-facing` |
| `history.chasmSchedulerMigrationRolloutPercent` | namespace | `0; classification=user-facing` |
| `history.clientOwnershipCachingEnabled` | global | `false; classification=user-facing` |
| `history.clientOwnershipCachingUnusedTTL` | global | `30*1s; classification=user-facing` |
| `history.connectionCloseDelay` | global | `60*1s; classification=user-facing` |
| `history.defaultActivityRetryPolicy` | namespace | `retrypolicy.DefaultDefaultRetrySettings; classification=user-facing` |
| `history.defaultWorkflowRetryPolicy` | namespace | `retrypolicy.DefaultDefaultRetrySettings; classification=user-facing` |
| `history.defaultWorkflowTaskTimeout` | namespace | `primitives.DefaultWorkflowTaskTimeout; classification=user-facing` |
| `history.disableFetchRelocatableAttributesFromCatalog` | namespace | `false; classification=user-facing` |
| `history.discardSpeculativeWorkflowTaskMaximumEventsCount` | global | `10; classification=user-facing` |
| `history.emitImmediateQueueBacklogAge` | global | `true; classification=user-facing` |
| `history.emitReplicationLifecycleEvents` | global | `false; classification=user-facing` |
| `history.emitShardLagLog` | global | `false; classification=user-facing` |
| `history.enableAsyncParentWorkflowResend` | global | `false; classification=user-facing` |
| `history.enableBestEffortDeleteTasksOnWorkflowUpdate` | global | `false; classification=user-facing` |
| `history.enableCHASMCallbacks` | namespace | `true; classification=user-facing` |
| `history.enableCHASMSchedulerCreation` | namespace | `false; classification=user-facing` |
| `history.enableCHASMSchedulerMigration` | namespace | `false; classification=user-facing` |
| `history.enableCHASMSchedulerMigrationWithRunningWorkflows` | namespace | `false; classification=user-facing` |
| `history.enableCHASMSchedulerRouting` | namespace | `true; classification=user-facing` |
| `history.enableCHASMSchedulerSentinels` | namespace | `true; classification=user-facing` |
| `history.enableCHASMSignalBacklinks` | namespace | `false; classification=user-facing` |
| `history.enableCHASMSkipPersistence` | namespace | `false; classification=user-facing` |
| `history.enableCHASMWorkflowRootOnStart` | namespace | `true; classification=user-facing` |
| `history.enableCatalogArchivalRecordDeduplication` | namespace | `false; classification=user-facing` |
| `history.enableChasm` | namespace | `true; classification=user-facing` |
| `history.enableChasmRequestIDDataNode` | namespace | `true; classification=user-facing` |
| `history.enableChildWorkflowCompletionRecovery` | namespace | `true; classification=user-facing` |
| `history.enableChildWorkflowResend` | global | `false; classification=user-facing` |
| `history.enableCloseInboundReplicationStreamOnShutdown` | global | `true; classification=user-facing` |
| `history.enableCrossRunRequestIDDedup` | namespace | `false; classification=user-facing` |
| `history.enableDropRepeatedWorkflowTaskFailures` | namespace | `false; classification=user-facing` |
| `history.enableHistoryNodeTransactionIDValidation` | global | `false; classification=user-facing` |
| `history.enableHistoryReplicationDLQV2` | global | `true; classification=user-facing` |
| `history.enableHostLevelEventsCache` | global | `true; classification=user-facing` |
| `history.enableOrphanedChildWorkflowReplacement` | namespace | `false; classification=user-facing` |
| `history.enableOutboundTaskThrottleController` | global | `false; classification=user-facing` |
| `history.enablePaginationTokenBranchReplacement` | global | `true; classification=user-facing` |
| `history.enablePaginationTokenBranchValidation` | global | `true; classification=user-facing` |
| `history.enablePaginationTokenBranchValidationShadowMode` | global | `false; classification=user-facing` |
| `history.enableParentClosePolicy` | namespace | `true; classification=user-facing` |
| `history.enableReplicationGradualConnect` | global | `false; classification=user-facing` |
| `history.enableReplicationStream` | global | `true; classification=user-facing` |
| `history.enableResetWorkflowRequestIdDeduplication` | namespace | `true; classification=user-facing` |
| `history.enableSeparateReplicationEnableFlag` | global | `false; classification=user-facing` |
| `history.enableSignalWithStartFromWorkflow` | namespace | `false; classification=user-facing` |
| `history.enableSignalWithStartRequestIdDeduplication` | namespace | `true; classification=user-facing` |
| `history.enableSignalWithStartWorkflowTaskBackoff` | namespace | `false; classification=user-facing` |
| `history.enableTransitionHistory` | namespace | `true; classification=user-facing` |
| `history.enableUpdateCallbacks` | namespace | `false; classification=user-facing` |
| `history.enableUpdateWithStartRetryOnClosedWorkflowAbort` | namespace | `true; classification=user-facing` |
| `history.enableUpdateWithStartRetryableErrorOnClosedWorkflowAbort` | namespace | `true; classification=user-facing` |
| `history.enableUpdateWorkflowModeIgnoreCurrent` | global | `true; classification=user-facing` |
| `history.enableVersionReactivationSignals` | global | `true; classification=user-facing` |
| `history.enableWorkflowExecutionTimeoutTimer` | global | `true; classification=user-facing` |
| `history.enableWorkflowIdReuseStartTimeValidation` | namespace | `false; classification=user-facing` |
| `history.enableWorkflowTaskCompletionPagination` | namespace | `false; classification=user-facing` |
| `history.enableWorkflowTaskStampIncrementOnFailure` | global | `false; classification=user-facing` |
| `history.eventsCacheMaxSizeBytes` | global | `512*1024; classification=user-facing` |
| `history.eventsCacheTTL` | global | `1h; classification=user-facing` |
| `history.eventsHostLevelCacheMaxSizeBytes` | global | `512*512*1024; classification=user-facing` |
| `history.externalPayloadsEnabled` | namespace | `true; classification=user-facing` |
| `history.healthHistoryInitializationTime` | global | `60*1s; classification=user-facing` |
| `history.healthPersistenceErrorRatio` | global | `0.90; classification=user-facing` |
| `history.healthPersistenceLatencyFailure` | global | `500; classification=user-facing` |
| `history.healthRPCErrorRatio` | global | `0.90; classification=user-facing` |
| `history.healthRPCLatencyFailure` | global | `500; classification=user-facing` |
| `history.historyMaxAutoResetPoints` | namespace | `primitives.DefaultHistoryMaxAutoResetPoints; classification=user-facing` |
| `history.hostLevelCacheMaxSize` | global | `128000; classification=user-facing` |
| `history.hostLevelCacheMaxSizeBytes` | global | `256000*4*1024; classification=user-facing` |
| `history.longPollExpirationInterval` | namespace | `1s*20; classification=user-facing` |
| `history.maxInFlightUpdatePayloads` | namespace | `20*1024*1024; classification=user-facing` |
| `history.maxInFlightUpdates` | namespace | `10; classification=user-facing` |
| `history.maxLocalParentWorkflowVerificationDuration` | global | `5*1m; classification=user-facing` |
| `history.maxTotalUpdates` | namespace | `2000; classification=user-facing` |
| `history.maxTotalUpdates.suggestRolloverThreshold` | namespace | `0.9; classification=user-facing` |
| `history.maximumBufferedEventsBatch` | global | `100; classification=user-facing` |
| `history.maximumBufferedEventsSizeInBytes` | global | `2*1024*1024; classification=user-facing` |
| `history.maximumEventBatchSizeInBytes` | global | `0; classification=user-facing` |
| `history.maximumRequestIDsInChasmDataNode` | namespace | `50; classification=user-facing` |
| `history.maximumRequestIDsPerExecution` | namespace | `25; classification=user-facing` |
| `history.maximumSignalsPerExecution` | namespace | `10000; classification=user-facing` |
| `history.memoryTimerProcessorSchedulerWorkerCount` | global | `64; classification=user-facing` |
| `history.mutableStateChecksumGenProbability` | namespace | `0; classification=user-facing` |
| `history.mutableStateChecksumInvalidateBefore` | global | `0; classification=user-facing` |
| `history.mutableStateChecksumVerifyProbability` | namespace | `0; classification=user-facing` |
| `history.namespaceRPS` | namespace | `0; classification=user-facing` |
| `history.numParentClosePolicySystemWorkflows` | global | `1000; classification=user-facing` |
| `history.outboundProcessorMaxPollHostRPS` | global | `0; classification=user-facing` |
| `history.outboundProcessorMaxPollInterval` | global | `1*1m; classification=user-facing` |
| `history.outboundProcessorMaxPollIntervalJitterCoefficient` | global | `0.15; classification=user-facing` |
| `history.outboundProcessorMaxPollRPS` | global | `20; classification=user-facing` |
| `history.outboundProcessorPollBackoffInterval` | global | `5*1s; classification=user-facing` |
| `history.outboundProcessorUpdateAckInterval` | global | `30*1s; classification=user-facing` |
| `history.outboundProcessorUpdateAckIntervalJitterCoefficient` | global | `0.15; classification=user-facing` |
| `history.outboundQueue.circuitBreakerSettings` | destination | `CircuitBreakerSettings{}; classification=user-facing` |
| `history.outboundQueue.groupLimiter.bufferSize` | destination | `100; classification=user-facing` |
| `history.outboundQueue.groupLimiter.concurrency` | destination | `100; classification=user-facing` |
| `history.outboundQueue.hostScheduler.maxTaskRPS` | destination | `100.0; classification=user-facing` |
| `history.outboundQueue.standbyTaskMissingEventsDestinationDownErr` | destination | `true; classification=user-facing` |
| `history.outboundQueue.standbyTaskMissingEventsDiscardDelay` | destination | `math.MaxInt64; classification=user-facing` |
| `history.outboundQueueMaxPredicateSize` | global | `10*1024; classification=user-facing` |
| `history.outboundQueueMaxReaderCount` | global | `4; classification=user-facing` |
| `history.outboundQueuePendingTaskCriticalCount` | global | `9000; classification=user-facing` |
| `history.outboundQueuePendingTasksMaxCount` | global | `10000; classification=user-facing` |
| `history.outboundTaskBatchSize` | global | `100; classification=user-facing` |
| `history.parentClosePolicyThreshold` | namespace | `10; classification=user-facing` |
| `history.persistenceDynamicRateLimitingParams` | global | `DefaultDynamicRateLimitingParams; classification=user-facing` |
| `history.persistenceGlobalMaxQPS` | global | `0; classification=user-facing` |
| `history.persistenceGlobalNamespaceMaxQPS` | namespace | `0; classification=user-facing` |
| `history.persistenceMaxQPS` | global | `9000; classification=user-facing` |
| `history.persistenceNamespaceMaxQPS` | namespace | `0; classification=user-facing` |
| `history.persistencePerShardNamespaceMaxQPS` | namespace | `0; classification=user-facing` |
| `history.queueCriticalSlicesCount` | global | `50; classification=user-facing` |
| `history.queueMaxPredicateSize` | global | `10*1024; classification=user-facing` |
| `history.queueMoveGroupTaskCountBase` | global | `500; classification=user-facing` |
| `history.queueMoveGroupTaskCountMultiplier` | global | `3.0; classification=user-facing` |
| `history.queuePendingTaskCriticalCount` | global | `9000; classification=user-facing` |
| `history.queuePendingTasksMaxCount` | global | `10000; classification=user-facing` |
| `history.queueRangeCompleteBatchSize` | global | `0; classification=user-facing` |
| `history.queueRangeCompleteTimeout` | global | `5*1s; classification=user-facing` |
| `history.queueReaderStuckCriticalAttempts` | global | `3; classification=user-facing` |
| `history.queueReaderStuckShadowMode` | global | `false; classification=user-facing` |
| `history.queueShrinkPredicateMaxPendingKeys` | global | `10; classification=user-facing` |
| `history.replicatorMaxSkipTaskCount` | global | `250; classification=user-facing` |
| `history.replicatorProcessorMaxPollInterval` | global | `1*1m; classification=user-facing` |
| `history.replicatorProcessorMaxPollIntervalJitterCoefficient` | global | `0.15; classification=user-facing` |
| `history.replicatorTaskBatchSize` | global | `100; classification=user-facing` |
| `history.requestIDMaxAge` | namespace | `7*24*1h; classification=user-facing` |
| `history.retentionTimerJitterDuration` | global | `30*1m; classification=user-facing` |
| `history.routingInfoCacheMaxSize` | global | `10000; classification=user-facing` |
| `history.routingInfoCacheTTL` | global | `1*1s; classification=user-facing` |
| `history.rps` | global | `3000; classification=user-facing` |
| `history.sendRawHistoryBetweenInternalServices` | global | `false; classification=internal` |
| `history.sendRawHistoryBytesToMatchingService` | global | `false; classification=user-facing` |
| `history.sendTransientOrSpeculativeWorkflowTaskEvents` | namespace | `true; classification=user-facing` |
| `history.shardFinalizerTimeout` | global | `2*1s; classification=user-facing` |
| `history.shardFirstUpdateInterval` | global | `10*1s; classification=user-facing` |
| `history.shardIOConcurrency` | global | `1; classification=user-facing` |
| `history.shardIOTimeout` | global | `5*1s*debug.TimeoutMultiplier; classification=user-facing` |
| `history.shardLingerOwnershipCheckQPS` | global | `4; classification=user-facing` |
| `history.shardLingerTimeLimit` | global | `0; classification=user-facing` |
| `history.shardSyncMinInterval` | global | `5*1m; classification=user-facing` |
| `history.shardUpdateMinInterval` | global | `5*1m; classification=user-facing` |
| `history.shardUpdateMinTasksCompleted` | global | `1000; classification=user-facing` |
| `history.shutdownDrainDuration` | global | `0*1s; classification=user-facing` |
| `history.standbyClusterDelay` | global | `5*1m; classification=user-facing` |
| `history.standbyTaskMissingEventsDiscardDelay` | task type | `15*1m; classification=user-facing` |
| `history.standbyTaskMissingEventsResendDelay` | task type | `10*1m; classification=user-facing` |
| `history.standbyTaskReReplicationContextTimeout` | namespace ID | `30*1s; classification=user-facing` |
| `history.startupMembershipJoinDelay` | global | `0*1s; classification=user-facing` |
| `history.taskSchedulerEnableExecutionQueueScheduler` | global | `false; classification=user-facing` |
| `history.taskSchedulerEnableRateLimiter` | global | `false; classification=user-facing` |
| `history.taskSchedulerEnableRateLimiterShadowMode` | global | `true; classification=user-facing` |
| `history.taskSchedulerExecutionQueueSchedulerMaxQueues` | global | `500; classification=user-facing` |
| `history.taskSchedulerExecutionQueueSchedulerQueueConcurrency` | global | `2; classification=user-facing` |
| `history.taskSchedulerExecutionQueueSchedulerQueueTTL` | global | `5*1s; classification=user-facing` |
| `history.taskSchedulerGlobalMaxQPS` | global | `0; classification=user-facing` |
| `history.taskSchedulerGlobalNamespaceMaxQPS` | namespace | `0; classification=user-facing` |
| `history.taskSchedulerInactiveChannelDeletionDelay` | global | `1h; classification=user-facing` |
| `history.taskSchedulerMaxQPS` | global | `0; classification=user-facing` |
| `history.taskSchedulerNamespaceMaxQPS` | namespace | `0; classification=user-facing` |
| `history.taskSchedulerRateLimiterStartupDelay` | global | `5*1s; classification=user-facing` |
| `history.taskThrottleController` | global | `DefaultTaskThrottleControllerSettings; classification=user-facing` |
| `history.throttledLogRPS` | global | `4; classification=user-facing` |
| `history.timerProcessorMaxPollHostRPS` | global | `0; classification=user-facing` |
| `history.timerProcessorMaxPollInterval` | global | `5*1m; classification=user-facing` |
| `history.timerProcessorMaxPollIntervalJitterCoefficient` | global | `0.15; classification=user-facing` |
| `history.timerProcessorMaxPollRPS` | global | `20; classification=user-facing` |
| `history.timerProcessorMaxTimeShift` | global | `1*1s; classification=user-facing` |
| `history.timerProcessorPollBackoffInterval` | global | `5*1s; classification=user-facing` |
| `history.timerProcessorSchedulerActiveRoundRobinWeights` | namespace | `nil; classification=user-facing` |
| `history.timerProcessorSchedulerStandbyRoundRobinWeights` | namespace | `nil; classification=user-facing` |
| `history.timerProcessorSchedulerWorkerCount` | global | `512; classification=user-facing` |
| `history.timerProcessorUpdateAckInterval` | global | `30*1s; classification=user-facing` |
| `history.timerProcessorUpdateAckIntervalJitterCoefficient` | global | `0.15; classification=user-facing` |
| `history.timerQueueMaxReaderCount` | global | `2; classification=user-facing` |
| `history.timerTaskBatchSize` | global | `100; classification=user-facing` |
| `history.transferProcessorEnsureCloseBeforeDelete` | global | `true; classification=user-facing` |
| `history.transferProcessorMaxPollHostRPS` | global | `0; classification=user-facing` |
| `history.transferProcessorMaxPollInterval` | global | `1*1m; classification=user-facing` |
| `history.transferProcessorMaxPollIntervalJitterCoefficient` | global | `0.15; classification=user-facing` |
| `history.transferProcessorMaxPollRPS` | global | `20; classification=user-facing` |
| `history.transferProcessorPollBackoffInterval` | global | `5*1s; classification=user-facing` |
| `history.transferProcessorSchedulerActiveRoundRobinWeights` | namespace | `nil; classification=user-facing` |
| `history.transferProcessorSchedulerStandbyRoundRobinWeights` | namespace | `nil; classification=user-facing` |
| `history.transferProcessorSchedulerWorkerCount` | global | `512; classification=user-facing` |
| `history.transferProcessorUpdateAckInterval` | global | `30*1s; classification=user-facing` |
| `history.transferProcessorUpdateAckIntervalJitterCoefficient` | global | `0.15; classification=user-facing` |
| `history.transferQueueMaxReaderCount` | global | `2; classification=user-facing` |
| `history.transferTaskBatchSize` | global | `100; classification=user-facing` |
| `history.validateReplicationTaskSourceCluster` | global | `true; classification=user-facing` |
| `history.versionMembershipCacheMaxSize` | global | `10000; classification=user-facing` |
| `history.versionMembershipCacheTTL` | global | `1*1s; classification=user-facing` |
| `history.workflowIdReuseMinimalInterval` | namespace | `1*1s; classification=user-facing` |
| `history.workflowResendHostMaxInFlight` | global | `16; classification=user-facing` |
| `history.workflowTaskCompletionBufferNamespaceRatio` | namespace | `0.5; classification=user-facing` |
| `history.workflowTaskCompletionBufferNewPaginationRatio` | namespace | `0.75; classification=user-facing` |
| `history.workflowTaskCompletionBufferSizeLimit` | namespace | `40*1024*1024; classification=user-facing` |
| `history.workflowTaskCompletionBufferTotalSizeLimit` | global | `1024*1024*1024; classification=user-facing` |
| `history.workflowTaskCriticalAttempt` | global | `10; classification=user-facing` |
| `history.workflowTaskHeartbeatTimeout` | namespace | `1m*30; classification=user-facing` |
| `history.workflowTaskRetryMaxInterval` | global | `1m*10; classification=user-facing` |
| `history.xdcCacheMaxSizeBytes` | global | `8*1024*1024; classification=user-facing` |
| `internal-frontend.globalNamespaceRPS` | namespace | `0; classification=internal` |
| `internal-frontend.globalNamespaceRPS.catalog` | namespace | `0; classification=internal` |
| `limit.blobSize.error` | namespace | `2*1024*1024; classification=user-facing` |
| `limit.blobSize.warn` | namespace | `512*1024; classification=user-facing` |
| `limit.endpointDescriptionMaxSize` | namespace | `20000; classification=user-facing` |
| `limit.endpointExternalURLMaxLength` | global | `4*1024; classification=user-facing` |
| `limit.endpointListDefaultPageSize` | global | `100; classification=user-facing` |
| `limit.endpointListMaxPageSize` | global | `1000; classification=user-facing` |
| `limit.endpointNameMaxLength` | global | `200; classification=user-facing` |
| `limit.historyCount.error` | namespace | `50*1024; classification=user-facing` |
| `limit.historyCount.suggestRollover` | namespace | `4*1024; classification=user-facing` |
| `limit.historyCount.warn` | namespace | `10*1024; classification=user-facing` |
| `limit.historyMaxPageSize` | namespace | `primitives.GetHistoryMaxPageSize; classification=user-facing` |
| `limit.historySize.error` | namespace | `50*1024*1024; classification=user-facing` |
| `limit.historySize.suggestRollover` | namespace | `4*1024*1024; classification=user-facing` |
| `limit.historySize.warn` | namespace | `10*1024*1024; classification=user-facing` |
| `limit.maxIDLength` | global | `1000; classification=user-facing` |
| `limit.memoSize.error` | namespace | `2*1024*1024; classification=user-facing` |
| `limit.memoSize.warn` | namespace | `2*1024; classification=user-facing` |
| `limit.mutableStateActivityFailureSize.error` | namespace | `4*1024; classification=user-facing` |
| `limit.mutableStateActivityFailureSize.warn` | namespace | `2*1024; classification=user-facing` |
| `limit.mutableStateActivityFailureTotalSize.error` | namespace | `4*1024*1024; classification=user-facing` |
| `limit.mutableStateActivityFailureTotalSize.warn` | namespace | `2*1024*1024; classification=user-facing` |
| `limit.mutableStateSize.error` | global | `8*1024*1024; classification=user-facing` |
| `limit.mutableStateSize.warn` | global | `1*1024*1024; classification=user-facing` |
| `limit.mutableStateTombstoneCountLimit` | global | `16; classification=user-facing` |
| `limit.numPendingActivities.error` | namespace | `2000; classification=user-facing` |
| `limit.numPendingCancelRequests.error` | namespace | `2000; classification=user-facing` |
| `limit.numPendingChildExecutions.error` | namespace | `2000; classification=user-facing` |
| `limit.numPendingSignals.error` | namespace | `2000; classification=user-facing` |
| `limit.reachabilityQueryBuildIds` | global | `5; classification=user-facing` |
| `limit.reachabilityTaskQueueScan` | global | `20; classification=user-facing` |
| `limit.taskQueuesPerBuildId` | namespace | `20; classification=user-facing` |
| `limit.userMetadataDetailsSize` | namespace | `20000; classification=user-facing` |
| `limit.userMetadataSummarySize` | namespace | `400; classification=user-facing` |
| `limit.versionBuildIdLimitPerQueue` | namespace | `100; classification=user-facing` |
| `limit.versionCompatibleSetLimitPerQueue` | namespace | `10; classification=user-facing` |
| `limit.workerBuildIdSize` | global | `255; classification=user-facing` |
| `limit.wv.AssignmentRuleLimitPerQueue` | namespace | `100; classification=user-facing` |
| `limit.wv.RedirectRuleLimitPerQueue` | namespace | `500; classification=user-facing` |
| `limit.wv.RedirectRuleMaxUpstreamBuildIDsPerQueue` | namespace | `50; classification=user-facing` |
| `matching.PollerHistoryTTL` | namespace | `5*1m; classification=user-facing` |
| `matching.TaskQueueInfoByBuildIdTTL` | task queue | `5*1s; classification=user-facing` |
| `matching.alignMembershipChange` | global | `0*1s; classification=operational-tuning` |
| `matching.backlogMetricsEmitInterval` | task queue | `1m; classification=operational-tuning` |
| `matching.backlogNegligibleAge` | task queue | `5*1s; classification=operational-tuning` |
| `matching.backlogTaskForwardTimeout` | task queue | `60*1s; classification=user-facing` |
| `matching.bridgeEndpointsRefreshInterval` | global | `10*1s; classification=user-facing` |
| `matching.connectionCloseDelay` | global | `30*1s; classification=operational-tuning` |
| `matching.deploymentVersionMonitorGracePeriod` | task queue | `5*1m; classification=operational-tuning` |
| `matching.deploymentVersionMonitorInterval` | task queue | `1m; classification=operational-tuning` |
| `matching.deploymentWorkflowVersion` | namespace | `2; classification=user-facing` |
| `matching.emitTaskDispatchLatencyAtPoll` | task queue | `true; classification=operational-tuning` |
| `matching.enableFairness` | task queue | `ConvertGradualChange(false); classification=user-facing` |
| `matching.enablePollerAutoscalingMetrics` | global | `false; classification=user-facing` |
| `matching.enablePollerScalingDecisionMetrics` | task queue | `true; classification=user-facing` |
| `matching.enableTaskQueueUserDataRevisionMerge` | namespace | `true; classification=user-facing` |
| `matching.enableWorkerConfigEvents` | namespace | `false; classification=user-facing` |
| `matching.enableWorkerDeploymentVersionDemotionSignal` | global | `false; classification=user-facing` |
| `matching.enableWorkerMetricsEvents` | namespace | `false; classification=user-facing` |
| `matching.enableWorkerPluginMetrics` | global | `false; classification=user-facing` |
| `matching.ephemeralDataUpdateInterval` | task queue | `5*1s; classification=user-facing` |
| `matching.fairnessCounter` | task queue | `counter.DefaultCounterParams; classification=user-facing` |
| `matching.fairnessKeyRateLimitCacheSize` | task queue | `2000; classification=user-facing` |
| `matching.fairnessPassDither` | task queue | `false; classification=user-facing` |
| `matching.forwardPollRetryMaxInterval` | task queue | `10*1s; classification=user-facing` |
| `matching.forwarderMaxChildrenPerNode` | task queue | `20; classification=user-facing` |
| `matching.forwarderMaxOutstandingPolls` | task queue | `1; classification=user-facing` |
| `matching.forwarderMaxOutstandingTasks` | task queue | `1; classification=user-facing` |
| `matching.forwarderMaxRatePerSecond` | task queue | `10; classification=user-facing` |
| `matching.getTasksBatchSize` | task queue | `1000; classification=user-facing` |
| `matching.getTasksReloadAt` | task queue | `100; classification=operational-tuning` |
| `matching.getUserDataLongPollTimeout` | global | `5*1m-10*1s; classification=user-facing` |
| `matching.getUserDataRefresh` | global | `5*1m; classification=operational-tuning` |
| `matching.gradualMembershipChange` | global | `0*1s; classification=operational-tuning` |
| `matching.historyMaxPageSize` | namespace | `primitives.GetHistoryMaxPageSize; classification=user-facing` |
| `matching.listBridgeEndpointsLongPollTimeout` | global | `5*1m-10*1s; classification=user-facing` |
| `matching.longPollExpirationInterval` | task queue | `1m; classification=user-facing` |
| `matching.maxDeployments` | namespace | `100; classification=user-facing` |
| `matching.maxFairnessKeyWeightOverrides` | task queue | `1000; classification=user-facing` |
| `matching.maxTaskBatchSize` | task queue | `100; classification=user-facing` |
| `matching.maxTaskDeleteBatchSize` | task queue | `100; classification=user-facing` |
| `matching.maxTaskQueueIdleTime` | task queue | `5*1m; classification=user-facing` |
| `matching.maxTaskQueuesInDeployment` | namespace | `1000; classification=user-facing` |
| `matching.maxTaskQueuesInDeploymentVersion` | namespace | `100; classification=user-facing` |
| `matching.maxVersionsInDeployment` | namespace | `100; classification=user-facing` |
| `matching.maxVersionsInTaskQueue` | namespace | `200; classification=user-facing` |
| `matching.maxWaitForPollerBeforeFwd` | task queue | `200*1ms; classification=user-facing` |
| `matching.membershipUnloadDelay` | global | `500*1ms; classification=operational-tuning` |
| `matching.metadataUpdateOnAppendInterval` | task queue | `5*1s; classification=user-facing` |
| `matching.namespaceRPS` | namespace | `0; classification=user-facing` |
| `matching.numTaskqueueReadPartitions` | task queue | `defaultNumTaskQueuePartitions; classification=user-facing` |
| `matching.numTaskqueueWritePartitions` | task queue | `defaultNumTaskQueuePartitions; classification=user-facing` |
| `matching.outstandingTaskAppendsThreshold` | task queue | `250; classification=operational-tuning` |
| `matching.partitionScaleAllowedDrift` | task queue | `PartitionScaleAllowedDrift{ Delta: 1, Ratio: 1.5, }; classification=user-facing` |
| `matching.partitionScaleManager` | task queue | `PartitionScaleManagerSettings{ Enabled: false, MaxRate: 0.33, ShrinkRatio: 0.1, ShrinkDelta: 8, BatchSize: 100, BackgroundInterval: 23 * 1s, DrainBufferTime: 15 * 1s, ShadowModeLogInterval: 30 * 1s, }; classification=user-facing` |
| `matching.partitionScaler` | task queue | `ConvertSimplePartitionScalerSettings; classification=user-facing` |
| `matching.persistenceDynamicRateLimitingParams` | global | `DefaultDynamicRateLimitingParams; classification=user-facing` |
| `matching.persistenceGlobalMaxQPS` | global | `0; classification=user-facing` |
| `matching.persistenceGlobalNamespaceMaxQPS` | namespace | `0; classification=user-facing` |
| `matching.persistenceMaxQPS` | global | `3000; classification=user-facing` |
| `matching.persistenceNamespaceMaxQPS` | namespace | `0; classification=user-facing` |
| `matching.pollerScalingDecisionsPerSecond` | task queue | `10; classification=user-facing` |
| `matching.pollerScalingMinimumBacklog` | task queue | `200*1ms; classification=user-facing` |
| `matching.pollerScalingTaskAddToDispatchRatio` | task queue | `1.05; classification=user-facing` |
| `matching.pollerScalingWaitTime` | task queue | `5*1s; classification=user-facing` |
| `matching.priorityBacklogForwarding` | task queue | `true; classification=user-facing` |
| `matching.priorityLevels` | task queue | `5; classification=user-facing` |
| `matching.queryPollerUnavailableWindow` | global | `20*1s; classification=user-facing` |
| `matching.queryWorkflowTaskTimeoutLogRate` | task queue | `0.0; classification=user-facing` |
| `matching.rps` | global | `1200; classification=user-facing` |
| `matching.shutdownDrainDuration` | global | `0*1s; classification=user-facing` |
| `matching.spreadRoutingBatchSize` | global | `ConvertGradualChange[int](0); classification=user-facing` |
| `matching.taskDeleteInterval` | task queue | `15*1s; classification=operational-tuning` |
| `matching.throttledLogRPS` | global | `20; classification=user-facing` |
| `matching.updateAckInterval` | task queue | `1 * 1m; classification=user-facing` |
| `matching.useSignalsV2ForPollerScaling` | task queue | `true; classification=user-facing` |
| `matching.validatorBatchSize` | task queue | `10; classification=user-facing` |
| `matching.validatorValidationThreshold` | task queue | `600*1s; classification=operational-tuning` |
| `matching.workerControllerNoPollerHookWindow` | global | `5*1s; classification=user-facing` |
| `matching.workerMetricsEventInterval` | namespace | `5*1m; classification=user-facing` |
| `matching.workerRegistryEntryTTL` | global | `5*1m; classification=user-facing` |
| `matching.workerRegistryEvictionInterval` | global | `1*1m; classification=user-facing` |
| `matching.workerRegistryMaxEntries` | global | `1_000_000; classification=user-facing` |
| `matching.workerRegistryMinEvictAge` | global | `1*1m; classification=user-facing` |
| `matching.workerRegistryNumBuckets` | global | `10; classification=user-facing` |
| `matching.wv.DeletedRuleRetentionTime` | namespace | `14*24*1h; classification=user-facing` |
| `matching.wv.ReachabilityBuildIdCatalogGracePeriod` | namespace | `3*1m; classification=user-facing` |
| `matching.wv.VersionDrainageStatusCatalogGracePeriod` | namespace | `3*1m; classification=user-facing` |
| `matching.wv.VersionDrainageStatusRefreshInterval` | namespace | `3*1m; classification=operational-tuning` |
| `matching.wv.reachabilityCacheClosedWFsTTL` | global | `10*1m; classification=user-facing` |
| `matching.wv.reachabilityCacheOpenWFsTTL` | global | `1m; classification=user-facing` |
| `metrics.breakdownByBuildID` | task queue | `true; classification=operational-tuning` |
| `metrics.breakdownByPartition` | task queue | `true; classification=user-facing` |
| `metrics.breakdownByTaskQueue` | task queue | `true; classification=user-facing` |
| `rpc.slowRequestLoggingThreshold` | global | `5*1s; classification=operational-tuning` |
| `scheduler.specMaxIterations` | global | `2*7*24*60*60; classification=user-facing` |
| `scheduler.specWarnIterations` | global | `24*60*60; classification=user-facing` |
| `system.bridgeReadThroughCacheSize` | global | `100; classification=user-facing` |
| `system.bridgeReadThroughCacheTTL` | global | `30*1s; classification=user-facing` |
| `system.catalogAllowList` | namespace | `false; classification=user-facing` |
| `system.catalogArchivalState` | global | `""; classification=user-facing` |
| `system.catalogDisableOrderByClause` | namespace | `true; classification=user-facing` |
| `system.catalogEnableManualPagination` | namespace | `true; classification=user-facing` |
| `system.catalogEnableShadowReadMode` | global | `false; classification=user-facing` |
| `system.catalogPersistenceMaxReadQPS` | global | `9000; classification=user-facing` |
| `system.catalogPersistenceMaxWriteQPS` | global | `9000; classification=user-facing` |
| `system.catalogPersistenceSlowQueryThreshold` | global | `1s; classification=user-facing` |
| `system.chasmSchedulerTimeSkippingEnabled` | namespace | `false; classification=user-facing` |
| `system.clusterMetadataRefreshInterval` | global | `1m; classification=operational-tuning` |
| `system.deadlock.AbortProcess` | global | `false; classification=operational-tuning` |
| `system.deadlock.DumpGoroutines` | global | `true; classification=operational-tuning` |
| `system.deadlock.FailHealthCheck` | global | `false; classification=operational-tuning` |
| `system.deadlock.Interval` | global | `60*1s; classification=operational-tuning` |
| `system.deadlock.MaxWorkersPerRoot` | global | `10; classification=user-facing` |
| `system.disableStreamingAuthorizer` | global | `false; classification=user-facing` |
| `system.disallowQuery` | namespace | `false; classification=user-facing` |
| `system.emitNamespaceLifecycleEvents` | global | `false; classification=user-facing` |
| `system.enableActivityEagerDispatchCheck` | namespace | `false; classification=user-facing` |
| `system.enableActivityEagerExecution` | namespace | `true; classification=user-facing` |
| `system.enableActivityRetryStampIncrement` | global | `false; classification=user-facing` |
| `system.enableAffinityQuery` | namespace | `true; classification=user-facing` |
| `system.enableCancelActivityWorkerCommand` | namespace | `false; classification=user-facing` |
| `system.enableCrossNamespaceCommands` | global | `false; classification=user-facing` |
| `system.enableDataLossMetrics` | global | `false; classification=user-facing` |
| `system.enableDeploymentVersions` | namespace | `true; classification=user-facing` |
| `system.enableDeployments` | namespace | `false; classification=user-facing` |
| `system.enableEagerWorkflowStart` | namespace | `true; classification=user-facing` |
| `system.enableInternodeClientKeepAlive` | global | `false; classification=user-facing` |
| `system.enableInternodeServerKeepAlive` | global | `false; classification=user-facing` |
| `system.enableNamespaceNotActiveAutoForwarding` | namespace | `true; classification=user-facing` |
| `system.enableParentClosePolicyWorker` | global | `true; classification=user-facing` |
| `system.enableReadFromCatalogArchival` | global | `false; classification=user-facing` |
| `system.enableReadFromHistoryArchival` | global | `false; classification=user-facing` |
| `system.enableReadFromSecondaryCatalog` | namespace | `false; classification=user-facing` |
| `system.enableRingpopTLS` | global | `false; classification=user-facing` |
| `system.enableSendTargetVersionChanged` | namespace | `true; classification=user-facing` |
| `system.enableSuggestCaNOnNewTargetVersion` | namespace | `false; classification=user-facing` |
| `system.enableWorkflowEagerDispatchCheck` | namespace | `false; classification=user-facing` |
| `system.forceBridgeEndpointRefreshOnRead` | global | `false; classification=user-facing` |
| `system.forceIndexedAttributesCacheRefreshOnRead` | global | `false; classification=user-facing` |
| `system.forceNamespaceSelectedAPIAutoForwarding` | namespace | `false; classification=user-facing` |
| `system.healthCheckHistoryGRPCSettings` | global | `health.Settings{}; classification=user-facing` |
| `system.historyArchivalState` | global | `""; classification=user-facing` |
| `system.historyHealthSignalLatencyWindowCount` | global | `10; classification=user-facing` |
| `system.historyHealthSignalLatencyWindowSize` | global | `5*1s; classification=user-facing` |
| `system.historyHealthSignalMetricsEnabled` | global | `true; classification=user-facing` |
| `system.historyHealthSignalPercentileLatencySettings` | global | `LatencyHealthChecksPerPercentile{}; classification=user-facing` |
| `system.historyHealthSignalUsePercentiles` | global | `false; classification=user-facing` |
| `system.logAllReqErrors` | namespace | `false; classification=operational-tuning` |
| `system.maxCallbacksPerWorkflow` | namespace | `32; classification=user-facing` |
| `system.maxServiceErrorMessageLength` | global | `4000; classification=user-facing` |
| `system.namespaceCacheRefreshInterval` | global | `2*1s; classification=user-facing` |
| `system.namespaceMinRetentionGlobal` | global | `24*1h; classification=user-facing` |
| `system.namespaceMinRetentionLocal` | global | `1h; classification=user-facing` |
| `system.namespaceReplicationTransportMode` | global | `convertStringEnum([]string{NamespaceReplicationTransportModeLegacy, NamespaceReplicationTransportModeShadow, NamespaceReplicationTransportModeCHASM}); classification=user-facing` |
| `system.numConsecutiveWorkflowTaskProblemsToTriggerIndexedAttribute` | namespace | `5; classification=user-facing` |
| `system.operatorRPSRatio` | global | `0.2; classification=user-facing` |
| `system.persistenceHealthSignalAggregationEnabled` | global | `true; classification=user-facing` |
| `system.persistenceHealthSignalBufferSize` | global | `5000; classification=user-facing` |
| `system.persistenceHealthSignalLatencyWindowCount` | global | `10; classification=user-facing` |
| `system.persistenceHealthSignalLatencyWindowSize` | global | `5*1s; classification=user-facing` |
| `system.persistenceHealthSignalMetricsEnabled` | global | `true; classification=user-facing` |
| `system.persistenceHealthSignalPercentileLatencySettings` | global | `LatencyHealthChecksPerPercentile{}; classification=user-facing` |
| `system.persistenceHealthSignalPercentilesEnabled` | global | `false; classification=user-facing` |
| `system.persistenceHealthSignalWindowSize` | global | `10*1s; classification=user-facing` |
| `system.persistenceQPSBurstRatio` | global | `1.0; classification=user-facing` |
| `system.pollWaitForNamespaceRateLimitToken` | namespace | `false; classification=user-facing` |
| `system.refreshBridgeEndpointsLongPollTimeout` | global | `5*1m; classification=user-facing` |
| `system.refreshBridgeEndpointsMinWait` | global | `1*1s; classification=user-facing` |
| `system.retryUnboundedOnSystemResourceExhausted` | global | `false; classification=operational-tuning` |
| `system.ringpopApproximateMaxPropagationTime` | global | `3*1s; classification=user-facing` |
| `system.ringpopReplicaPoints` | global | `100; classification=operational-tuning` |
| `system.secondaryCatalogWritingMode` | global | `convertStringEnum([]string{"off", "on", "dual"}); classification=user-facing` |
| `system.suppressErrorSetSystemIndexedAttribute` | namespace | `false; classification=user-facing` |
| `system.timeSkippingMaxAccumulatedDuration` | global | `10*365*24*1h; classification=user-facing` |
| `system.timeSkippingMaxSkipPerSession` | namespace | `200; classification=user-facing` |
| `system.transactionSizeLimit` | global | `primitives.DefaultTransactionSizeLimit; classification=user-facing` |
| `system.useRevisionNumberForWorkerVersioning` | namespace | `true; classification=user-facing` |
| `system.workerCommandsDispatchTimeout` | global | `5*1s*debug.TimeoutMultiplier; classification=user-facing` |
| `system.workerCommandsMaxAttempts` | global | `30; classification=user-facing` |
| `system.workflowTimeSkippingEnabled` | namespace | `false; classification=user-facing` |
| `worker.ESProcessorAckTimeout` | global | `30*1s; classification=user-facing` |
| `worker.ESProcessorBulkActions` | global | `500; classification=user-facing` |
| `worker.ESProcessorBulkSize` | global | `16*1024*1024; classification=user-facing` |
| `worker.ESProcessorFlushInterval` | global | `1*1s; classification=user-facing` |
| `worker.ESProcessorNumOfWorkers` | global | `2; classification=user-facing` |
| `worker.ParentCloseMaxConcurrentActivityExecutionSize` | global | `1000; classification=user-facing` |
| `worker.ParentCloseMaxConcurrentActivityTaskPollers` | global | `4; classification=user-facing` |
| `worker.ParentCloseMaxConcurrentWorkflowTaskExecutionSize` | global | `1000; classification=user-facing` |
| `worker.ParentCloseMaxConcurrentWorkflowTaskPollers` | global | `4; classification=user-facing` |
| `worker.ScannerMaxConcurrentActivityExecutionSize` | global | `10; classification=user-facing` |
| `worker.ScannerMaxConcurrentActivityTaskPollers` | global | `8; classification=user-facing` |
| `worker.ScannerMaxConcurrentWorkflowTaskExecutionSize` | global | `10; classification=user-facing` |
| `worker.ScannerMaxConcurrentWorkflowTaskPollers` | global | `8; classification=user-facing` |
| `worker.adminBatcherGlobalRPS` | global | `0; classification=user-facing` |
| `worker.adminBatcherHostRPS` | global | `100; classification=user-facing` |
| `worker.affinityCacheSize` | global | `0; classification=user-facing` |
| `worker.batcherConcurrency` | namespace | `5; classification=user-facing` |
| `worker.batcherRPS` | namespace | `50; classification=user-facing` |
| `worker.buildIdScavengerCatalogRPS` | global | `1.0; classification=user-facing` |
| `worker.buildIdScavengerEnabled` | global | `false; classification=user-facing` |
| `worker.deleteNamespaceActivityLimitsConfig` | global | `sdkworker.Options{}; classification=user-facing` |
| `worker.enableHistoryRateLimiter` | global | `false; classification=user-facing` |
| `worker.enableNamespaceBatcher` | namespace | `true; classification=user-facing` |
| `worker.enableScheduler` | namespace | `true; classification=user-facing` |
| `worker.executionDataDurationBuffer` | global | `1h*24*90; classification=user-facing` |
| `worker.executionEnableHistoryEventIdValidator` | global | `true; classification=user-facing` |
| `worker.executionScannerPerHostQPS` | global | `10; classification=user-facing` |
| `worker.executionScannerPerShardQPS` | global | `1; classification=user-facing` |
| `worker.executionScannerWorkerCount` | global | `8; classification=user-facing` |
| `worker.executionsScannerEnabled` | global | `false; classification=user-facing` |
| `worker.generateMigrationTaskViaFrontend` | global | `false; classification=user-facing` |
| `worker.historyScannerDataMinAge` | global | `60*24*1h; classification=user-facing` |
| `worker.historyScannerEnabled` | global | `true; classification=user-facing` |
| `worker.historyScannerVerifyRetention` | global | `true; classification=user-facing` |
| `worker.indexerConcurrency` | global | `100; classification=user-facing` |
| `worker.perNamespaceWorkerCount` | namespace | `1; classification=user-facing` |
| `worker.perNamespaceWorkerOptions` | namespace | `sdkworker.Options{}; classification=user-facing` |
| `worker.perNamespaceWorkerStartRate` | global | `10.0; classification=user-facing` |
| `worker.persistenceDynamicRateLimitingParams` | global | `DefaultDynamicRateLimitingParams; classification=user-facing` |
| `worker.persistenceGlobalMaxQPS` | global | `0; classification=user-facing` |
| `worker.persistenceGlobalNamespaceMaxQPS` | namespace | `0; classification=user-facing` |
| `worker.persistenceMaxQPS` | global | `500; classification=user-facing` |
| `worker.persistenceNamespaceMaxQPS` | namespace | `0; classification=user-facing` |
| `worker.protectedNamespaces` | global | `([]string)(nil); classification=user-facing` |
| `worker.reactivationSignalDedupCacheMaxSize` | global | `10000; classification=user-facing` |
| `worker.removableBuildIdDurationSinceDefault` | global | `1h; classification=user-facing` |
| `worker.scannerPersistenceMaxQPS` | global | `100; classification=user-facing` |
| `worker.scheduleInvariantsScannerOptions` | global | `DefaultScheduleInvariantsScannerParams; classification=user-facing` |
| `worker.schedulerLocalActivitySleepLimit` | namespace | `5*1s; classification=user-facing` |
| `worker.schedulerNamespaceStartWorkflowRPS` | namespace | `30.0; classification=user-facing` |
| `worker.schedulerV1VersionCeiling` | namespace | `-1; classification=user-facing` |
| `worker.schedulerV1VersionOverride` | namespace | `-1; classification=user-facing` |
| `worker.taskQueueScannerEnabled` | global | `true; classification=user-facing` |
| `worker.throttledLogRPS` | global | `20; classification=user-facing` |
<!-- END GENERATED A.1 DYNAMIC CONFIG -->
## Appendix B. Timeouts, Retries and Policies

**Workflow timeouts.** Execution timeout (whole chain including retries and rollovers): default unlimited (no timeout). Run timeout (one run): default equal to the execution timeout. Workflow task timeout: default 10 seconds, maximum 120 seconds; zero or unset uses 10 seconds. A failed or timed-out workflow task retries with exponential backoff capped at 10 minutes. Start delay applies only to the initial run; a signal-or-start or update-or-start during the delay bypasses it.

**Activity timeouts.** Schedule-to-start (default unlimited, non-retryable by design), start-to-close (default equal to schedule-to-close when only schedule-to-close is set), schedule-to-close (default unlimited), heartbeat (default none). At least one of start-to-close and schedule-to-close is required, otherwise the schedule command fails. Timeout failures are retryable unless the timeout is schedule-to-start or the retry policy is exhausted; the timeout kind is carried in the failure.

**Retry policy (activities, optional for workflows).** `initial_interval` default 1 second, `backoff_coefficient` default 2.0, `maximum_interval` default 100 times the initial interval, `maximum_attempts` default 0 (unlimited), `non_retryable_error_types` default empty. Workflows have no retry policy unless one is set; a workflow retry starts a new run after a failure or timeout (not cancellation or termination). Errors can carry a `next_retry_delay` that overrides the computed interval. Retry states: in progress, non-retryable failure, timeout, maximum attempts reached, retry policy not set, internal server error, cancel requested. An expected-category application error still follows the retry policy but is not counted as an error in metrics or error logs.

**ID policies.** Reuse policy: `allow_duplicate` (default), `allow_duplicate_failed_only`, `reject_duplicate`, `terminate_if_running`. Conflict policy for a running workflow: `fail` (default), `use_existing`, `terminate_existing`. Reuse checks only retained executions: after retention removes a closed execution its ID can be reused. Child workflow ID reuse defaults to `allow_duplicate`. Direct Activities: reuse `allow_duplicate` (default), `allow_duplicate_failed_only`, `reject_duplicate`; conflict `fail` (default) or `use_existing`. Direct bridge calls: reuse `allow_duplicate` (default) or `reject_duplicate`; conflict `fail` (default), `use_existing`, `terminate_existing`. The Go SDK client option `ErrorWhenAlreadyStarted` defaults to false: starting an existing execution returns a handle instead of an error unless the option is set.

**Cancellation types.** Activities: `try_cancel` (default), `wait_cancellation_completed`, `abandon`. Child workflows: `abandon`, `try_cancel`, `wait_cancellation_completed`, `wait_cancellation_requested`. Parent close policy for children: `terminate` (default), `request_cancel`, `abandon`. Activity request-cancel is delivered at most once per activity. A cancellation cause is the first cause set on a canceled context and is not overwritten; a cause passed to a cancel request is inherited by child/external cancellation requests with an empty explicit reason; client/external reasons appear as the canceled error cause, and no reason gives `ErrCanceled`. Cancellation and termination can target a run ID or a chain's first execution run ID (first-run targeting ignores run ID and fails if the running execution is not in that chain).

**Messages.** Update stages are `admitted`, `accepted` and `completed`; the standard wait options are `accepted` and `completed` (protocol persistence can carry `admitted` for reset and replication). Updates are deduplicated by update ID within a run, not across rollover. Update-or-start is not atomic; see section 7.6. Query reject conditions: `not_open`, `not_completed_cleanly`. Queries use server-managed consistency: direct dispatch only when the workflow has completed a workflow task and (namespace inactive, workflow closed, or no pending/started workflow task), otherwise buffer up to the default 1 query per workflow and return `ResourceExhausted` when exceeded; reject fast when the workflow task attempt is in a failed state and reject closed-before-first-task workflows. There is no client-selectable consistency mode.

**Reset.** Choose an event after `WorkflowTaskStarted`; valid reset points are `WorkflowTaskStarted`, `WorkflowTaskCompleted`, `WorkflowTaskTimedOut` and `WorkflowTaskFailed`. History is copied up to and including the reset point. Re-apply types: `all`, `signal`, `none`; exclusion list: `all`, `signal`, `update`. Batch reset types: `first_workflow_task`, `last_workflow_task`, `last_rollover`, `build` (with an optional build ID for the build type). Reset can run a build override atomically after the reset (W25). Reset does not restore external side effects.

**Build override behaviors.** `pinned`, `one_time` (move to the named build until the next workflow task completes there), `following`, and `unspecified` to clear. Workflow behavior default is `pinned`, `following`, or `unspecified`; a versioned workflow with unspecified behavior must be given one at registration or by the worker default.

**Release builds.** Status values: inactive (polled but never active), active (current or ramping), draining (stopped being current/ramping with open pinned executions; status is refreshed periodically and `last_checked_time` updates each refresh), drained. Ramping percentage is 0 to 100, and 100 does not make a build current. Setting a current or ramping build fails if the build has no pollers or its expected task queues are not polled, unless overridden by `--allow-no-pollers`, `--ignore-missing-task-queues` or `--unversioned`. A build can be deleted only when it is not current or ramping, has no active pollers, and is not draining; `--skip-drainage` ignores only the drainage requirement. A release can be deleted only when it has no builds. Maximum 100 builds per release by default.

**Failures.** Every failure carries a message, optional stack trace, source and cause chain; failures can be encoded to hide common attributes (message and stack trace moved into an encoded payload). Activity task failure causes are `PayloadsTooLarge`, `OffloadFailure` and `ActivityWorkerUnhandledFailure`; child-start failure causes include `WorkflowAlreadyExists`, `NamespaceNotFound` and `InvalidVersioningOverride`; signal-external failures include `ExternalWorkflowExecutionNotFound`, `NamespaceNotFound` and `SignalCountLimitExceeded`; resource exhaustion includes `BandwidthLimit`, `CallerRpsLimit` and `ShardPersistenceLimit` in addition to the causes in Appendix D. Workflow task failure cause `WorkflowPauseRequestedBeforeTaskStarted` is recorded when a pause arrives for a scheduled but unstarted task; the fresh task is created immediately on unpause. Typed errors carried through history: `ApplicationError` (type, message, details, `non_retryable`, `next_retry_delay`, category normal or expected), `CanceledError`, `TerminatedError`, `TimeoutError` (kind: start-to-close, schedule-to-start, schedule-to-close, heartbeat; carries last heartbeat details), `ServerError`, `ActivityError` (activity ID and type, identity, retry state, scheduled and started event IDs), `ChildWorkflowError`, `BridgeCallError` (endpoint, service, call, operation token, scheduled event ID, non-retryable flag, bridge error code), `BridgeHandlerError`. In Go an activity or child workflow error nests its cause; a child workflow execution error is called `ChildWorkflowError` in Chronos for consistency.

**Bridge calls.** Timeouts: schedule-to-close maximum default unlimited (`0`, configurable; the managed reference service caps it at 60 days), schedule-to-start (zero means none), start-to-close for asynchronous handlers (zero means none); synchronous handlers must answer within 10 seconds. Limits: request timeout 10s; minimum remaining request timeout 1.5s; minimum remaining dispatch timeout 1s; 30 concurrent operations per workflow; service/operation names 1,000 bytes; operation token 4,096 bytes; headers 8,192 bytes total; retry starts at 1s and caps at 1h with no expiration; cancel-request completion events recorded by default. Retries are built in and not caller-customizable. Retryable errors: `ResourceExhausted`, `Internal`, `Unavailable`, timeouts, unknown; non-retryable: `BadRequest`, `Unauthenticated`, `Unauthorized`, `NotFound`, `NotImplemented`, `UnsuccessfulOperationError`, non-retryable application failure. Circuit breaker per caller namespace and endpoint: 5 consecutive retryable errors open it for 60 seconds, then one probe, success closes, failure reopens for 60 seconds. Delivery is at-least-once; exactly-once through handler ID reuse with `reject_duplicate`. Bridge operation handlers (T35) have a 10-second deadline, at most one async backing (workflow, update, update-or-start or Direct Activity) per invocation and any number of synchronous queries/signals within the deadline, subject to one signal per invocation through the bridge-aware workflow client; query-backed sync operations require reference server 1.33.0, update backing requires 1.32.0, update cancellation returns `NOT_IMPLEMENTED`, and handler validation errors return retryable `INTERNAL`. Direct call completion callbacks (T31) of kind `bridgeHandler` have a 10-second handler deadline (T36), return an empty acknowledgement with no value, retry without a fixed attempt limit until success, non-retryable error or retention, and have state `Standby`, `Scheduled` or `BackingOff`; source context is at most 1 MiB per callback and 2 MiB across callbacks on one execution; the handler runs in the same namespace as target task queue/service/operation only. Reference SDK exposure for the callback feature is Python 1.38.0+, TypeScript 1.28.0+ and .NET 1.23.0+; Chronos requires Go (extension) and TypeScript support and records the reference Go/Java omission in `docs/PARITY_AUDIT.md`.

**Event groups (W32).** Explicit group IDs must be nonempty and are stored verbatim without codec encoding; labels are JSON string payloads passed through the workflow codec with decoded text limited to 400 bytes by default. Context and per-command groups merge additively and collapse duplicate IDs to the first seen; nested scopes do not mutate parents. Update handlers receive an implicit `inbound-update:<updateID>` group that replaces ambient explicit groups; blank update IDs fail the workflow task. Inbound event markers may reference only WorkflowExecutionStarted or WorkflowExecutionSignaled events. Markers are attached to command and event envelopes, not a separate event type, and are read-only during query/validator/effect-callback execution.

**Signal-or-start from workflow (W33).** The Go workflow API takes a nonempty target workflow ID; task queue defaults to the caller's, reuse policy defaults to `allow_duplicate`, conflict policy defaults to `use_existing` and cannot combine with `terminate_if_running`; options cover timeouts, retry policy, cron, annotations, typed indexed attributes, priority, build override, start delay, static summary/details and propagated headers. It is gated by `history.enableSignalOrStartFromWorkflow` (default false); incoming signal request IDs are tracked for request-ID links only when `history.enableSignalBacklinks` is true (default false; requires the new workflow state machine and full-fleet upgrade).

**Cron.** Standard five-field cron expressions plus `@every <duration>` and the usual `@hourly`, `@daily` style aliases, with an optional time zone prefix. Cron on start cannot be combined with start delay. A cron-started execution's execution time is its actual start, and rollover from a cron run starts the next cron run after backoff.

**Activity rules (W28).** Rule IDs are unique per namespace and at most the identifier limit; create rejects duplicate IDs or exceeding the default 10-rule limit with `InvalidArgument` after evicting the oldest expired rule when possible. Expired rules are ignored for matching. The workflow filter supports only `WorkflowType`, `WorkflowId`, `StartTime` and `ExecutionStatus`; the activity predicate supports `ActivityType`, `ActivityId`, `ActivityState` (aliases `ActivityStatus` with `Scheduled`/`Started`/`Paused`), `Attempts` (alias `ActivityAttempt`), `BackoffInterval` (integer seconds, false for attempt < 2), `LastFailure` (`contains` only), `TaskQueue` and `StartedTime` (RFC 3339 comparisons, `BETWEEN`, `NOT BETWEEN`), with `AND`, `OR`, parentheses and comparisons `=`, `!=`, `>`, `>=`, `<`, `<=`; `NOT`, `IS` and functions are unsupported. Matching pauses the activity with `PauseInfo` source rule and no history event. `force_scan` scans matching running workflows asynchronously; `TriggerActivityRule` performs an immediate synchronous evaluation and returns the affected count (the reference server leaves its workflow-rule trigger method unimplemented and `force_scan` as audit metadata only; Chronos implements both).

**Virtual time (W29).** Config fields: `enabled`, `fast_forward_config{id, duration, enable_fast_forward_propagation}`, `disable_propagation`, `max_session_skip_count` (zero uses server default 200). A fast-forward requires a non-empty ID and positive duration below the 10-year accumulated cap and cannot be set while `enabled` is false; reaching the target completes the fast-forward and disables skipping. Skipping advances only idle, running, unpaused executions to the earliest future timer, activity retry, workflow backoff, run/execution timeout, internal component timer or fast-forward target; due tasks block skipping; no pending workflow task, activity (except future retry backoff), bridge call, child workflow, external signal/cancel or internal component operation may remain. Each skip appends `ExecutionVirtualTimeTransitioned` (target time, disabled-after-fast-forward, wall-clock time). The run chain shares initial skipped duration, fast-forward target and initial skip count; children and scheduled workflows inherit virtual start time and enabled unless propagation is disabled; fast-forward propagation requires `enable_fast_forward_propagation`. Options updates replace the config as a whole and recalculate the target from current virtual time; `PollWorkflowVirtualTime` long-polls by fast-forward ID returning `POLL_TIMEOUT`, `COMPLETED`, `FAILED` (with reason: ID mismatch, reset/replaced target, execution ended, skipping disabled) or `INCOMPLETE` plus current fast-forward info. Schedules apply config via full-replacement patch and report virtual-time info in describe; schedules require a bounded fast-forward and workflow-backed schedules are rejected. Defaults: workflow flag false, schedule flag false, 200 skips per session, 10 years accumulated cap. The Go `virtualtime` package provides workflow and schedule fast-forward, polling, current-time and info helpers; duration 0 means unbounded only for workflows, schedule fast-forward requires a positive duration, and `FastForwardInterruptedError` reports a workflow ending or schedule end time before the target.

**Host sessions (A14).** `CreationTimeout` and `ExecutionTimeout` are required with no default; `HeartbeatTimeout` defaults to 20 seconds; heartbeat interval is capped at 10 seconds; the default concurrent session execution size is 1,000; failure uses `session.ErrFailed`.

**Update completion callbacks (W30).** `UpdateWorkflow` request fields: `request_id` (required when `completion_callbacks` is non-empty), `completion_callbacks`, `links`, and propagated bridge serialization context. Allowed workflow callback kinds default to `[bridge]`; capability `update_completion_callbacks` requires the callback subsystem and `history.enableUpdateCallbacks` (default false). When disabled, new callbacks are not registered but existing callbacks still process and fire; callbacks not attachable to an internal component are dropped. Callbacks attach at update acceptance or attachment event with event time and event-type/ID reference; a reused request ID is a no-op; the attachment records the callback attachment event reference and mirrors the request ID when mirroring is enabled; links carried on Bridge completion callbacks are promoted onto the `UpdateAccepted` event, while request-level links are deduplicated against callback links, validated and stored in the accepted request. Rejection stores the rejection failure and fires callbacks; completion fires callbacks for the terminal success/failure outcome; rollover/retry/cron rollover calls `ProcessAllUpdateCloseCallbacks` (workflow-level callbacks inherit to the new run, update callbacks fire on the old run); normal close calls `ProcessCloseCallbacks` for workflow-level and update-level standby callbacks. Callback completion links reference the attachment event through a request-ID reference. Aggregate validation covers pending and in-flight update callbacks (default 32 per workflow, 2 MiB total, URL 1,000 bytes, headers 8 KiB total); an already completed update returns its outcome synchronously and attaches nothing. Public Go SDK update callback support is a Chronos extension.

**Namespace restore (N09).** `SoftDeleteNamespace` requires flag `frontend.enableNamespaceSoftDelete` (default false); only `registered` namespaces may be soft-deleted, the system namespace is rejected, transitions during `handover` are rejected, calls on already `soft_deleted` namespaces are idempotent and re-replicate, a running restore is marked failed with close time, and the update replicates normally except that when a running restore exists and the namespace is active on another cluster the call forwards to that active cluster (a forwarded call that still sees the namespace active elsewhere returns `Unavailable` to retry). Active executions stop, queues discard non-exempt tasks, pollers cancel, and no history/catalog/schedule/namespace data is deleted. `RestoreNamespace` accepts `soft_deleted` or `registered` (not system), requires the active cluster (`NamespaceNotActive` otherwise), validates every replication peer (missing/deleted -> `FailedPrecondition`, other errors -> `Unavailable`), writes `registered` plus a running restore record (random UUID, host cluster, start time, restore config version) in one update, is idempotent for a same-cluster running restore, replaces an orphaned running restore after failover, waits for cluster convergence (state registered and config version at least restore version) polling every 200ms up to 5s (`frontend.namespaceRestoreConvergenceWait`) then returns `Unavailable`, and starts system job `chronos-system/restore-namespace/<namespaceID>/<restoreID>` with conflict policy `use_existing`. The restore job lists executions in pages of 1,000, refreshes each on every cluster (active first) at 100 requests/second and concurrency 20, checkpoints with a 1-minute heartbeat timeout and a heartbeat every 15 seconds (`refreshHeartbeatTimeout/4`) plus after each page, retries the refresh activity with 10s/1.7/5m from the last page checkpoint, retries each cluster refresh from 1s doubling to 1m (treating `NotFound` as done, skipping and counting terminal `DataLoss`/`InvalidArgument` errors, retaining other errors until resolved or stopped), stores final stats in the job annotations, and on success marks `completed`; on failover the job closes the restore `failed` on the active cluster, while a superseded or already-stopped job stops without modifying the current record; a record left `running` by a terminated/failed job is reported `failed` by describe or closed by internal `CloseNamespaceRestore`, which can close a running restore `completed` or `failed`. `DescribeNamespaceRestore` returns NotFound if never restored, forwards to host cluster or falls back to stored record, reports a non-running job with running record as `failed`, and returns `state` (`unspecified|running|completed|failed`), `host_cluster`, `start_time`, `close_time`, `run_id`, `total_execution_count`, `processed_execution_count` and `estimated_completion_time`; job progress/ETA are read from the job and extrapolated from processed rate. CLI `namespace soft-delete|restore|describe-restore` are Chronos extensions.

**Session workers (Q15).** `WorkerSessionOptions` has exactly one of single-session (non-empty stable identity; session affinity queue named after stable identity; options sent on affinity polls only, requiring an affinity poll) or multi-session (empty; affinity queue named after worker instance key; options sent on normal and affinity polls). Polls require a worker instance key; affinity queue name must follow the mode and differ from the normal queue; only release/build versioning is supported, and legacy versioning polls are rejected. Single-session binds the first workflow exclusively for the worker lifetime, including restarts with the same identity and after workflow completion; `SessionInfo{exclusive_worker, worker_queue}` is recorded on `WorkflowTaskStarted`, `inherited_session_info` is recorded on `WorkflowExecutionStarted` for a new run, and rollover/retry inherit the binding only when staying on the same task queue, not cron, not upgrade-on-rollover, and never children; history rebuild restores it on replay/reset. An exclusive binding is never replaced or moved: it is cleared only for `BoundWorkerLost` when Matching reports the bound worker unavailable (worker assigned to another workflow or no longer on the target version), and not on close, task failure, cache disable, versioning change or rebuild; a single-session workflow rejects upgrade-on-rollover with `BadRolloverAttributes`; versioning overrides must be `pinned`; queries skip single-session acquisition; single-session queues are never drained; loaded queues are limited to 1,000 per namespace cluster-wide (`matching.maxLoadedSingleSessionQueuesGlobal`, divided per node, non-positive disables). Multi-session binds an unbound workflow on its first workflow task to the worker affinity queue; non-session takeover or lost worker unbinds; a bound workflow's affinity schedule-to-start timeout equals the workflow run timeout; binding survives workflow-task failure, cache disable and state rebuild, and releases on close, versioning change, non-session takeover or worker loss; upgrade-on-rollover drops the binding; pending workflow-session activities wait for binding. Registry entry expiry or graceful `ShutdownWorker` after the final heartbeat drains a dead multi-session worker's session queue across workflow and activity kinds by unbinding each backlog task's workflow in History and dropping tasks at 100/second (`matching.sessionWorkerQueueDrainMaxRatePerSecond`) until empty then unloading, while new affinity-queue tasks get `AffinityWorkerUnavailable`; the drain stops early on queue unload/close or `NamespaceNotActive`, and a failed or interrupted drain is not retried so remaining tasks wait for their workflow run timeout (reference known limitation). Scheduling workflow-session activity placement requires equal activity/workflow task queues and a bound workflow when the task completes (`BadScheduleActivityAttributes` otherwise); an already-scheduled activity whose workflow becomes unbound waits without dispatch; a binding change reschedules a pending unstarted workflow task and ready workflow-session activities only; option updates preserve placement; a regular activity scheduled on the workflow task queue while the workflow is bound to a single-session worker must use workflow-session placement, while regular activities on other queues keep normal routing. Reference Go SDK lacks this server session-worker surface; Chronos adds the SDK extension.

**Completion pagination, speculative tasks and early heartbeat (Q16, Q17, W31).** Pagination: 0-indexed `page_number`, `intermediate_page` true for non-final pages, final page number equals the count of intermediate pages; intermediate pages require at least one command, are buffered, return empty and do not consume the task attempt, duplicate pages are ignored, and the final page merges pages `0..N-1` in order before its commands. Page numbers must be `>= 0` and `< 1,024`; missing/gap/wrong task/attempt/version/lost buffer returns transient typed `CompletionBufferLost` (detail `WorkflowTaskCompletionBufferLostFailure`) without consuming an event or attempt. Disabled flag rejects paginated requests with `FailedPrecondition`. Limits: per-workflow 40 MiB (0 disables, exposed as namespace completion limit), process 1 GiB (0 disables), namespace share 0.5, admission ratio 0.75 (outside `(0,1]` treated as 1); per-workflow overflow clears the buffer, fails the task with `RequestTooLarge` and terminates the workflow on attempt 1, while on attempt greater than 1 the server returns `InvalidArgument` without recording failure or termination and the task times out; the SDK proactively sends a task failure with `RequestTooLarge` when command bytes exceed the advertised limit, only on attempt 1 (later attempts time out). SDK page cap 3.5 MiB (command body sum only; messages/metadata/other fields on final page), at most 3 concurrent intermediate pages, no paging for zero commands or a single command above cap, intermediate pages concurrent then final; `CompletionBufferLost` resends from page 0 with 100ms doubling to 5s (gRPC interceptor does not retry it). Speculative task: exists in memory without persisted Scheduled/Started, created by update to idle workflow, dispatched directly, in-memory schedule-to-start timeout 5s on normal/session queues and the affinity queue schedule-to-start timeout on affinity queues, and in-memory start-to-close timeout equal to the workflow task timeout (default 10s, increased on later attempts by workflow task retry backoff); converts to normal when dirty or completion has commands/force-new/heartbeat; may discard without `WorkflowTaskCompleted` when no commands, no force-new, and only update rejection messages, subject to interleaved-event rules (without capability, no interleaved events beyond last completed started event + 2; with capability, commit when extra events exceed default 10 `discardSpeculativeWorkflowTaskMaximumEventsCount`). Discard returns `reset_history_event_id` = last completed workflow task started event ID; Go SDK advertises the discard capability; history shows transient/speculative events unless `history.sendTransientOrSpeculativeWorkflowTaskEvents` default true is disabled; transient task attempt > 1 scheduled event ID is ahead of next durable event ID; speculative state and session binding commit in the started-event transaction when dirty or bound. Early heartbeat: one best-effort notification per started task for the first eligible buffered input (or first admitted update with no prior buffered input/pending outgoing updates); eligible events are workflow signaled, external workflow signaled, signal-external failed, cancel requested, external cancel requested, request-cancel-external failed, timer fired, child started/start-failed/completed/failed/timed-out/canceled/terminated (starting a child is not eligible), bridge call started/completed/failed/timed-out/canceled/cancel-request-completed/cancel-request-failed, activity completed/failed/timed-out/canceled; rollout percentage default 0 stable hash of namespace and workflow ID (0 none, 100 all); dispatch timeout default 600ms; worker advertises capability and control queue; server sends `EarlyHeartbeat` command with task token and execution; result is `ACCEPTED` or `TASK_TOKEN_MISMATCH` with current task token; completion carries `early_heartbeat_triggered=true` with force-create-new to record heartbeat source; unsupported workers no-op. Reference Go SDK lacks early-heartbeat handling; Chronos implements it.

**Poller scaling, automatic enrollment and poller groups (Q18).** Namespace capability poller autoscaling is always true; automatic enrollment follows `frontend.pollerAutoscalingAutoEnroll` default false. SDK resolves namespace capabilities at start: supports server scaling decisions, and if auto-enroll applies to a poller type left at default (neither fixed count nor explicit behavior) for workflow/activity/bridge workers, enrolls autoscaling initial 5, min 1, max 100 (host-session activity worker adopts activity behavior while session-creation worker stays fixed single-poller). Poll responses may carry `PollerScalingDecision{poll_request_delta_suggestion}`: scale down `-1` when poll wait >= 5s (`matching.pollerScalingWaitTime`) and the task is not from the database backlog (checked before and not subject to the decision rate limit); otherwise hold when scale-up decisions are rate-limited to 10 decisions/second per poller per physical queue manager (`matching.pollerScalingDecisionsPerSecond`) or queue rate limiting is active; scale up `+1` when delay signal exceeds 200ms (`matching.pollerScalingMinimumBacklog`) or add-to-dispatch ratio exceeds 1.05 (`matching.pollerScalingTaskAddToDispatchRatio`), ratio rule for partition-less/root queues only; with signals v2 enabled (default) delay uses dispatch latency from create time and ratio uses sync-match rate; decision metrics default true emit `scale_up|scale_down|hold` and reasons `idle|delay|ratio|rate_limited|task_queue_rate_limited`. Poll requests report `PollerPoolInfo{TargetPollers}` and wire field `poller_group_id`; worker heartbeats report per-poller-type `WorkerPollerInfo{current_pollers, target_pollers, last_successful_poll_time, is_autoscaling}`. Poll responses and namespace describe may carry `PollerGroupsInfo{version, poller_groups[{id, weight}]}` (deprecated repeated `poller_group_infos`); SDK applies only versions greater than current, keeps at least one pending poll per advertised group including weight 0, distributes remaining polls by weight, and tags polls with wire field `poller_group_id`; server routes by group ID in routing key. Reference server does not populate poller groups (empty by default); Chronos implements the weighted contract in the SDK and group routing.

---

## Appendix C. Event Catalog

Every event has `event_id`, `event_time`, `event_type`, `version` and `task_id`, and may carry `event_group_markers` (explicit label, inbound event reference or inbound update reference), links, user metadata and the server-computed principal (type, name, optional opaque `auth_context`). Section 5 abbreviates names by group; the full name adds the group prefix (`ExecutionStarted` is the workflow event, `ChildStarted` is `ChildWorkflowStarted`, and so on). Implement all of these.

| Event | Key attributes |
| --- | --- |
| ExecutionStarted | workflow\_type, task\_queue, input, execution, run and task timeouts, attempt, retry\_policy, cron\_schedule, first\_task\_backoff, parent (namespace, workflow\_id, run\_id, initiated\_event\_id), root execution, continued\_from\_run\_id, original and first run IDs, annotations, indexed\_attributes, header, identity, inherited build, build override, priority, completion callbacks, links, user\_metadata, virtual\_time\_config, virtual\_time\_state\_propagation (initial skipped duration, fast-forward target time, initial skip count), propagated bridge serialization context |
| ExecutionCompleted | result, workflow\_task\_completed\_event\_id, new\_run\_id |
| ExecutionFailed | failure, retry\_state, workflow\_task\_completed\_event\_id, new\_run\_id |
| ExecutionTimedOut | retry\_state, new\_run\_id |
| ExecutionCancelRequested | cause/reason, external\_initiated\_event\_id, external execution, identity |
| ExecutionCanceled | details, workflow\_task\_completed\_event\_id |
| ExecutionTerminated | reason, details, identity; termination may target first execution run ID |
| ExecutionRolledOver | new\_run\_id, workflow\_type, task\_queue, input, timeouts, backoff\_start\_interval, initiator (workflow, retry, cron), failure, last\_completion\_result, header, annotations, indexed\_attributes, inherit\_build, initial behavior |
| ExecutionSignaled | signal\_name, input, identity, header, external execution, skip\_generate\_workflow\_task, links |
| ExecutionPaused, ExecutionUnpaused | identity, reason, request\_id |
| ExecutionOptionsUpdated | build\_override (behavior, release, build) or unset\_build\_override flag, priority, attached\_request\_id, attached\_completion\_callbacks, virtual\_time\_config, virtual\_time\_config\_updated, identity |
| ExecutionVirtualTimeTransitioned | target\_time, disabled\_after\_fast\_forward, wall\_clock\_time (event type number 60; appended for each virtual-time skip) |
| AnnotationsModified | upserted annotations; an empty payload value deletes the key |
| IndexedAttributesUpserted | indexed\_attributes, workflow\_task\_completed\_event\_id |
| UpdateAdmitted | request (including request ID, completion callbacks, links and propagated bridge serialization context), origin (reapplied by reset or replication) |
| UpdateAccepted | protocol\_instance\_id, accepted\_request\_message\_id, sequencing event ID, request (including completion callbacks, links and propagated bridge serialization context), callback attachment event reference |
| UpdateCompleted | meta (update ID, identity), accepted\_event\_id, outcome (success or failure); attached update completion callbacks fire on the terminal outcome |
| WorkflowTaskScheduled | task\_queue (normal or affinity), start\_to\_close\_timeout, attempt; speculative tasks may hold this event only in memory until converted to normal |
| WorkflowTaskStarted | scheduled\_event\_id, identity, request\_id, suggest\_rollover, suggest\_rollover\_reasons, target\_build\_changed, history\_size\_bytes, build redirect counter, session\_info (`exclusive_worker`, `worker_queue` when bound to a session worker) |
| WorkflowTaskCompleted | scheduled and started IDs, identity, SDK metadata (name, version, used flags), metering, release, build, versioning behavior |
| WorkflowTaskTimedOut | scheduled and started IDs, timeout\_type, reset linkage (base\_run\_id, new\_run\_id, fork\_event\_version), cause |
| WorkflowTaskFailed | scheduled and started IDs, cause, failure, identity, reset linkage (base\_run\_id, new\_run\_id, fork\_event\_version) |
| ActivityScheduled | activity\_id, activity\_type, task\_queue, header, input, four timeouts, retry\_policy, workflow\_task\_completed\_event\_id, use\_workflow\_build, priority, user\_metadata, session\_placement (`workflow_session` or unset) |
| ActivityStarted | scheduled\_event\_id, identity, request\_id, attempt, last\_failure |
| ActivityCompleted | result, scheduled and started IDs, identity |
| ActivityFailed | failure, scheduled and started IDs, identity, retry\_state |
| ActivityTimedOut | failure, scheduled and started IDs, retry\_state |
| ActivityCancelRequested | scheduled\_event\_id, workflow\_task\_completed\_event\_id |
| ActivityCanceled | details, latest\_cancel\_requested\_event\_id, scheduled and started IDs, identity |
| ActivityPropertiesUpdated | scheduled\_event\_id, new retry policy (attempt count kept). This catalog event exists for compatibility with external property changes; normal activity pause, unpause, reset and option updates emit no history event |
| TimerStarted | timer\_id, start\_to\_fire\_timeout, workflow\_task\_completed\_event\_id, user\_metadata |
| TimerFired | timer\_id, started\_event\_id |
| TimerCanceled | timer\_id, started\_event\_id, workflow\_task\_completed\_event\_id, identity |
| ChildWorkflowStartInitiated | namespace, workflow\_id, workflow\_type, task\_queue, input, timeouts, parent\_close\_policy, control, workflow\_task\_completed\_event\_id, id\_reuse\_policy, retry\_policy, cron\_schedule, header, annotations, indexed\_attributes, inherit\_build, priority, virtual\_time\_config, virtual\_time\_state\_propagation |
| ChildWorkflowStartFailed | cause, workflow\_id, workflow\_type, initiated\_event\_id, control |
| ChildWorkflowStarted | initiated\_event\_id, execution, workflow\_type, header |
| ChildWorkflowCompleted | result, initiated and started IDs |
| ChildWorkflowFailed, ChildWorkflowTimedOut | failure, retry\_state, initiated and started IDs |
| ChildWorkflowCanceled | details, initiated and started IDs |
| ChildWorkflowTerminated | initiated and started IDs |
| ExternalCancelInitiated | namespace, execution, control, child\_workflow\_only, reason |
| ExternalCancelFailed | cause, initiated\_event\_id |
| ExternalCancelRequested | initiated\_event\_id, execution |
| ExternalSignalInitiated | namespace, execution, signal\_name, input, control, child\_workflow\_only, header |
| ExternalSignalFailed | cause, initiated\_event\_id |
| ExternalSignaled | initiated\_event\_id, execution |
| BridgeCallScheduled | endpoint, endpoint\_id, service, call, input, schedule\_to\_close\_timeout, headers, request\_id, workflow\_task\_completed\_event\_id |
| BridgeCallStarted | scheduled\_event\_id, operation\_token, request\_id |
| BridgeCallCompleted | result, scheduled and started IDs, request\_id |
| BridgeCallFailed, BridgeCallCanceled | failure, scheduled and started IDs |
| BridgeCallTimedOut | failure wrapping canceled-failure info, scheduled and started IDs |
| BridgeCallCancelRequested | scheduled\_event\_id, workflow\_task\_completed\_event\_id |
| BridgeCallCancelRequestCompleted, BridgeCallCancelRequestFailed | scheduled\_event\_id, failure |
| MarkerRecorded | marker name (`VersionGate`, `RecordedEffect`, `RefreshableEffect`, `InlineActivity`), details, header, failure |

Updates that are rejected by a validator produce no event. Activity pause, unpause, reset and option updates produce no event (state is in mutable state); activity-rule-triggered pause likewise produces no event and records a rule source in `PauseInfo`. An update request can carry completion callbacks and links (W30); the callbacks are attached at update acceptance or on attachment to an already admitted/accepted update, their attachment event reference is retained, and the completion callback's link points to that attachment event. Rejection of an update by a validator stores the rejection failure and still fires attached callbacks; workflow close/rollover fires any remaining attached callbacks. A Direct Activity (A11) has no event history: it is a mutable-state record with principal fields, pause and reset state, callbacks/links and terminal status. A Direct bridge call (T14) has no event history either; its callbacks (of kind `bridge` or `bridgeHandler`), links and states live in its record and are exposed by describe. Event group markers are attached to events generated by workflow commands and are not a standalone event type; an update handler's implicit inbound-update marker references the update ID because its acceptance event ID is not known while the task runs.

---

**Enum compatibility and legacy mappings.** `UpdateRejectedCompatibility` exists in the event-type enumeration but is never written to history: a validator rejection is returned in the update response and stored on the update record so attached callbacks fire, while history records `UpdateAdmitted`, `UpdateAccepted` and `UpdateCompleted` only. `AnnotationsModifiedExternallyCompatibility` is the compatibility enum for legacy external workflow-property modification; normal workflow commands emit `AnnotationsModified`, and execution-option changes emit `ExecutionOptionsUpdated` or rollover/start events as applicable. `ActivityPropertiesUpdated` is the compatibility catalog event for externally modified activity properties (new retry policy, attempt count kept); normal activity pause, unpause, reset and update-options emit no history event, and the compatibility value is recorded only for that external compatibility path. `ExecutionVirtualTimeTransitioned` is event type 60. The complete enum values, including reserved sentinel 0, are listed in C.1.

<!-- BEGIN GENERATED C.1 EVENT TYPES -->
### C.1 Complete event type enumeration

All 61 event-type enum values from the pinned API are listed with their Chronos event name and number. Descriptions and attributes of the events used in history are in the table above. `UpdateRejectedCompatibility` is never written to history; `AnnotationsModifiedExternallyCompatibility` and `ActivityPropertiesUpdated` are compatibility-only entries whose product behavior is described above and in section 7.15/7.16; event 60 is the virtual-time transition.

| # | Event | Note |
| --- | --- | --- |
| 0 | `Unspecified` | Reserved enum sentinel; never emitted in history. |
| 1 | `ExecutionStarted` |  |
| 2 | `ExecutionCompleted` |  |
| 3 | `ExecutionFailed` |  |
| 4 | `ExecutionTimedOut` |  |
| 5 | `WorkflowTaskScheduled` |  |
| 6 | `WorkflowTaskStarted` |  |
| 7 | `WorkflowTaskCompleted` |  |
| 8 | `WorkflowTaskTimedOut` |  |
| 9 | `WorkflowTaskFailed` |  |
| 10 | `ActivityScheduled` |  |
| 11 | `ActivityStarted` |  |
| 12 | `ActivityCompleted` |  |
| 13 | `ActivityFailed` |  |
| 14 | `ActivityTimedOut` |  |
| 15 | `ActivityCancelRequested` |  |
| 16 | `ActivityCanceled` |  |
| 17 | `TimerStarted` |  |
| 18 | `TimerFired` |  |
| 19 | `TimerCanceled` |  |
| 20 | `ExecutionCancelRequested` |  |
| 21 | `ExecutionCanceled` |  |
| 22 | `ExternalCancelInitiated` |  |
| 23 | `ExternalCancelFailed` |  |
| 24 | `ExternalCancelRequested` |  |
| 25 | `MarkerRecorded` |  |
| 26 | `ExecutionSignaled` |  |
| 27 | `ExecutionTerminated` |  |
| 28 | `ExecutionRolledOver` |  |
| 29 | `ChildWorkflowStartInitiated` |  |
| 30 | `ChildWorkflowStartFailed` |  |
| 31 | `ChildWorkflowStarted` |  |
| 32 | `ChildWorkflowCompleted` |  |
| 33 | `ChildWorkflowFailed` |  |
| 34 | `ChildWorkflowCanceled` |  |
| 35 | `ChildWorkflowTimedOut` |  |
| 36 | `ChildWorkflowTerminated` |  |
| 37 | `ExternalSignalInitiated` |  |
| 38 | `ExternalSignalFailed` |  |
| 39 | `ExternalSignaled` |  |
| 40 | `IndexedAttributesUpserted` |  |
| 41 | `UpdateAccepted` |  |
| 42 | `UpdateRejectedCompatibility` | Compatibility enum value only; validator rejections produce no event and are returned in the update response and stored on the update record so attached callbacks can fire. |
| 43 | `UpdateCompleted` |  |
| 44 | `AnnotationsModifiedExternallyCompatibility` | Compatibility enum value for legacy external workflow-property modification; normal property changes use `AnnotationsModified` and execution options updates. |
| 45 | `ActivityPropertiesUpdated` | Compatibility catalog event for external activity-property changes; normal activity pause, unpause, reset and update-options emit no history event. |
| 46 | `AnnotationsModified` |  |
| 47 | `UpdateAdmitted` |  |
| 48 | `BridgeCallScheduled` |  |
| 49 | `BridgeCallStarted` |  |
| 50 | `BridgeCallCompleted` |  |
| 51 | `BridgeCallFailed` |  |
| 52 | `BridgeCallCanceled` |  |
| 53 | `BridgeCallTimedOut` |  |
| 54 | `BridgeCallCancelRequested` |  |
| 55 | `ExecutionOptionsUpdated` |  |
| 56 | `BridgeCallCancelRequestCompleted` |  |
| 57 | `BridgeCallCancelRequestFailed` |  |
| 58 | `ExecutionPaused` |  |
| 59 | `ExecutionUnpaused` |  |
| 60 | `ExecutionVirtualTimeTransitioned` | Event type 60; appended for each virtual-time skip with target time, disabled-after-fast-forward flag and wall-clock time. |
<!-- END GENERATED C.1 EVENT TYPES -->
## Appendix D. Command Catalog and Failure Causes

### D.1 Commands

A workflow task completion carries zero or more commands. Every command may carry `event_group_markers` (plus an implicit inbound-update marker for update-handler commands); the server copies them to the resulting event. The engine validates each command.

| Command | Key attributes and rules |
| --- | --- |
| ScheduleActivity | activity\_id (unique per run), activity\_type, task\_queue, header, input, timeouts, retry\_policy, priority, use\_workflow\_build, session\_placement (`workflow_session` requires equal activity and workflow task queues, otherwise `BadScheduleActivityAttributes`). Fails if neither start-to-close nor schedule-to-close is set, the ID is a duplicate, or the input exceeds the payload limit |
| RequestCancelActivity | scheduled\_event\_id |
| StartTimer | timer\_id (unique per run), start\_to\_fire\_timeout, user\_metadata |
| CancelTimer | timer\_id |
| CompleteWorkflow | result (payload limit applies) |
| FailWorkflow | failure (size limit applies) |
| CancelWorkflow | details |
| Rollover | workflow\_type, task\_queue, input, timeouts, backoff\_start\_interval, retry\_policy, initiator, failure, last\_completion\_result, header, annotations, indexed\_attributes, inherit\_build, initial behavior. Every indexed attribute must be registered |
| StartChildWorkflow | namespace, workflow\_id, workflow\_type, task\_queue, input, timeouts, parent\_close\_policy, control, id\_reuse\_policy, retry\_policy, cron\_schedule, header, annotations, indexed\_attributes, inherit\_build, priority. A task cannot both start a child and request its cancellation |
| RequestCancelExternal | namespace, workflow\_id, run\_id, control, child\_workflow\_only, reason |
| SignalExternal | namespace, execution, signal\_name, input, control, child\_workflow\_only, header |
| RecordMarker | marker\_name (required), details, header, failure |
| UpsertIndexedAttributes | indexed\_attributes (registered, typed, within limits) |
| ModifyAnnotations | upserted annotations (size-limited); an empty payload value deletes the key; merges with existing annotations |
| UpdateResponse | carries the update protocol messages: acceptance, rejection and response, each with a message ID and sequencing event ID |
| UpdateProtocol | ordered update protocol message batch; sequencing event ID keeps update messages ordered relative to workflow commands |
| ScheduleBridgeCall | endpoint (must exist), service, call, input, schedule\_to\_close\_timeout, headers, cancellation type; pending bridge calls limited to 30 |
| RequestCancelBridgeCall | scheduled\_event\_id |

### D.2 Workflow task failure causes

The engine records `WorkflowTaskFailed` with one of these causes, retries the task, and keeps the execution open unless stated otherwise. The latest causes also feed the `ReportedProblems` indexed attribute (format `category=<category> cause=<cause>`).

- **Bad command attributes:** BadCancelTimerAttributes, BadCancelWorkflowAttributes, BadCompleteWorkflowAttributes, BadRolloverAttributes, BadFailWorkflowAttributes, BadModifyAnnotationsAttributes, BadRecordMarkerAttributes, BadRequestCancelActivityAttributes, BadRequestCancelExternalAttributes, BadRequestCancelBridgeCallAttributes, BadScheduleActivityAttributes, BadScheduleBridgeCallAttributes, BadIndexedAttributes, BadSignalInputSize, BadSignalExternalAttributes, BadStartChildAttributes, BadStartTimerAttributes, BadUpdateMessage.
- **Duplicate IDs:** ScheduleActivityDuplicateId, StartTimerDuplicateId.
- **Pending limits:** PendingActivitiesLimitExceeded (2,000), PendingChildrenLimitExceeded (2,000), PendingBridgeCallsLimitExceeded (30), PendingCancelRequestsLimitExceeded (2,000), PendingSignalsLimitExceeded (2,000).
- **Size limits:** GrpcMessageTooLarge (non-paginated completion over 4 MiB: the engine terminates the execution because replay would produce the same request), RequestTooLarge (per-workflow pagination buffer overflow clears the buffer, fails the workflow task with this cause and terminates the execution on attempt 1; on a later attempt the server returns `InvalidArgument` without recording failure or termination and the task times out. The SDK proactively sends a task failure with this cause when paginated command bytes exceed the advertised namespace completion size limit, only on attempt 1; later attempts time out), PayloadsTooLarge (the execution stays open).
- **Payload offload:** OffloadFailure (payload offload upload or download failed during task completion or execution; the task fails and retries; maps the reference external-storage failure cause `EXTERNAL_STORAGE_FAILURE`; the resulting failure has application-error type `ExternalStorageError` and the failed-task metric reason `ExternalStorageError`).
- **Workflow code and worker:** NonDeterministicError, WorkerUnhandledFailure, UnhandledCommand (events such as signals arrived while the task was closing the workflow; the engine fails the task, schedules a new one that includes the events, and rejects new signals as busy meanwhile), UnhandledUpdate (defined for completeness; the current server never fails a workflow task with this cause, because updates are rejected through their own protocol path), BadBuild (the worker’s binary/build is marked bad), Unspecified.
- **Caused by the service:** ResetWorkflow, ResetAffinityQueue (next task goes to the normal queue), FailoverCloseCommand, ForceCloseCommand, FeatureDisabled, WorkflowPauseRequestedBeforeTaskStarted (a pause requested while a workflow task is scheduled but not yet started fails that task; the task attempt is reset so unpause creates a normal immediate task).
- **Activity task failure causes:** PayloadsTooLarge, OffloadFailure, ActivityWorkerUnhandledFailure (plus the unspecified sentinel).
- **Child workflow start, cancel-external and signal-external failure causes:** WorkflowAlreadyExists, NamespaceNotFound, InvalidVersioningOverride; ExternalWorkflowExecutionNotFound, NamespaceNotFound; ExternalWorkflowExecutionNotFound, NamespaceNotFound, SignalCountLimitExceeded.
- **Complete catalog:** every enum value from the pinned API, including sentinels and these corrected additions, is listed in D.4 and D.5 below.

**Transient completion errors:** `CompletionBufferLost` (API detail `WorkflowTaskCompletionBufferLostFailure`) is returned by paginated workflow-task completion when a page is missing or gapped, the workflow task/attempt/version is wrong, or the completion buffer was lost or hit process/namespace admission/memory limits. It consumes no history event and no task attempt; the SDK resends all pages from page 0 with backoff. It is not recorded as a `WorkflowTaskFailed` event.

### D.3 Resource exhaustion causes

The gateway returns `ResourceExhausted` with one of these causes. SDKs retry automatically.

`ActionsPerSecondLimit`, `BusyWorkflow` (lock wait timed out, signal arrived while a closing task retries, or an update arrived while the workflow rolled over), `CircuitBreakerOpen`, `ConcurrentLimit` (too many concurrent requests such as polls), `OperationsLimit`, `PersistenceLimit`, `PersistenceStorageLimit`, `RequestsPerSecondLimit`, `SystemOverloaded`, `ReleaseLimits` (maximum releases per namespace or builds per release, including a 101st build when none can be garbage-collected), `BandwidthLimit`, `CallerRpsLimit`, `ShardPersistenceLimit`, `QuotaExceeded` (Chronos X14 quota), `Unspecified`. Resource-exhaustion scopes are `Namespace` and `System`. The complete cause/scope catalog with numbers is in D.5.

---

<!-- BEGIN GENERATED D.4 D.6 ENUMS AND FAILURES -->
### D.4 Complete command type enumeration

All 18 command-type enum values from the pinned API are listed with their Chronos command name and number; number 15 is not present in the pinned enum. `UpdateResponse` in D.1 is the single-message internal form of the one `UpdateProtocol` wire command type, not a separate enum value. Attribute and validation rules for the commands are in D.1.

| # | Command | Note |
| --- | --- | --- |
| 0 | `Unspecified` | Reserved enum sentinel; never emitted. |
| 1 | `ScheduleActivity` |  |
| 2 | `RequestCancelActivity` |  |
| 3 | `StartTimer` |  |
| 4 | `CompleteWorkflow` |  |
| 5 | `FailWorkflow` |  |
| 6 | `CancelTimer` |  |
| 7 | `CancelWorkflow` |  |
| 8 | `RequestCancelExternal` |  |
| 9 | `RecordMarker` |  |
| 10 | `Rollover` |  |
| 11 | `StartChildWorkflow` |  |
| 12 | `SignalExternal` |  |
| 13 | `UpsertIndexedAttributes` | Upserts registered typed indexed attributes. |
| 14 | `UpdateProtocol` | Wire protocol-message command; Chronos models its messages with the `UpdateResponse` (one acceptance, rejection or response) and `UpdateProtocol` (ordered batch) internal forms in D.1, both mapped to this single wire command type in T10. |
| 16 | `ModifyAnnotations` | Merges annotations; an empty payload value deletes the key. |
| 17 | `ScheduleBridgeCall` | Schedules a bridge operation call. |
| 18 | `RequestCancelBridgeCall` | Requests cancellation of a scheduled bridge call. |

### D.5 Complete failure-cause and resource-exhaustion catalog

Every workflow-task, activity-task, child-workflow-start, cancel-external and signal-external failure cause and every gateway resource-exhaustion cause and scope from the pinned API is listed by category, number and Chronos name. The workflow-task, activity, child-start and signal-external additions recorded as corrected in the audit are included here; the workflow-task cause `WorkflowPauseRequestedBeforeTaskStarted` is emitted when a pause is requested while a workflow task is scheduled but not yet started, and the task is recreated fresh on unpause.

| Category | # | Cause | Note |
| --- | --- | --- | --- |
| Workflow task failure cause | 0 | `Unspecified` | Reserved enum sentinel; never emitted. |
| Workflow task failure cause | 1 | `UnhandledCommand` |  |
| Workflow task failure cause | 2 | `BadScheduleActivityAttributes` |  |
| Workflow task failure cause | 3 | `BadRequestCancelActivityAttributes` |  |
| Workflow task failure cause | 4 | `BadStartTimerAttributes` |  |
| Workflow task failure cause | 5 | `BadCancelTimerAttributes` |  |
| Workflow task failure cause | 6 | `BadRecordMarkerAttributes` |  |
| Workflow task failure cause | 7 | `BadCompleteWorkflowAttributes` |  |
| Workflow task failure cause | 8 | `BadFailWorkflowAttributes` |  |
| Workflow task failure cause | 9 | `BadCancelWorkflowAttributes` |  |
| Workflow task failure cause | 10 | `BadRequestCancelExternalAttributes` |  |
| Workflow task failure cause | 11 | `BadRolloverAttributes` |  |
| Workflow task failure cause | 12 | `StartTimerDuplicateId` |  |
| Workflow task failure cause | 13 | `ResetAffinityQueue` |  |
| Workflow task failure cause | 14 | `WorkerUnhandledFailure` |  |
| Workflow task failure cause | 15 | `BadSignalExternalAttributes` |  |
| Workflow task failure cause | 16 | `BadStartChildAttributes` |  |
| Workflow task failure cause | 17 | `ForceCloseCommand` |  |
| Workflow task failure cause | 18 | `FailoverCloseCommand` |  |
| Workflow task failure cause | 19 | `BadSignalInputSize` |  |
| Workflow task failure cause | 20 | `ResetWorkflow` |  |
| Workflow task failure cause | 21 | `BadBuild` |  |
| Workflow task failure cause | 22 | `ScheduleActivityDuplicateId` |  |
| Workflow task failure cause | 23 | `BadIndexedAttributes` |  |
| Workflow task failure cause | 24 | `NonDeterministicError` |  |
| Workflow task failure cause | 25 | `BadModifyAnnotationsAttributes` |  |
| Workflow task failure cause | 26 | `PendingChildrenLimitExceeded` |  |
| Workflow task failure cause | 27 | `PendingActivitiesLimitExceeded` |  |
| Workflow task failure cause | 28 | `PendingSignalsLimitExceeded` |  |
| Workflow task failure cause | 29 | `PendingCancelRequestsLimitExceeded` |  |
| Workflow task failure cause | 30 | `BadUpdateMessage` |  |
| Workflow task failure cause | 31 | `UnhandledUpdate` |  |
| Workflow task failure cause | 32 | `BadScheduleBridgeCallAttributes` |  |
| Workflow task failure cause | 33 | `PendingBridgeCallsLimitExceeded` |  |
| Workflow task failure cause | 34 | `BadRequestCancelBridgeCallAttributes` |  |
| Workflow task failure cause | 35 | `FeatureDisabled` |  |
| Workflow task failure cause | 36 | `GrpcMessageTooLarge` |  |
| Workflow task failure cause | 37 | `PayloadsTooLarge` |  |
| Workflow task failure cause | 38 | `OffloadFailure` |  |
| Workflow task failure cause | 39 | `WorkflowPauseRequestedBeforeTaskStarted` | A pause requested while a workflow task is scheduled but not yet started fails that task; the task attempt is reset so unpause creates a normal immediate task. |
| Workflow task failure cause | 40 | `RequestTooLarge` |  |
| Activity task failure cause | 0 | `Unspecified` | Reserved enum sentinel; never emitted. |
| Activity task failure cause | 1 | `PayloadsTooLarge` | Corrected in this pass: added to the catalog. |
| Activity task failure cause | 2 | `OffloadFailure` | Corrected in this pass: added to the catalog. |
| Activity task failure cause | 3 | `ActivityWorkerUnhandledFailure` | Corrected in this pass: added to the catalog. |
| Child workflow start failure cause | 0 | `Unspecified` | Reserved enum sentinel; never emitted. |
| Child workflow start failure cause | 1 | `WorkflowAlreadyExists` | Corrected in this pass: added to the catalog. |
| Child workflow start failure cause | 2 | `NamespaceNotFound` | Corrected in this pass: added to the catalog. |
| Child workflow start failure cause | 3 | `InvalidVersioningOverride` | Child start fails when the versioning override structure is invalid. |
| Cancel-external failure cause | 0 | `Unspecified` | Reserved enum sentinel; never emitted. |
| Cancel-external failure cause | 1 | `ExternalWorkflowExecutionNotFound` | Corrected in this pass: added to the catalog. |
| Cancel-external failure cause | 2 | `NamespaceNotFound` | Corrected in this pass: added to the catalog. |
| Signal-external failure cause | 0 | `Unspecified` | Reserved enum sentinel; never emitted. |
| Signal-external failure cause | 1 | `ExternalWorkflowExecutionNotFound` | Corrected in this pass: added to the catalog. |
| Signal-external failure cause | 2 | `NamespaceNotFound` | Corrected in this pass: added to the catalog. |
| Signal-external failure cause | 3 | `SignalCountLimitExceeded` | External signal fails when the target execution signal count limit is exceeded. |
| Resource-exhaustion cause | 0 | `Unspecified` | Reserved enum sentinel; never emitted. |
| Resource-exhaustion cause | 1 | `RequestsPerSecondLimit` |  |
| Resource-exhaustion cause | 2 | `ConcurrentLimit` |  |
| Resource-exhaustion cause | 3 | `SystemOverloaded` |  |
| Resource-exhaustion cause | 4 | `PersistenceLimit` |  |
| Resource-exhaustion cause | 5 | `BusyWorkflow` |  |
| Resource-exhaustion cause | 6 | `ActionsPerSecondLimit` |  |
| Resource-exhaustion cause | 7 | `PersistenceStorageLimit` |  |
| Resource-exhaustion cause | 8 | `CircuitBreakerOpen` |  |
| Resource-exhaustion cause | 9 | `OperationsLimit` |  |
| Resource-exhaustion cause | 10 | `ReleaseLimits` |  |
| Resource-exhaustion cause | 11 | `BandwidthLimit` | Resource-exhaustion cause added in this pass. |
| Resource-exhaustion cause | 12 | `CallerRpsLimit` | Resource-exhaustion cause added in this pass. |
| Resource-exhaustion cause | 13 | `ShardPersistenceLimit` | Resource-exhaustion cause added in this pass. |
| Resource-exhaustion scope | 0 | `Unspecified` | Reserved enum sentinel; never emitted. |
| Resource-exhaustion scope | 1 | `Namespace` |  |
| Resource-exhaustion scope | 2 | `System` |  |

### D.6 Typed API error details catalog

The 20 typed error-detail messages returned alongside Connect/gRPC status errors are listed below. Each detail carries the structured fields of its message; `WorkflowTaskCompletionBufferLostFailure` is the transient pagination detail from Q16 and `MultiOperationExecutionFailure` carries per-operation failures for update-or-start.

| Error detail | Purpose |
| --- | --- |
| `NotFoundFailure` | Typed API error detail with message-specific structured fields. |
| `WorkflowExecutionAlreadyStartedFailure` | ID, namespace or execution conflict on a create/start request. |
| `NamespaceNotActiveFailure` | Namespace state, activity, availability or lookup failure. |
| `NamespaceUnavailableFailure` | Namespace state, activity, availability or lookup failure. |
| `NamespaceInvalidStateFailure` | Namespace state, activity, availability or lookup failure. |
| `NamespaceNotFoundFailure` | Namespace state, activity, availability or lookup failure. |
| `NamespaceAlreadyExistsFailure` | ID, namespace or execution conflict on a create/start request. |
| `ClientVersionNotSupportedFailure` | Typed API error detail with message-specific structured fields. |
| `ServerVersionNotSupportedFailure` | Typed API error detail with message-specific structured fields. |
| `CancellationAlreadyRequestedFailure` | Typed API error detail with message-specific structured fields. |
| `QueryFailedFailure` | Query rejected or failed with a reject condition or worker failure. |
| `PermissionDeniedFailure` | Typed API error detail with message-specific structured fields. |
| `ResourceExhaustedFailure` | Structured resource-exhaustion cause and scope. |
| `SystemWorkflowFailure` | Typed API error detail with message-specific structured fields. |
| `WorkflowNotReadyFailure` | Typed API error detail with message-specific structured fields. |
| `NewerBuildExistsFailure` | Typed API error detail with message-specific structured fields. |
| `MultiOperationExecutionFailure` | Per-operation failure detail for update-or-start (W19). |
| `ActivityExecutionAlreadyStartedFailure` | ID, namespace or execution conflict on a create/start request. |
| `BridgeOperationExecutionAlreadyStartedFailure` | ID, namespace or execution conflict on a create/start request. |
| `WorkflowTaskCompletionBufferLostFailure` | Transient completion-pagination buffer/page loss (Q16). |
<!-- END GENERATED D.4 D.6 ENUMS AND FAILURES -->
## Appendix E. Catalog: Attributes and Filter Language

### E.1 System indexed attributes

System attributes exist in every namespace, are reserved and read-only, and cannot be shadowed by custom attributes. Names are case sensitive.

| Name | Type | Meaning |
| --- | --- | --- |
| WorkflowId | Keyword | Workflow ID |
| RunId | Keyword | Run ID |
| WorkflowType | Keyword | Workflow type name (not set on Direct Activities) |
| ExecutionKind | Keyword | `Workflow`, `Activity` (Direct Activity) or `BridgeCall` |
| ExecutionStatus | Keyword | Workflow: Running, Paused, Completed, Failed, Canceled, Terminated, RolledOver, TimedOut. Direct Activity: Running, Completed, Failed, Canceled, Terminated, TimedOut, Paused |
| TaskQueue | Keyword | Task queue |
| StartTime | Datetime | When the execution started |
| ExecutionTime | Datetime | When it actually begins running (differs from StartTime for cron, retry and start delay); for Direct Activities, when the first activity task is dispatched (a start delay pushes it past StartTime) |
| CloseTime | Datetime | When it closed (present only for closed workflows) |
| ExecutionDuration | Int | Nanoseconds (present only for closed workflows) |
| HistoryLength | Int | Event count (present only for closed workflows) |
| HistorySizeBytes | Long (64-bit integer, stored as bigint) | History size in bytes |
| StateTransitionCount | Int | Number of persisted state changes (present only for closed workflows) |
| ParentWorkflowId | Keyword | Parent workflow ID (not set on Direct Activities) |
| ParentRunId | Keyword | Parent run ID (not set on Direct Activities) |
| RootWorkflowId | Keyword | Root workflow ID (not set on Direct Activities) |
| RootRunId | Keyword | Root run ID (not set on Direct Activities) |
| ChangeVersions | KeywordList | Change ID and version pairs recorded by `VersionGate` |
| ReportedProblems | KeywordList | Current workflow task failure problems (`category=<category> cause=<cause>`) |
| ScheduledById | Keyword | Schedule that started the workflow |
| ScheduledStartTime | Datetime | Time the schedule intended to start it (can be manually triggered) |
| SchedulePaused | Bool | Set on schedules: paused or not |
| Release | Keyword | Release the execution is assigned to |
| Build | Keyword | `<release>:<build>` currently assigned |
| UsedBuilds | KeywordList | All builds that completed workflow tasks (`<release>:<build>`) |
| VersioningBehavior | Keyword | `pinned`, `following` or null |
| BatchNamespace | Keyword | Namespace of the batch operation (reserved batch metadata set on the batch’s own execution) |
| BatchUser | Keyword | User who started a batch operation (set on the batch’s own execution) |
| ActivityId, ActivityType | Keyword | Set on Direct Activities |
| ExternalPayloadCount | Int | Count of payloads externalized by payload offload for the execution (0 when none; updated with offload reference changes) |
| ExternalPayloadSizeBytes | Int | Cumulative serialized size in bytes of payloads externalized for the execution (0 when none) |

Custom attribute types: Bool, Datetime, Double (scaled to four decimal digits), Int (64-bit), Keyword (single value), KeywordList (the only multi-value type), Text. Choose Keyword for exact match on structured identifiers, KeywordList for tags, and Text only for free-form prose. Text values are tokenized (Unicode word boundaries, lowercased; underscore, dot, colon and apostrophe do not split between letters or digits); exact identifiers need Keyword. A DateTime value stored on SQL has microsecond precision.

The attributes `ExecutionKind`, `ActivityId`, `ActivityType` are Chronos extensions for Direct Activities and bridge calls; they are not reference default attributes. `ParentWorkflowId`, `ParentRunId`, `RootWorkflowId` and `RootRunId` are system attributes in the current reference API, and are not set on Direct Activities. `ExternalPayloadCount` and `ExternalPayloadSizeBytes` are system attributes maintained by payload offload (section 7.24) for every execution kind. Event group markers are presentation metadata on history events and are not catalog attributes or filterable; `PauseInfo` is a workflow-scoped pending-activity filter attribute, not a catalog attribute: it is tested only inside a workflow's pending-activity filter (`PauseInfo IS NOT NULL`) and does not appear on catalog rows or in namespace-wide filters. Reference default attributes are mapped one-to-one to the Chronos system names in the table above; the complete reference-to-Chronos attribute mapping is in `docs/PARITY_AUDIT.md`. Reference default attributes also accept a non-prefixed alias in reference server 1.30+ (custom attributes take precedence over aliases, and resolution checks custom attributes before default attributes); Chronos supports the per-namespace `custom_indexed_attribute_aliases` map from field name to alias with the same resolution order, reserves its system attribute names and does not allow custom attributes to shadow them. Legacy binary-checksum/build-ID attributes are deprecated: they are not propagated to new workflows and query support for them was removed in reference server 1.34; Chronos does not expose them as system attributes and rejects queries using them unless a custom attribute of that name is registered. Reserved internal names `NamespaceId`, `NamespaceDivision`, `Annotations`, `AnnotationsEncoding` and `CatalogTaskKey` (the legacy listing task key) are never user-queryable catalog attributes, cannot be registered as custom attributes and are rejected in filters; `BatchNamespace` and `BatchUser` are reserved batch metadata attributes that custom attributes cannot shadow. `ExecutionStatus` includes `Paused` for workflow pause in Chronos (the reference workflow-status table also lists `Paused`, while some reference status enumerations omit it; the discrepancy is recorded in `docs/PARITY_AUDIT.md`).

### E.2 Filter grammar

```
filter     = [ expr ] [ ORDER BY order { , order } ]
expr       = term { ( AND | OR ) term }
term       = [ NOT ] ( comparison | ( expr ) )
comparison = attr op value
           | attr BETWEEN value AND value
           | attr [ NOT ] IN ( value { , value } )
           | attr [ NOT ] STARTS_WITH string
           | attr IS [ NOT ] NULL
op         = = | != | > | >= | < | <=
order      = attr [ ASC | DESC ]
value      = string | number | bool | datetime | duration | NOW() [ ( + | - ) string ]
```

- **Quoting and case:** attribute names matching `[A-Za-z0-9_]` may be bare; wrap any other attribute name in backticks. Keywords and operators are case-insensitive in expressions; system attribute names are case-sensitive. String literals use single or double quotes.
- **Operators by type:** Keyword supports `=`, `!=`, `IN`, `NOT IN`, `STARTS_WITH`, `NOT STARTS_WITH`, `BETWEEN`, `ORDER BY`. KeywordList supports `=`, `!=`, `IN`, `NOT IN`. Text supports only `=` with word-level OR matching: the query string is tokenized with the same rules as stored values and matches if any query token matches any indexed token (`Description = 'foobar'` matches `my-business-id-foobar`; `Description = 'processing-v2'` matches either token). Text cannot be used in `ORDER BY`. Bool supports `=` and `!=`. Int, Double and Datetime support comparisons and `BETWEEN`. `IS NULL` and `IS NOT NULL` apply to nullable attributes.
- **Partial string matching on Keyword:** `STARTS_WITH` matches a prefix, `NOT STARTS_WITH` excludes it, and `BETWEEN` over a prefix range can be used for suffix matching (`WorkflowId BETWEEN 'order-' AND 'order-~'`).
- **Datetime values:** an RFC 3339 string with optional nanoseconds (for example `2026-12-01T00:00:00.236-08:00`) or epoch nanoseconds. Time resolution is 1 microsecond on Postgres.
- **Relative time:** `NOW()` is case-insensitive and resolves once, when the first page of results is fetched; later pages of the same filter use that same instant. Only `+` and `-` are supported, the duration must be quoted, and duration units are lowercase `ns`, `us`/`µs`, `ms`, `s`, `m`, `h`, `d`; decimals are allowed (`'1.5h'`), units combine (`'1h30m'`), and an unquoted integer is nanoseconds. `NOW()` inside quotes is literal text. Example: `StartTime > NOW() - '24h'`; `ExecutionStatus = 'Failed' AND CloseTime > NOW() - '5m'`. Relative-time `NOW()` expressions require reference server 1.33+; Chronos supports them from v0.1.0.
- **ExecutionDuration values:** integer nanoseconds, a Go-style duration (`'1h30m'`), or `'hh:mm:ss'`.
- **Default order:** `CloseTime DESC NULLS FIRST, StartTime DESC`.
- **Scope:** one namespace per query. Pagination uses opaque keyset cursors, and page size is capped at 1,000.
- **Counting:** `CountWorkflows` returns approximate counts (`CountWorkflowExecutions` in the reference, with the older `CountWorkflow` alias). `GROUP BY ExecutionStatus` returns a count per status and is the only supported grouping (V04); the same applies to Direct Activity count.
- **Pending-activity filter (workflow-scoped):** within a workflow's pending-activity list, the filter accepts the workflow's pending-activity fields and the marker attribute `PauseInfo` (`PauseInfo IS NOT NULL` selects paused pending activities). This filter is never a namespace catalog query and cannot be combined with catalog filters.
- **Direct Activities** are listed with `ListActivities`, which returns Direct Activities only and supports the Direct Activity attributes. Workflow activities have no catalog row; find them through their workflow.
- **Postgres implementation:** typed custom attributes live in `jsonb` with a GIN index plus per-type expression indexes for ordering. Compile every filter through the parser into parameterized SQL.

---

## Appendix F. Schedule Reference

- **Spec:** `calendars` (structured fields `second`, `minute`, `hour`, `day_of_month`, `month`, `year`, `day_of_week`, each a list of ranges or single values such as `1-5/2`, with names allowed for months and days of week, plus a comment; `hour`, `minute` and `second` default to 0 while the other fields default to `*`), `intervals` (`interval` and `phase`/`offset`; intervals align to the Unix epoch unless a phase offset is set, and a matching time satisfies `((currentTimestampUTC - offset) % interval) == 0`), `cron_expressions`, `exclude_calendars` (zero or more calendars; set through the API only, not exposed by the CLI or UI), `start_time`, `end_time`, `jitter`, a time zone as an IANA name (default UTC), and an optional `timezone_data` containing an embedded TZif database (API only). Calendars and intervals can be combined in one schedule; canonical representations are returned by describe. Intervals count absolute time and ignore the time zone. DST spring-forward times that do not exist are skipped, and fall-back times that occur twice fire twice; embedded tzdata or `timezone_data` controls the rules. Jitter adds a random offset from zero to the maximum, bounded by the time until the next scheduled action.
- **Action:** start a workflow with a workflow ID base (the scheduled time is appended unless `keep_original_workflow_id` is set; when the CLI omits `--workflow-id`, the service generates a unique base ID at creation), type, task queue, input, timeouts, retry policy, annotations, indexed attributes, headers, priority and static summary/details. Schedule-level annotations and indexed attributes are replaced fully when supplied in `UpdateSchedule` and preserved unchanged when the field is omitted; the CLI update does not send them, so it preserves existing values. The action is replaced as a whole on update, so action annotations and action indexed attributes are updateable. Exclusions and embedded `timezone_data` are API-only (not exposed by the CLI or UI). `keep_original_workflow_id` is documented and present in the API but no reference server handling was found in the source read; Chronos honors it.
- **Policies:** `overlap` (`skip` default, `buffer_one`, `buffer_all`, `cancel_other`, `terminate_other`, `allow_all`), `catchup_window` (default 1 year, minimum 10 seconds, measured from the jitter-adjusted action time), `pause_on_failure` (pauses on workflow failure or timeout, not cancellation or termination), `keep_original_workflow_id`. A paused workflow counts as an open execution for all overlap policies. Pausing a schedule stops future actions but does not pause or affect workflows already started; manual trigger and backfill still work while paused.
- **State:** `notes` (updated with pause and unpause reasons), `paused`, `limited_actions` and `remaining_actions` (default 0 means unlimited; manual triggers and backfills do not count toward the limit). Reaching zero limits, no future matching times, a spec with no times, or a passed end time makes the schedule eligible for automatic deletion; paused schedules are not auto-deleted and pending backfills delay it. The idle deletion deadline is the last event time plus 7 days by default (`scheduler.idleTime`); create, update, trigger or action restarts the wait; updating a schedule to add future actions makes it active again; deleting a schedule (manual or automatic) does not cancel or terminate started workflows and frees its ID for reuse.
- **Info (describe):** action count, missed catch-up window count, overlap skipped count, buffer dropped and size, running workflows, recent actions (last 10), future action times (next 10), create and update times, last completion result, last failure and virtual-time info (`current_time`, `effective_config`, `fast_forward_info`, `current_session_skip_count`; absent until virtual time has been enabled). Last completion result is the result of the most recent successfully completed run by start time (for `allow_all`, captured when the workflow starts), at most 2 MiB minus 1 KiB (larger results complete but are not available as last completion result), is not carried across rollover of the started workflow, and failures/timeouts do not change it; a successful run resets last failure.
- **Operations:** create (optionally with an initial trigger or backfill), describe, update (full replacement of spec/action/policies/state; unspecified action/state fields reset to defaults; schedule-level annotations and indexed attributes replace when supplied and are preserved when omitted; action fields including action annotations and indexed attributes are fully replaced; optional `conflict_token`: mismatch fails with `FailedPrecondition`, omitted skips the check), patch (trigger now with an overlap policy, backfill ranges each with an overlap policy, pause and unpause with a note, replace/clear virtual-time config; enabling schedule virtual time requires a bounded fast-forward and rejects workflow-backed schedules), delete, list (filterable, eventually consistent in the reference system; Chronos serves it from its strongly consistent store), count, and list matching times for a range. The CLI update does not send schedule-level annotations/indexed attributes or exclusions, so it preserves the former and removes exclusions.
- **IDs and timestamps:** the deterministic workflow ID is `<schedule-id>-<scheduled time>` unless `keep_original_workflow_id` is set; started workflows carry `ScheduledById` and `ScheduledStartTime` attributes. Schedule IDs share the namespace with other schedule IDs. ListSchedules and CountSchedules are served from the `schedules` table in Chronos (in the reference system they use the catalog subsystem).

---

## Appendix G. API Method Catalog

| Service | Methods |
| --- | --- |
| WorkflowService | StartWorkflow, ExecuteMultiOperation (update-or-start), SignalWorkflow, SignalOrStartWorkflow, QueryWorkflow, UpdateWorkflow, PollUpdate, CancelWorkflow (reason, run or first-execution run ID, cancellation cause), TerminateWorkflow (reason, details, run or first-execution run ID), ResetWorkflow (optional update options), DeleteWorkflow, PauseWorkflow, UnpauseWorkflow, UpdateWorkflowOptions (includes virtual-time config), DescribeWorkflow, GetHistory (includes `skip_archival` and event group markers), GetHistoryReverse, ListWorkflows, ScanWorkflows (compatibility), ListOpenWorkflows (legacy), ListClosedWorkflows (legacy), CountWorkflows, ListArchivedExecutions, GetArchivedHistory, PollWorkflowVirtualTime, CreateActivityRule, DescribeActivityRule, DeleteActivityRule, ListActivityRules, TriggerActivityRule |
| WorkerService | PollWorkflowTasks (eager start, session options, early-heartbeat capability, worker control queue, poller scaling decision, poller groups), CompleteWorkflowTask (completion pagination, speculative discard/reset pointer, early-heartbeat trigger), FailWorkflowTask, CompleteQueryTask, PollActivityTasks (eager start, session options/placement, poller scaling decision, poller groups), RecordHeartbeat, RecordHeartbeatById, CompleteActivity, CompleteActivityById, FailActivity, FailActivityById, CancelActivity, CancelActivityById, ResetAffinityQueue, ShutdownWorker, RecordWorkerHeartbeat (session options, activity binding deltas, automatic rescheduling, environment info, plugin versions), ListWorkers, DescribeWorker, CountWorkers, GetWorkerSettings, UpdateWorkerSettings, worker control queue (`worker_control` kind; `CancelActivity`, `EarlyHeartbeat`), DescribeTaskQueue (including loaded single-session queues, poller pools and groups), ListTaskQueuePartitions, UpdateTaskQueueConfig, GetSystemInfo |
| ActivityService | PauseActivity, UnpauseActivity, ResetActivity, UpdateActivityOptions (unified targeting and fields in 7.15). Direct Activities: StartActivity (callbacks, links, on-conflict attach options, start delay, eager task), ExecuteActivity, DescribeActivity (include flags, long-poll token, callbacks, execution time, total heartbeat count, raw response), PollActivityResult (run ID, outcome, serialization context), ListActivities (execution time), CountActivities, CancelActivity, TerminateActivity, DeleteActivity |
| ScheduleService | CreateSchedule, DescribeSchedule, UpdateSchedule, PatchSchedule (pause, unpause, trigger, backfill, virtual-time config), ListScheduleMatchingTimes, DeleteSchedule, ListSchedules, CountSchedules |
| NamespaceService | RegisterNamespace, DescribeNamespace (capabilities, limits, supports_schedules, custom indexed attribute aliases, restore info), ListNamespaces, UpdateNamespace, DeprecateNamespace, DeleteNamespace, FailoverNamespace, SoftDeleteNamespace, RestoreNamespace, DescribeNamespaceRestore |
| ReleaseService | CreateRelease, ListReleases, DescribeRelease, DeleteRelease, CreateBuild, ListBuilds, DescribeBuild, DeleteBuild, SetCurrentBuild, SetRampingBuild, SetReleaseOwner, UpdateBuildMetadata, UpdateBuildComputeConfig, ValidateBuildComputeConfig, GetBuildReachability. Legacy/deprecated: GetVersioningRules, UpdateVersioningRules, GetBuildCompatibility, UpdateBuildCompatibility; deprecated deployment methods map to release/build methods in T10 |
| BatchService | StartBatch (terminate, cancel, signal, reset, delete, update options, pause, unpause, activity reset, unpause and option updates, Direct Activity cancel, terminate and delete; pause has no batch form), StopBatch, DescribeBatch, ListBatches |
| BridgeService | CreateBridgeEndpoint (with access policy and description), UpdateBridgeEndpoint, DeleteBridgeEndpoint, GetBridgeEndpoint, ListBridgeEndpoints, PollBridgeTasks, CompleteBridgeTask, FailBridgeTask, StartBridgeCall (direct, with callbacks of kind `bridge` or `bridgeHandler`, links, on-conflict attach options), DescribeBridgeCall (include flags, long-poll token, callback states, serialization context metadata), PollBridgeCallResult (wait stage, outcome, serialization context), ListBridgeCalls, CountBridgeCalls, RequestCancelBridgeCall, CancelBridgeCall, TerminateBridgeCall, DeleteBridgeCall, and the callback endpoint `POST /namespaces/{namespace}/bridge/callback`; bridge operation handlers and handler callbacks are specified in 7.35/7.36 |
| AdminService | AddIndexedAttributes, RemoveIndexedAttributes, ListIndexedAttributes (maps reference GetSearchAttributes), CreateApiKey, ListApiKeys, RevokeApiKey, GetClusterInfo, ListClusters, AddOrUpdateRemoteCluster, RemoveRemoteCluster, GetReplicationMessages, ListOverrides, GetOverride, SetOverride, DeleteOverride, GetQuota, SetQuota, internal RefreshWorkflowTasks and CloseNamespaceRestore (namespace restore support) |
| AlertService | ListAlertRules, GetAlertRule, SetAlertRule, DeleteAlertRule, ListAlertEvents |
| JobsService, ApprovalService, TriggerService, DefinitionService, EventsService, HealthService | as in section 8, plus `HealthService.Check` |

Methods not in `api-rpcs.csv` (API keys, alerts, jobs, approvals, triggers, definitions, Direct Activities and Direct bridge calls beyond their parity rows, and the internal refresh/restore operations) are Chronos extensions, not parity mappings. Deprecated legacy methods are implemented for compatibility and marked in the API reference; new code uses releases and builds. Every RPC of the current reference `WorkflowService` (123 methods) and operator service (15 methods), 138 total, has a Chronos mapping: indexed-attribute queries map to `AdminService.ListIndexedAttributes`; query-task completion, affinity reset, updates, deprecated deployment methods, unified/legacy activity operations, activity rules, worker settings, bridge calls and virtual time map to the corresponding Chronos services and methods described above; operator-service namespace soft delete/restore/describe-restore map to NamespaceService; and operator-service cluster and endpoint methods map to AdminService and BridgeService. The complete one-to-one mappings and any remaining source discrepancies are in `docs/PARITY_AUDIT.md`. `NamespaceCapabilities.direct_bridge_call_handler_callbacks` gates worker-target Direct bridge call callbacks. Live streams (W26) use a signal, an update and a query registered by the SDK, so they need no extra service methods. Bridge endpoint management is exposed by the Admin API in the reference server; Chronos exposes it on BridgeService and mirrors it under the admin CLI.

---

## Appendix H. CLI Command Catalog

**Global flags:** `--address` (default `localhost:7233`), `--api-key`, `--client-authority`, `--namespace/-n` (default `default`), `--output/-o` (`text`, `json`, `jsonl`, `none`; default `text`), `--time-format` (`relative`, `iso`, `raw`; default `relative`), `--color` (`always`, `never`, `auto`; default `auto`), `--log-level` (`debug`, `info`, `warn`, `error`, `never`; default `never`, `warn` for `chronos dev`), `--log-format` (`text`, `json`; default `text`), `--profile` (overrides `CHRONOS_PROFILE`, default `default`), `--env` (default `default`), `--env-file`, `--config-file`, `--disable-config-file`, `--disable-config-env`, `--identity`, `--meta` (request metadata headers as `KEY=VALUE`, repeatable), `--command-timeout`, `--client-connect-timeout`, `--no-json-shorthand-payloads`, the TLS flags (`--tls` auto-enabled when `--api-key` or any TLS option is set; `--tls-ca-path`, `--tls-ca-data`, `--tls-cert-path`, `--tls-cert-data`, `--tls-key-path`, `--tls-key-data`, `--tls-server-name`, `--tls-disable-host-verification`), and the codec flags (`--codec-endpoint`, `--codec-auth`, `--codec-header` as `KEY=VALUE`, repeatable). Configuration precedence is CLI flag over environment variable over TOML config file. `CHRONOS_CONFIG_FILE` selects the file (`chronos.toml` by default) and `CHRONOS_PROFILE` selects the profile (default `default`); `--profile` overrides it. Environment variables use the `CHRONOS_` prefix (including `CHRONOS_TLS`, `CHRONOS_API_KEY` which enables TLS, the TLS path/data variables with path and data mutually exclusive per item, and metadata variables with a `CHRONOS_GRPC_META_` prefix whose suffix is lowercased with underscores converted to hyphens). `--meta` maps the reference metadata flag. `--client-authority` is accepted by the CLI and clients also read `CHRONOS_CLIENT_AUTHORITY` (a safe Chronos extension because the reference CLI flag does not read env/TOML). Legacy reference CLI-only TLS variables override config and current variables in the compatibility layer and have no reference flag/TOML key; Chronos maps them in T10 and exposes the equivalent TLS flags. Bulk-capable commands accept `--query`, `--reason`, `--rps` and `--yes`.

- **workflow:** `cancel` (`--workflow-id` or `--query`, `--run-id`, `--headers`, `--reason`, `--rps`, `--yes`), `count` (`--query`), `delete` (`--workflow-id` or `--query`, `--run-id`, `--headers`, `--reason`, `--rps`, `--yes`), `describe` (`--workflow-id`, `--run-id`, `--raw`, `--reset-points`), `execute` (start flags plus `--detailed`, `--event-details`), `execute-update-or-start` (start flags plus update-or-start flags), `fix-history-json` (`--source`, `--target`), `list` (`--archived`, `--limit`, `--page-size`, `--query`), `metadata` (`--workflow-id`, `--run-id`, `--headers`, `--reject-condition not_open|not_completed_cleanly`), `pause` (`--workflow-id` required, optional `--run-id`, `--reason`; single workflow only, no `--query`), `query` (`--workflow-id`, `--run-id`, `--name`, `--input*` including `--input-base64`/`--input-file`/`--input-meta`, `--headers`, `--reject-condition`), `reset` (`--workflow-id` required for non-batch resets, `--run-id`, `--event-id` after a `WorkflowTaskStarted`, `--type first-workflow-task|last-workflow-task|last-rollover|build`, `--build-id` only with `build`, `--query` for batch reset, `--reason` required, `--reapply-type All|Signal|None`, `--reapply-exclude All|Signal|Update` repeatable, `--yes` only with `--query`; batch reset accepts only `first-workflow-task`, `last-workflow-task`, `last-rollover` and `build`, and cannot combine `--workflow-id`, `--run-id` or `--event-id`; subcommand `with-update-options` takes `--build-override-behavior pinned|one_time|following` required plus `--build-override-release` and `--build-override-build`), `result` (`--workflow-id`, `--run-id`), `show` (`--workflow-id`, `--run-id`, `--detailed`, `--follow`, `--reverse`; `--event-details` belongs to `execute`, not `show`), `signal` (`--workflow-id` or `--query`, `--run-id`, `--name`, `--input*`, `--input-base64`/`--input-file`/`--input-meta`, `--headers`, `--reason`, `--rps`, `--yes`), `signal-or-start` (start flags plus `--signal-name`, `--signal-input*` including `--signal-input-base64`/`--signal-input-file`/`--signal-input-meta`), `stack` (`--workflow-id`, `--run-id`, `--reject-condition`), `start` (start flags), `start-update-or-start` (start flags plus update-or-start flags; `--update-wait-for-stage accepted` is required), `terminate` (`--workflow-id` or `--query`, `--run-id`, `--reason`, `--rps`, `--yes`), `trace` (`--workflow-id`, `--run-id`, `--depth`, `--concurrency`, `--fold`, `--no-fold`), `unpause` (`--workflow-id` required, optional `--run-id`, `--reason`; single workflow only), `update` (`describe`, `execute`, `result`, `start` with `--workflow-id`, `--run-id`, `--name`, `--update-id`, `--first-execution-run-id`, `--input*`, `--headers`; `update start` requires `--wait-for-stage accepted`, `update execute` accepts `accepted|completed`; Chronos extension `--completion-callback task_queue/service/operation[@source_context_file]` repeatable, `--link workflow_id/run_id` repeatable, and `--request-id` for W30), `update-options` (`--build-override-behavior pinned|one_time|following|unspecified` required, `--build-override-release`, `--build-override-build`, `--headers`, `--workflow-id` or `--query`, `--run-id`, `--reason`, `--rps`, `--yes`; Chronos extension `--priority-key`, since the API supports priority although the reference CLI does not expose a priority flag for this command), plus Chronos extensions `export`, `import`, `replay`. Batch reset is performed by `workflow reset --query --type`.
- **workflow start and execute flags:** `--workflow-id` (optional; when omitted the service generates a unique ID), `--type`, `--task-queue`, `--input*`, `--input-file`, `--input-meta`, `--input-base64`, `--cron`, `--execution-timeout`, `--run-timeout`, `--task-timeout`, `--fail-existing` (sets conflict policy fail), `--id-conflict-policy Fail|UseExisting|TerminateExisting`, `--id-reuse-policy AllowDuplicate|AllowDuplicateFailedOnly|RejectDuplicate|TerminateIfRunning`, `--annotation` (map of annotations), `--indexed-attribute` (repeatable `KEY=VALUE`), `--headers`, `--start-delay` (incompatible with `--cron`), `--priority-key`, `--fairness-key`, `--fairness-weight`, `--static-summary`, `--static-details`. `start-update-or-start` and `execute-update-or-start` add `--update-id`, `--update-name`, `--update-input*` including `--update-input-base64`/`--update-input-file`/`--update-input-meta`, `--update-wait-for-stage accepted|completed` (required `accepted` for `start-update-or-start`), `--update-first-execution-run-id`, `--completion-callback`, `--link`, `--request-id`, and the same `--run-id`/workflow flags as the reference update-with-start command.
- **activity:** `start` (`--activity-id/-a` required, `--type`, `--task-queue`, `--input*` including `--input-base64`/`--input-file`/`--input-meta`, `--start-to-close-timeout`, `--schedule-to-close-timeout`, `--schedule-to-start-timeout`, `--heartbeat-timeout`, `--retry-initial-interval`, `--retry-backoff-coefficient`, `--retry-maximum-interval`, `--retry-maximum-attempts`, `--id-conflict-policy Fail|UseExisting`, `--id-reuse-policy AllowDuplicate|AllowDuplicateFailedOnly|RejectDuplicate`, `--priority-key`, `--fairness-key`, `--fairness-weight`, `--start-delay`, `--indexed-attribute`, `--static-summary`, `--static-details`, `--headers`, plus Chronos extension flags `--completion-callback task_queue/service/operation[@source_context_file]`, `--link workflow_id/run_id`, `--attach-on-conflict request-id|completion-callbacks|links` repeatable, `--request-eager-execution`), `execute` (same flags, waits for result), `describe` (Direct Activities only: `--activity-id`, `--run-id`, `--raw`, `--include-input`, `--include-outcome`, `--include-heartbeat-details`, `--include-last-failure`, `--long-poll-token`, `--wait`), `list` (`--query`, `--limit`, `--page-size`, Direct Activities only), `count` (`--query`, Direct Activities only), `result` (`--activity-id`, `--run-id`, Direct Activities only), `cancel` (`--activity-id` or `--query`, `--run-id`, `--reason`, `--rps`, `--yes`; Direct Activities only), `terminate` (`--activity-id` or `--query`, `--run-id`, `--reason`, `--rps`, `--yes`; Direct Activities only), `delete` (`--activity-id` or `--query`, `--run-id`, `--reason`, `--rps`, `--yes`; Direct Activities only), `complete` (`--activity-id` required, `--result` required, optional `--workflow-id`/`--run-id`; targets a workflow activity when `--workflow-id` is given and a Direct Activity when omitted; no task-token flag), `fail` (`--activity-id`, `--workflow-id`, `--run-id`, `--reason`, `--detail`; targets a workflow activity when `--workflow-id` is given and a Direct Activity when omitted), `pause` (`--activity-id` required, `--workflow-id`, `--run-id`, `--identity`, `--reason`; single activity only, no `--query`), `unpause` (`--activity-id`, `--workflow-id`, `--run-id`, `--query` for workflow activities, `--reason`, `--rps`, `--jitter`, `--headers`, `--yes`), `reset` (`--activity-id`, `--workflow-id`, `--run-id`, `--query` for workflow activities, `--clear-heartbeat-details`, `--keep-paused`, `--restore-original-options`, `--jitter`, `--reason`, `--rps`, `--headers`, `--yes`), `update-options` (`--activity-id`, `--workflow-id`, `--run-id`, `--query` for workflow activities, `--headers`, `--task-queue`, `--schedule-to-close-timeout`, `--schedule-to-start-timeout`, `--start-to-close-timeout`, `--heartbeat-timeout`, `--retry-initial-interval`, `--retry-maximum-interval`, `--retry-backoff-coefficient`, `--retry-maximum-attempts`, `--start-delay` for a Direct Activity before first dispatch only, measured from original schedule time with `0s` making it available immediately, `--restore-original-options` batch-only requiring a stored snapshot and not combinable with other option changes, `--reason`, `--rps`, `--yes`). For a Direct Activity omit `--workflow-id`; `--query` is valid only for workflow activities and cannot be combined with `--workflow-id` or `--run-id`. Bulk unpause of paused workflow activities uses a filter such as `--query 'PauseInfo IS NOT NULL'`.
- **activity-rule:** `create` (`--id` required, `--description`, `--expiration-time`, `--workflow-filter` restricted to `WorkflowType`/`WorkflowId`/`StartTime`/`ExecutionStatus`, `--activity-predicate`, `--action pause-activity`, `--force-scan`), `describe` (`--id`), `delete` (`--id`, `--yes`), `list` (`--limit`, `--page-size`), `trigger` (`--id`, `--reason`, `--yes`). Activity rules are namespace-scoped and gated by the activity-rules feature flag; invalid IDs, duplicate IDs, over-limit creates and unsupported predicate fields or operators fail with `InvalidArgument`.
- **worker settings:** `worker settings get` (`--worker-instance-key` required, `--resource-id`), `worker settings set` (`--worker-instance-key` required, `--resource-id`, `--reason`, `--workflow-cache-size`, `--poller-behavior simple|autoscaling`, `--max-pollers`, `--min-pollers`, `--initial-pollers`; at least one setting field must be supplied; printed settings update on success).
- **schedule:** `create` (`--schedule-id` required, `--workflow-id` optional with service-generated unique base ID when omitted, `--type`, `--task-queue`, `--calendar`, `--cron`, `--interval`, `--jitter`, `--time-zone`, `--start-time`, `--end-time`, `--catchup-window`, `--overlap-policy Skip|BufferOne|BufferAll|CancelOther|TerminateOther|AllowAll`, `--pause-on-failure`, `--paused`, `--remaining-actions`, `--notes`, `--schedule-annotation` repeatable, `--schedule-indexed-attribute` repeatable, action flags `--input*` including `--input-base64`/`--input-file`/`--input-meta`, `--execution-timeout`, `--run-timeout`, `--task-timeout`, `--priority-key`, `--fairness-key`, `--fairness-weight`, `--headers`, `--indexed-attribute` repeatable, `--annotation` repeatable, `--static-summary`, `--static-details`), `describe` (`--schedule-id`; includes virtual-time info when enabled), `list` (`--long`, `--really-long`, `--query`), `update` (spec, policy, state and action flags; the full replacement resets unspecified action and state options to defaults; schedule-level annotations/indexed attributes have no update flags and are not sent, so existing values are preserved; action annotations and indexed attributes are replaced with the action through `--annotation`/`--indexed-attribute` and are updateable; exclusions and embedded timezone data are API-only and cannot be set by the CLI, so updating a schedule that has exclusions removes them; the API can additionally replace schedule-level annotations/indexed attributes when supplied), `toggle` (`--schedule-id`, `--pause` or `--unpause`, `--reason` defaulting to `(no reason provided)`), `trigger` (`--schedule-id`, `--overlap-policy`), `backfill` (`--schedule-id`, `--start-time`, `--end-time`, `--overlap-policy`), `delete` (`--schedule-id`), `list-matching-times` (`--schedule-id`, `--start-time`, `--end-time`). Scheduled actions get the scheduled timestamp appended to the workflow ID base unless `keep_original_workflow_id` is set; started workflows carry the indexed attributes `ScheduledStartTime` and `ScheduledById`. Virtual-time configuration for schedules is set through `PatchSchedule`/the `virtualtime` SDK and shown in describe; it requires a bounded fast-forward and rejects workflow-backed schedules.
- **batch:** `describe` (`--job-id`), `list` (`--limit`), `terminate` (`--job-id`, `--reason`). Batch start is performed by the workflow or activity command with `--query`.
- **task-queue:** `describe` (`--task-queue` required, `--task-queue-type workflow|activity|bridge` repeatable or all types when omitted, `--disable-stats`, `--legacy-mode`, `--partitions-legacy`, `--report-config`, `--report-priority-stats`, `--report-reachability`, `--select-all-active`, `--select-build-id` repeatable, `--select-unversioned`, `--task-queue-type-legacy workflow|activity`; statistics are backlog count/age, add/dispatch rates and backlog increase rate averaged over the last 30 seconds, poller pools/autoscaling/target counts, weighted poller groups and loaded single-session queues, and priority statistics cover Workflow and Activity kinds only across all builds; reachability states are `Reachable`, `ClosedWorkflowsOnly` and `Unreachable`), `list-partitions` (`--task-queue`), `config get` (`--task-queue`, `--task-queue-type workflow|activity|bridge` both required), `config set` (`--task-queue`, `--task-queue-type` both required, `--queue-rps-limit <float|default>`, `--queue-rps-limit-reason`, `--fairness-key-rps-limit-default <float|default>`, `--fairness-key-rps-limit-reason`, `--fairness-key-weight key=weight|key=default` repeatable, `--fairness-key-weight-clear-all`, mutually exclusive with individual weight overrides). The deprecated legacy compatibility commands (`get-build-id-reachability`, `get-build-ids`, `update-build-ids` subcommands, and `versioning` subcommands) are hidden and marked deprecated.
- **release:** `create` (`--release` required), `delete` (`--release`), `list`, `describe` (`--release`), `create-build` (`--release`, `--build`), `describe-build` (`--release`, `--build`, `--report-task-queue-stats`), `delete-build` (`--release`, `--build`, `--skip-drainage`), `set-current-build` (`--release`, `--build` or `--unversioned`, `--allow-no-pollers`, `--ignore-missing-task-queues`, `--yes`), `set-ramping-build` (`--release`, `--build` or `--unversioned`, `--percentage` 0 to 100, `--delete`, `--allow-no-pollers`, `--ignore-missing-task-queues`, `--yes`), `owner set` (`--release`, `--self` or `--owner-identity`, `--yes`) and `owner unset` (`--release`, `--yes`), `update-build-metadata` (`--release`, `--build`, `--metadata KEY=VALUE` repeatable, `--remove-entries KEY` repeatable), `update-build-compute-config` (deprecated legacy provider flags; replaces the version's whole compute configuration and resets omitted scaler settings to defaults; requires the five Cloud Run instance/scaler flags together when used for Cloud Run; `--remove` removes it), `validate-build-compute-config` (validates a proposed compute configuration without applying it), and `compute-config` for on-demand workers with provider subcommands (`aws-agentcore`, `aws-lambda`, `gcp-cloud-run`, `modal-function`) each with `create`, `update`, `describe`, `remove`, `validate` taking `--release`, `--build`, `--scaling-group` (default group when unset), `--region-id` (optional scaling-group region; at most one group per region and one without region; on update the passed region replaces the existing one and a region cannot be removed directly—remove the group and re-add without the flag), provider flags (`--skip-role-and-external-id`, `--assume-role-arn`, `--assume-role-external-id`, `--function-arn`, `--endpoint-arn`, `--app-name`, `--app-version`, `--environment`, `--function-name`, `--workspace-id`, `--project`, `--worker-pool-region`, `--worker-pool`, `--service-account`, `--min-instances`, `--max-instances`, `--initial-instances`, `--utilization-target`, `--scale-down-stabilization-ms`, `--scale-up-cooldown-ms`, `--scale-down-cooldown-ms`, `--metrics-poll-interval-ms`) and scaler flags (`--scale-up-backlog-threshold`, `--scale-up-cooloff-ms`, `--max-worker-lifetime-ms`, `--metrics-poll-interval-ms`, `--scale-up-dispatch-rate-epsilon`, `--scale-up-dispatch-rate-epsilon-confirm-ms`, `--suppress-poll-interval-ms`, `--suppress-scale-up-ms`), plus `--remove` and `--yes` for remove-all confirmation. Provider flags are required only when setting or changing the provider; role ARN/external ID are required when setting a provider unless `--skip-role-and-external-id` is passed and must be omitted when it is; changing provider resets scaler defaults; `--workspace-id` is required for per-workspace Modal OAuth and omitting it on update clears workspace selection; `--app-version 0` or omitted selects the current deployed version; an update replaces the targeted scaling group's configuration and scaler values not supplied return to defaults; the `compute-config` subcommands allow the Cloud Run instance/scaler flags independently, while the legacy command requires the five together; `compute-config describe` prints the configured provider resource identifiers (function ARN, endpoint ARN, assume-role ARN, Cloud Run project/region/worker pool/service account, Modal app/function/environment/workspace/version) but never AWS external IDs; the older worker-deployment `create-version`, `delete-version`, `describe-version`, `set-current-version`, `set-ramping-version`, `update-version-metadata` and `update-version-compute-config` commands are deprecated in CLI v1.11.0, and Chronos exposes the release/build equivalents while mapping legacy worker-deployment aliases only through T10 compatibility. Builds can be deleted only when not current/ramping, with no active pollers, and not draining unless `--skip-drainage`; releases require no builds before delete.
- **worker:** `list` (`--query`, `--include-system-workers`, `--limit`), `describe` (`--worker-instance-key` required, `--include-system-workers`), `count` (`--query`, `--include-system-workers`), `settings get` (`--worker-instance-key` required, `--resource-id`), `settings set` (`--worker-instance-key` required, `--resource-id`, `--reason`, `--workflow-cache-size`, `--poller-behavior simple|autoscaling`, `--max-pollers`, `--min-pollers`, `--initial-pollers`; partial update by field mask).
- **bridge:** `endpoint create|update|delete|get|list` (`--name` required, `--target-namespace`, `--target-task-queue` (both required together for a worker target) or `--target-url` (experimental external target), `--description`, `--description-file`, update `--unset-description`, `--allow-caller-namespace` repeatable for the T32 allowlist and `--clear-caller-namespaces`). Creating a duplicate endpoint name fails; update patches unspecified fields; the endpoint name is used in workflow code. `call start|execute|describe|list|count|result|poll|cancel|terminate|delete` (`--endpoint`, `--service`, `--operation`, `--call-id` required for start/execute and target flags, `--input*` including `--input-base64`/`--input-file`/`--input-meta`, `--id-conflict-policy Fail|UseExisting|TerminateExisting`, `--id-reuse-policy AllowDuplicate|RejectDuplicate`, `--schedule-to-close-timeout`, `--schedule-to-start-timeout`, `--start-to-close-timeout`, `--indexed-attribute`, `--static-summary`, `--headers`, `--run-id`, `--reason`, `--raw`, `--query`, `--limit`, `--page-size`, `--yes`; Chronos extension `--callback` repeated as `task_queue/service/operation[@source_context_file]`, `--link workflow_id/run_id`, and `--attach-on-conflict request-id|completion-callbacks|links` on start/execute; describe `--include-input`, `--include-outcome`, `--wait`; poll `--wait-stage started|completed`) and `result` waits for completion. `count` counts call executions, not queued handler tasks; there is no separate request-cancel subcommand; there is no batch `--query` cancel/terminate/delete or reset and no list-page operator action. Direct bridge calls are enabled by default (`bridge.enableStandalone=true`), while local-development docs may show the explicit enabling flag; the UI standalone-operations toggle controls the corresponding UI feature. Worker callback handlers require `bridgeHandler` in `bridge.enabledCallbackKinds` and a callback target of `task_queue/service/operation`; Direct Activity backing callbacks also require `activity.enableCallbacks=true`. Direct bridge calls are unsupported on global/multi-region namespaces, and delete is supported by the API, CLI and Chronos Go client (reference SDKs still lack delete).
- **namespace:** `create` (`--retention`, `--global`, `--active-cluster`, `--cluster` repeatable, `--history-archival-state`, `--history-uri`, `--catalog-archival-state`, `--catalog-uri`, `--description`, `--email`, `--data` `KEY=VALUE` repeatable, `--custom-indexed-attribute-alias name=alias` repeatable), `describe` (`--namespace-id` or `--namespace`; prints capabilities, limits, supports_schedules, custom aliases and restore info), `list` (`--include-soft-deleted`), `update` (`--promote-global`, `--replication-state normal|handover`, `--active-cluster`, `--cluster`, `--data`, `--description`, `--email`, `--retention`, `--custom-indexed-attribute-alias name=alias` repeatable, archival state flags and URIs; archival URIs cannot change once enabled; `--active-cluster` cannot be combined with other updates), `delete` (`--yes`), `failover` (`--active-cluster`, `--force`; Chronos extension; the reference CLI has no failover subcommand), `soft-delete` (`--namespace`/`-n` or `--namespace-id`, `--yes`; Chronos extension), `restore` (`--namespace`/`-n` or `--namespace-id`, `--no-wait`, `--yes`; Chronos extension; waits for restore start/convergence and prints the restore state and run ID), `describe-restore` (`--namespace`/`-n` or `--namespace-id`, `--output`; prints state, host cluster, start/close time, job run ID, total/processed counts and ETA; Chronos extension). The reference CLI has no soft-delete or restore commands.
- **admin:** `cluster describe` (`--detail`), `health`, `list` (`--limit`), `remove` (`--name`), `system` (`--gateway-address`), `upsert` (`--gateway-address` required, `--enable-connection`, `--enable-replication`), `attribute create` (`--name` repeatable, `--type Text|Keyword|Int|Double|Bool|Datetime|KeywordList`), `attribute list`, `attribute remove` (`--name` repeatable, `--yes`). `admin` is the Chronos mapping of reference operator commands; endpoint management maps to the `bridge endpoint` group.
- **diagnostic admin db (T37):** `chronos admin db` requires system/admin authorization and accepts `--address`, `--history-address`, `--namespace`, `--namespace-id`, `--context-timeout`, TLS connection flags (`--tls-cert-path`, `--tls-key-path`, `--tls-ca-path`, `--tls-disable-host-verification`, `--tls-server-name`), `--yes` and `--color`; destructive commands confirm unless `--yes`. Subcommands: `execution import|show|describe|scan-bridge-state|refresh-tasks|rebuild|replicate|delete` (history file import; raw history show with event/version bounds, output file and payload decode; mutable-state describe with archetype selection; read-only pending bridge-call scan with catalog query, list/describe request rates, worker concurrency, minimum pending age, page size, history page cap, resume token and JSONL checkpoint output; refresh tasks by ID or catalog query with reason/job ID; rebuild mutable state; replicate to another cluster; delete); `shard describe|list-tasks|close-shard|remove-task`; `history-host describe|get-shardid`; `membership list-gossip|list-db`; `taskqueue list-tasks|describe-task-queue-partition|force-unload-task-queue-partition|get-user-data`; `dlq read|purge|merge|list` and `dlq job describe|cancel` (DLQ version/type, queue type, task category, subqueue, task/listing bounds, message count, job token); `schedule migrate|audit|status` (single ID or catalog-selected migration requiring `--execute` to mutate, default dry-run, target implementation, query override, concurrency, output log, resume; migration status counts/single schedule; missed-run audit with lookback bounds/concurrency/resume token); `delegated-batch start` (workflow/activity terminate or delete by catalog query with lookback bounds, concurrency, RPS, delay threshold, include-paused, quiet, resume token, output file); `release describe` (decoded release workflow state, run ID, status, build count); `catalog list|count` (raw catalog rows/filter/pagination/count); `decode` (proto/base64/hex/binary/task payload decode by proto type and encoding/file/data). Database schema subcommands are `setup-schema`, `update-schema`, `create-database` and `drop-database` for PostgreSQL only; non-PostgreSQL storage/listing admin tools are excluded.
- **config and env:** `config get` (`--prop`), `set` (`--prop`, `--value`), `delete` (`--prop` or whole profile), `delete-profile` (requires `--profile`), `list`; `env get` (`--key`), `set` (`--key`, `--value`), `delete` (`--key` or whole environment), `list`.
- **dev and server:** `chronos dev` (`--demo`, `--skip-time`, `--skip-time-step`, `--port`, `--ui-port` defaulting to `--port` + 1000, `--ip`, `--ui-ip` defaulting to `--ip`, `--headless`, `--metrics-port`, `--http-port`, `--namespace` repeatable, `--indexed-attribute` repeatable as `KEY=TYPE`, `--dynamic-config-value`, `--ui-codec-endpoint`, `--ui-asset-path`, `--ui-public-path`, `--ui-disable-news-fetch`, `--log-config`, `--data-dir` or `CHRONOS_DATABASE_URL`), `chronos server`, `chronos migrate`. The reference SQLite-specific flags (`--db-filename`, `--sqlite-pragma`) are excluded because Chronos is Postgres-only; local Postgres is supplied through `CHRONOS_DATABASE_URL` or Docker.
- **Chronos+:** `jobs enqueue|list|retry|cancel`, `definition apply|list|delete`, `approval list|decide`, `quota get|set`, `alert list|set|delete|test`, `triggers list|delete`, `apply -f` (`--dry-run`, `--prune`), `new --lang go|ts`, `check ./...`, `bench`, `apikey create|list|revoke`, `dynamicconfig list|get|set`, `offload gc` (`--dry-run`). `activity-rule` and `worker settings` commands are listed in the activity and worker groups above.

---

## Appendix I. Metrics, UI and Security Reference

### I.1 Service metrics (all prefixed `chronos_`)

| Area | Metric families and labels |
| --- | --- |
| Service | `chronos_service_requests_total{service_name,operation,namespace}`, `chronos_service_latency_seconds{service_name,operation,namespace}`, `chronos_service_latency_userlatency_seconds{service_name,operation,namespace}`, `chronos_service_errors_total{service_name,operation,namespace,error_type,cause}`, `chronos_client_errors_total{service_name,service_role,operation}`. `service_name` takes service-role values `gateway`, `engine`, `dispatcher`, `background` (mapped from the reference service roles); `client_errors` counts failed requests between roles. |
| Polling and dispatch | `chronos_poll_success_total{task_queue,type}`, `chronos_poll_timeouts_total{task_queue,type}`, `chronos_no_poller_tasks{task_queue,type}`, `chronos_async_match_latency_seconds{task_queue,type}`, `chronos_task_latency_schedule_seconds{task_queue,type}`, `chronos_task_latency_queue_seconds{task_queue,type}`, `chronos_task_latency_load_seconds{task_queue,type}`, `chronos_task_latency_processing_seconds{task_queue,type}`, `chronos_queue_latency_schedule_seconds{task_queue,type}`, `chronos_task_attempts_total{task_queue,type}`, `chronos_workflow_task_requests_total`, `chronos_workflow_task_errors_total{cause}`, `chronos_workflow_task_attempts_total`, `chronos_workflow_task_latency_seconds`, `chronos_workflow_task_replay_seconds`, `chronos_workflow_task_completion_paginated_bytes`, `chronos_workflow_task_completion_buffer_inflight_bytes`, `chronos_workflow_task_completion_buffer_lost_total{reason}`, `chronos_early_heartbeat_buffered_input_total`, `chronos_early_heartbeat_estimated_first_input_total`, `chronos_early_heartbeat_results_total{outcome}`, `chronos_early_heartbeat_dispatch_latency_seconds`, `chronos_early_heartbeat_dispatch_inflight`, `chronos_speculative_workflow_task_commits_total{reason}`, `chronos_speculative_workflow_task_discards_total`, `chronos_activity_task_requests_total`, `chronos_activity_task_errors_total{cause}`, `chronos_task_queue_backlog{task_queue,type}`, `chronos_task_queue_oldest_age_seconds{task_queue,type}`, `chronos_priority_dispatch_total{priority}`, `chronos_fairness_key_dispatch_total`, `chronos_eager_start_total{type}`, `chronos_task_queue_rate_limited_total`, `chronos_poller_scaling_decisions_total{namespace,task_queue,type,partition,decision,reason}`, `chronos_session_worker_bindings_total{action}`, `chronos_session_worker_queue_drained_total{queue_kind}` |
| Persistence | `chronos_persistence_requests_total{service_name,operation}`, `chronos_persistence_errors_total{service_name,operation,error_type,cause}` (the reference per-type persistence error family maps to this metric with `error_type`), `chronos_persistence_latency_seconds{service_name,operation}` |
| Workflow outcomes | `chronos_workflow_success_total`, `chronos_workflow_failed_total`, `chronos_workflow_cancel_total`, `chronos_workflow_timeout_total`, `chronos_workflow_terminate_total`, `chronos_workflow_continued_as_new_total`, `chronos_nondeterminism_errors_total`, `chronos_history_events_appended_total`, `chronos_history_size_bytes_at_close` |
| Timers and schedules | `chronos_timer_lag_seconds`, `chronos_outbox_lag_seconds`, `chronos_schedule_action_success_total`, `chronos_schedule_missed_catchup_window_total`, `chronos_schedule_buffer_overruns_total`, `chronos_schedule_rate_limited_total`, `chronos_schedule_skipped_overlap_total`, `chronos_schedule_buffer_size`, `chronos_schedule_active_count` |
| Rate limits and quotas | `chronos_rate_limit_rejections_total{cause}`, `chronos_quota_usage{kind}`, `chronos_quota_exceeded_total{kind}` |
| Archival and offload | `chronos_archival_success_total`, `chronos_archival_failures_total`, `chronos_offload_store_latency_seconds`, `chronos_offload_retrieve_latency_seconds`, `chronos_offload_errors_total` |
| Dynamic config | `chronos_dynamic_config_reload_errors_total`, `chronos_dynamic_config_last_reload_seconds` |
| Replication | `chronos_replication_stream_stuck`, `chronos_replication_stream_error`, `chronos_replication_dlq_enqueue_failed`, `chronos_replication_tasks_lag`, `chronos_replication_latency_seconds`, `chronos_replication_tasks_recv_backlog`, `chronos_replication_tasks_applied_total`, `chronos_replication_task_errors_discarded_total`, `chronos_catchup_ready_shard_count`, `chronos_catchup_not_ready_shard_count`, `chronos_handover_ready_shard_count`, `chronos_handover_wait_latency_seconds`, `chronos_client_redirection_requests_total`, `chronos_client_redirection_errors_total` |
| Bridge | `chronos_bridge_requests_total{service,operation}`, `chronos_bridge_latency_seconds`, `chronos_bridge_request_preprocess_errors_total`, `chronos_bridge_completion_requests_total`, `chronos_bridge_completion_latency_seconds`, `chronos_bridge_completion_request_preprocess_errors_total` (Chronos bridge-extension metrics, not reference-mapped: `chronos_bridge_circuit_breaker_state{endpoint}`, `chronos_bridge_callbacks_delivered_total`, `chronos_bridge_callbacks_failed_total`, `chronos_bridge_pending_operations`) |
| Bridge machinery | `chronos_dynamic_worker_pool_scheduler_enqueued_tasks_total`, `chronos_dynamic_worker_pool_scheduler_dequeued_tasks_total`, `chronos_dynamic_worker_pool_scheduler_rejected_tasks_total`, `chronos_dynamic_worker_pool_scheduler_buffer_size`, `chronos_dynamic_worker_pool_scheduler_active_workers`, `chronos_rate_limited_task_runnable_wait_time_seconds`, `chronos_circuit_breaker_executable_blocked_total` (mapping the reference dynamic-worker-pool scheduler, rate-limit and circuit-breaker families), plus Chronos bridge-extension metrics, not reference-mapped: `chronos_bridge_outbound_requests_total`, `chronos_bridge_outbound_latency_seconds`, `chronos_bridge_callback_outbound_requests_total`, `chronos_bridge_callback_outbound_latency_seconds` |
| Update callbacks | `chronos_update_callbacks_attached_total`, `chronos_update_callbacks_fired_total{outcome}`, `chronos_update_callbacks_failed_total`, `chronos_update_callbacks_dropped_total` |
| Namespace restore | `chronos_namespace_restore_refresh_failures_total`, `chronos_namespace_restore_refresh_throttled_total`, `chronos_namespace_restore_skipped_total`, plus restore state/progress metrics derived from the restore record |
| Workers and registry | `chronos_worker_heartbeats_total`, `chronos_worker_registry_size`, `chronos_worker_shutdown_total`, `chronos_worker_slots_used{type}`, `chronos_worker_slots_available{type}`, `chronos_worker_settings_updated_total`, `chronos_worker_activity_binding_changes_total{operation}`, `chronos_worker_activity_lease_expired_total` |
| Activity rules and virtual time | `chronos_activity_rules_total{state}`, `chronos_activity_rules_matched_total{rule_id}`, `chronos_activity_rules_force_scan_items_total`, `chronos_virtual_time_transitions_total`, `chronos_virtual_time_skipped_seconds`, `chronos_virtual_time_transition_errors_total`, `chronos_virtual_time_fast_forward_completed_total`, `chronos_virtual_time_fast_forward_failed_total{reason}` |
| Chronos extras | `chronos_jobs_enqueued_total`, `chronos_jobs_running`, `chronos_jobs_retried_total`, `chronos_jobs_dead_total`, `chronos_concurrency_group_wait_seconds`, `chronos_stream_publish_total`, `chronos_stream_poll_total`, `chronos_alert_rules_fired_total{rule,kind}`, `chronos_webhook_deliveries_total{status}`, `chronos_approvals_open` |

### I.2 SDK metrics

All SDK metrics carry the prefix `chronos_sdk_` and tags `namespace`, `task_queue`, `worker_type` (`ActivityWorker`, `WorkflowWorker`, `InlineActivityWorker`, `BridgeWorker`), `poller_type` (`workflow_task`, `affinity_workflow_task`, `activity_task`, `bridge_task`), `activity_type`, `workflow_type`, `operation`, `status_code`, `cause`, and where applicable `failure_reason`. Reference tag and poller names are mapped to these Chronos names. Emit through Prometheus, StatsD or OpenMetrics (T17); Go and Java export durations in seconds and core-style SDKs in milliseconds, documented per metric.

- **Client:** `request_total`, `request_failure_total`, `request_latency_seconds`, `request_resource_exhausted_total`, `long_request_total`, `long_request_failure_total`, `long_request_latency_seconds`, `long_request_resource_exhausted_total`.
- **Worker:** `worker_start_total`, `num_pollers{poller_type}`, `poller_start_total`, `poller_scaling_decision_total{decision}`, `poller_target_count`, `worker_task_slots_available{worker_type}`, `worker_task_slots_used{worker_type}`, `resource_slots_cpu_usage`, `resource_slots_mem_usage`, `unregistered_activity_invocation_total`, `corrupted_signals_total`.
- **Workflow:** `workflow_completed_total`, `workflow_failed_total`, `workflow_canceled_total`, `workflow_rollover_total` (maps the reference rollover metric family), `workflow_endtoend_latency_seconds`, `workflow_active_thread_count`, `workflow_task_execution_failed_total{failure_reason}`, `workflow_task_execution_latency_seconds`, `workflow_task_replay_latency_seconds`, `workflow_task_schedule_to_start_latency_seconds`, `workflow_task_queue_poll_empty_total`, `workflow_task_queue_poll_succeed_total`, `affinity_cache_hit_total`, `affinity_cache_miss_total`, `affinity_cache_size`, `affinity_cache_total_forced_eviction_total`. `workflow_task_execution_failed_total` failure reasons include `NonDeterminismError`, `GrpcMessageTooLarge`, `PayloadsTooLarge`, `RequestTooLarge`, `ExternalStorageError` and `WorkflowError`.
- **Activity:** `activity_execution_cancelled_total`, `activity_execution_failed_total{failure_reason}`, `activity_execution_latency_seconds`, `activity_succeed_endtoend_latency_seconds`, `activity_schedule_to_start_latency_seconds`, `activity_task_error_total`, `activity_poll_no_task_total`. Regular activity `failure_reason` values are `PayloadsTooLarge`, `ExternalStorageError` and `ActivityError`; `timeout` is not a regular activity failure reason. The separate inline activity metric uses `timeout` and `ActivityError`.
- **Bridge:** `bridge_poll_no_task_total`, `bridge_task_schedule_to_start_latency_seconds`, `bridge_task_execution_failed_total{failure_reason}`, `bridge_task_execution_latency_seconds`, `bridge_task_endtoend_latency_seconds`. `failure_reason` values include `handler_error_TYPE`, `timeout`, `operation_failed`, `operation_canceled` and `internal_sdk_error`. The reference SDK bridge task poll/execution metric names map to this bridge metric family, and `resource_slots_cpu_usage`/`resource_slots_mem_usage` are emitted where the runtime exposes resource-slot measurements (reference Core and Java; Go when a slot provider reports them).
- **Inline activities:** `inline_activity_execution_cancelled_total`, `inline_activity_execution_failed_total{failure_reason}`, `inline_activity_execution_latency_seconds`, `inline_activity_succeed_endtoend_latency_seconds`, `inline_activity_total`. `failure_reason` values include `timeout` and `ActivityError` (the reference local-activity metric family maps here).

### I.3 Web UI behavior and configuration (T01, T27)

- Workflow list with filter bar, query validation, saved views (live in browser storage, at most 20 per browser, names at most 255 characters, one default view per page, shareable URL, absolute or relative time ranges), bulk actions and the failure watchlist view (default threshold 5 consecutive workflow-task failures, dynamic config, 0 disables).
- Workflow detail with summary, principal, virtual-time info and fast-forward controls when enabled, history (Timeline, All, Compact and raw JSON, event grouping, download, import at `/import/events` enabled only in local development and for one workflow at a time), relationships (parent and children tree), pending activities with pause, reset and update-options controls, session placement/binding indicator and PauseInfo source badge (manual or rule with rule ID), pending children, pending updates and update completion callbacks, pending bridge calls, pending callbacks, queries including `__stack_trace` and `__chronos_metadata`, panels for signal, update (including callback/link options), cancel, terminate, reset, pause and unpause, start workflow like this one, a metadata tab showing static summary and details plus dynamic current details and links, and a workers tab showing pollers, poller groups, target/current poller counts and session/activity bindings.
- Task queues (pollers, poller pools and scaling information, poller groups, loaded single-session queues, backlog, priority and fairness stats, configuration editor), schedules (with matching-time preview, last result and failure, virtual-time info), namespaces (retention, archival, global settings, capabilities and limits, custom aliases, replication state and failover action, soft delete, restore status/progress/ETA and restore action), batch operations, bridge endpoints and calls (callback states, links, poll stages, circuit breaker), releases (builds, ramp, drainage, metadata, compute config), archival browser, Direct Activities with callbacks/links and a Principals section, worker registry with session options, activity bindings, poller pools, drain state and a settings editor, activity rules (list/create/delete/trigger, force-scan status, active/expired), alert rules and events, approvals, jobs, quotas and definitions. The local-development-only example workbench (`/namespaces/:namespace/catalog` and `/catalog/:exampleId`) is hidden outside development+local runtime settings (404 otherwise), supports URL-synced filters, worker start command and example run; it is separate from workflow catalog listings. `/namespaces/:namespace/agents` is informational only and has no runtime controls (T34/X16 own durable agent features).
- **Environment and file configuration:** environment variables use the `CHRONOS_` prefix for every reference UI environment variable (wire-name mapping in T10). Core settings: `CHRONOS_ADDRESS` (backend address), `CHRONOS_UI_PORT` (listen port; config-file default 8233, single-binary/Docker default 8080), `CHRONOS_UI_ENABLED` (default false when embedded as a library, true in the Docker image), `CHRONOS_UI_HOST`, `CHRONOS_UI_PUBLIC_PATH`, `CHRONOS_UI_ASSET_PATH`, `CHRONOS_UI_DISTRIBUTION` and `CHRONOS_UI_DISTRIBUTION_VERSION` (custom UI asset distribution selection), `CHRONOS_FORWARD_HEADERS` (forward selected request headers to the backend), `CHRONOS_HIDE_LOGS`, `CHRONOS_DEFAULT_NAMESPACE`, `CHRONOS_SHOW_SYSTEM_NAMESPACE` (default false), `CHRONOS_FEEDBACK_URL`, `CHRONOS_DISABLE_NEWS_FETCH`, `CHRONOS_NOTIFY_ON_NEW_VERSION`, `CHRONOS_NAV_COLLAPSED_BY_DEFAULT`, `CHRONOS_HIDE_WORKFLOW_QUERY_ERRORS` and `CHRONOS_REFRESH_WORKFLOW_COUNTS_DISABLED`. Config-file keys exist for `host`, `port`, `enableUi`, `publicPath`, `uiAssetPath`, `distribution`, `distributionVersion`, `forwardHeaders`, `hideLogs`, `defaultNamespace`, `feedbackUrl`, `showSystemNamespace` (mapped from the reference key in T10), `disableNewsFetch`, `notifyOnNewVersion`, `navCollapsedByDefault`, `hideWorkflowQueryErrors`, `refreshWorkflowCountsDisabled` and the settings below. `refreshInterval` is the UI **configuration-file reload interval**, default 0 seconds (disabled), not a data refresh interval; live data updates arrive over SSE. `cloudUi` selects the separate managed-cloud web experience and is excluded; self-hosted configuration ignores it.
- **Write actions:** `CHRONOS_DISABLE_WRITE_ACTIONS` / `disableWriteActions` disables every write action and overrides per-action keys; the UI server rejects write requests to its HTTP API while query endpoints still work. Per-action keys default false (actions enabled unless disabled): `CHRONOS_DISABLE_WORKFLOW_TERMINATE`, `CHRONOS_DISABLE_WORKFLOW_CANCEL`, `CHRONOS_DISABLE_WORKFLOW_SIGNAL`, `CHRONOS_DISABLE_WORKFLOW_UPDATE`, `CHRONOS_DISABLE_WORKFLOW_RESET`, `CHRONOS_DISABLE_WORKFLOW_PAUSE`, `CHRONOS_DISABLE_BATCH_ACTIONS`, `CHRONOS_DISABLE_START_WORKFLOW`, `CHRONOS_DISABLE_ACTIVITY_COMMANDS`; config-file file/JSON equivalents exist.
- **OIDC login:** `auth.enabled` defaults false. When enabled, the providers list is supported but only the first provider is used; a provider has `label`, `type` (only `oidc`), `providerUrl`, optional `issuerUrl` when it differs from the provider URL, `clientId`, `clientSecret`, `callbackUrl`, optional `scopes` and an `options` map. `redirectToProvider` defaults false; `maxSessionDuration` empty means no maximum; `useIdTokenAsBearer` defaults false; `refreshTokenDuration` applies to opaque tokens (JWT tokens use their expiry, and when neither is available the session assumes 7 days).
- **CORS, TLS and codec:** `allowOrigins` config default is empty (no cross-origin requests) and the Docker image default allows `http://localhost:8080`; `unsafeAllowAllOrigins` defaults false and `cookieInsecure` defaults false. TLS to the backend accepts `caFile`, `certFile`, `keyFile`, `caData`, `certData`, `keyData`, `enableHostVerification` (default false) and `serverName`; `uiServerTLS` starts HTTPS only when both `certFile` and `keyFile` are set. Codec settings: `endpoint`, `passAccessToken`, `includeCredentials`, `defaultErrorMessage` and `defaultErrorLink`. Time display is UTC, local or relative. System namespace defaults to `chronos-system`.
- UI server-side SSO/OIDC is an open-source feature and is implemented; only the management of accounts inside the managed cloud service is out of scope.

### I.4 Security model

- **Authentication:** API keys (N02), JWT and OIDC (N03), mTLS (N04). Clients and workers set `identity` themselves; the server sets the principal from verified credentials for N08 and clients cannot override it.
- **Authorization:** a pluggable `Authorizer` receives the verified claims, the target (namespace, API, task queue) and returns allow or deny. A pluggable `ClaimMapper` converts raw credentials (token, certificate subject) into claims (subject, system role, per-namespace roles). Roles: `admin`, `operator`, `writer`, `reader`, `worker`, `none`; `operator` bundles workflow operations and schedules as a Chronos extension and maps to the reference `read`/`write`/`worker`/`admin` permission set. The reference `Authorizer` requires a system role for cluster-scoped APIs; a namespace role never grants cluster-scoped access, and the UI needs cluster read permission to load. A JWT token is `Bearer <token>`; the default claims expect `permissions` entries formatted `namespace:permission` where permission is `read`, `write`, `worker` or `admin`, with `chronos-system:read|write|worker|admin` mapping to the system role; the last permission for one namespace overrides earlier entries in the default claim mapper (a custom mapper may choose another rule), and a configurable claim name is allowed. JWKS key sources are `keySourceURIs` with a `refreshInterval`; audience and header name are configurable. If no authorizer is configured the server uses a no-op authorizer that allows every call, so production deployments must enable the reference authorizer or a custom one. Multi-cluster outbound replication authenticates with a token provider and requires TLS; remote cluster auth is fail-closed when `remoteClusterAuth.require` is true.
- **Transport security:** separate `internode` and `gateway` TLS sections each accept certificate and key files, `requireClientAuth`, and client CA files/data; outbound clients accept `serverName` and root CA files. mTLS covers cross-namespace and cross-cluster bridge traffic (calls, cancels and callbacks).
- **Data protection:** payload codecs for client-side encryption with key IDs in payload metadata for rotation, a codec endpoint whose CORS and authorization settings the UI honors, and payload offload (D02) running after the codec so offloaded payloads are already encrypted. Indexed attributes are never encrypted and must not hold secrets. The README and UI say so. Principal attribution (N08) records type and name at write time plus an optional opaque `auth_context` supplied by the authorizer; `auth_context` must not contain sensitive data because a principal may be persisted in history, API responses return only resolved type and name-at-write-time snapshots, and email addresses can appear in principals, so treat them as PII for retention and access control. Bridge endpoint access policies are default-deny allowlists in Chronos and are enforced before routing; bridge handler callbacks can only call operations in the source call's own namespace and never take an endpoint, with source context encoded by the client converter and bounded by callback limits. With `use_existing`, an existing execution keeps its original bridge serialization context (or no context), so IDs must be unique per endpoint and never shared across endpoints; asymmetric endpoint-specific codecs must include a key identifier in payload metadata for contextless legacy reads. Virtual time (W29) is a testing facility and is denied unless its namespace feature flags are enabled; enabling it does not bypass authorization, and workflow/schedule data still expires by namespace retention.

---

<!-- BEGIN GENERATED I.5 METRIC REFERENCE -->
### I.5 Complete service and SDK metric reference

Every service and SDK metric in the pinned source is mapped to its `chronos_` or `chronos_sdk_` name. Service names derive from the pinned metric definitions with Chronos terminology (`catalog`, `affinity`, `annotations`, `bridge`, `rollover`, `inline activity`); SDK names cover the Go constants plus the documented Core/Java metrics. Counters end in `_total` and timers/histograms end in `_seconds` where appropriate. Labels and failure reasons are specified in I.1 and I.2.

#### I.5.1 Service metrics (678)

| Chronos metric | Type |
| --- | --- |
| `chronos_accept_workflow_update_message_total` | counter |
| `chronos_ack_level_update_failed_total` | counter |
| `chronos_ack_level_update_total` | counter |
| `chronos_acquire_lock_failed_total` | counter |
| `chronos_acquire_shards_count` | counter |
| `chronos_acquire_shards_latency_seconds` | timer |
| `chronos_action_total` | counter |
| `chronos_activity_cancel_total` | counter |
| `chronos_activity_eager_execution_total` | counter |
| `chronos_activity_end_to_end_latency_seconds` | timer |
| `chronos_activity_fail_total` | counter |
| `chronos_activity_failure_total_size` | histogram |
| `chronos_activity_heartbeat_count` | counter |
| `chronos_activity_info_count` | histogram |
| `chronos_activity_info_size` | histogram |
| `chronos_activity_pause_total` | counter |
| `chronos_activity_payload_size_total` | counter |
| `chronos_activity_reset_total` | counter |
| `chronos_activity_schedule_to_close_latency_seconds` | timer |
| `chronos_activity_start_to_close_latency_seconds` | timer |
| `chronos_activity_success_total` | counter |
| `chronos_activity_task_fail_total` | counter |
| `chronos_activity_task_timeout_total` | counter |
| `chronos_activity_terminate_total` | counter |
| `chronos_activity_timeout_total` | counter |
| `chronos_activity_unpause_total` | counter |
| `chronos_activity_update_options_total` | counter |
| `chronos_add_indexed_attributes_failures_total` | counter |
| `chronos_add_indexed_attributes_workflow_failure_total` | counter |
| `chronos_add_indexed_attributes_workflow_success_total` | counter |
| `chronos_annotations_size` | histogram |
| `chronos_approximate_backlog_age_seconds` | gauge |
| `chronos_approximate_backlog_count` | gauge |
| `chronos_archival_task_invalid_uri_total` | counter |
| `chronos_archiver_archive_latency_seconds` | timer |
| `chronos_archiver_archive_target_latency_seconds` | timer |
| `chronos_asyncmatch_latency_seconds` | timer |
| `chronos_auto_reset_point_corruption_total` | counter |
| `chronos_auto_reset_points_exceed_limit_total` | counter |
| `chronos_batchable_task_batch_count` | gauge |
| `chronos_batcher_operation_errors_total` | counter |
| `chronos_batcher_processor_errors_total` | counter |
| `chronos_batcher_processor_requests_total` | counter |
| `chronos_blob_size_error_total` | counter |
| `chronos_bridge_activity_start_with_context_total` | counter |
| `chronos_bridge_activity_use_existing_total` | counter |
| `chronos_bridge_completion_latency_seconds` | timer |
| `chronos_bridge_completion_request_preprocess_errors_total` | counter |
| `chronos_bridge_completion_requests_total` | counter |
| `chronos_bridge_latency_seconds` | timer |
| `chronos_bridge_request_errors_total` | counter |
| `chronos_bridge_request_preprocess_errors_total` | counter |
| `chronos_bridge_requests_total` | counter |
| `chronos_bridge_task_requests_total` | counter |
| `chronos_bridge_workflow_start_with_context_total` | counter |
| `chronos_bridge_workflow_update_with_context_total` | counter |
| `chronos_bridge_workflow_use_existing_total` | counter |
| `chronos_buffer_throttle_count` | counter |
| `chronos_buffered_events_count` | histogram |
| `chronos_buffered_events_size` | histogram |
| `chronos_business_id_reuse_rate_limited_total` | counter |
| `chronos_cache_entry_age_on_eviction_seconds` | timer |
| `chronos_cache_entry_age_on_get_seconds` | timer |
| `chronos_cache_errors_total` | counter |
| `chronos_cache_latency_seconds` | timer |
| `chronos_cache_miss_total` | counter |
| `chronos_cache_pinned_usage` | gauge |
| `chronos_cache_requests_total` | counter |
| `chronos_cache_size` | gauge |
| `chronos_cache_ttl_seconds` | timer |
| `chronos_cache_usage` | gauge |
| `chronos_cassandra_init_session_latency_seconds` | timer |
| `chronos_cassandra_session_refresh_failures_total` | counter |
| `chronos_catalog_archiver_archive_non_retryable_error_total` | counter |
| `chronos_catalog_archiver_archive_success_total` | counter |
| `chronos_catalog_archiver_archive_transient_error_total` | counter |
| `chronos_catalog_archiver_blob_exists_total` | counter |
| `chronos_catalog_list_workflows_query_length` | histogram |
| `chronos_catalog_persistence_error_with_type_total` | counter |
| `chronos_catalog_persistence_errors_total` | counter |
| `chronos_catalog_persistence_latency_seconds` | timer |
| `chronos_catalog_persistence_requests_total` | counter |
| `chronos_catalog_persistence_resource_exhausted_total` | counter |
| `chronos_catchup_not_ready_shard_count` | gauge |
| `chronos_catchup_ready_shard_count` | gauge |
| `chronos_certificates_expired` | gauge |
| `chronos_certificates_expiring` | gauge |
| `chronos_chasm_incoming_signal_duplicate_total` | counter |
| `chronos_chasm_incoming_signal_written_total` | counter |
| `chronos_chasm_logical_task_count` | histogram |
| `chronos_chasm_logical_task_count_exceeded_total` | counter |
| `chronos_chasm_pure_task_errors_total` | counter |
| `chronos_chasm_pure_task_not_invalidated_total` | counter |
| `chronos_chasm_pure_task_requests_total` | counter |
| `chronos_chasm_request_id_evicted_total` | counter |
| `chronos_chasm_total_size` | histogram |
| `chronos_child_execution_not_found_total` | counter |
| `chronos_child_info_count` | histogram |
| `chronos_child_info_size` | histogram |
| `chronos_child_workflow_completion_recovery_attempts_total` | counter |
| `chronos_child_workflow_completion_recovery_chain_mismatch_total` | counter |
| `chronos_child_workflow_resend_attempts_total` | counter |
| `chronos_child_workflow_resend_failures_total` | counter |
| `chronos_child_workflow_resend_latency_seconds` | timer |
| `chronos_child_workflow_resend_limited_total` | counter |
| `chronos_child_workflow_resend_skipped_total` | counter |
| `chronos_circuit_breaker_executable_blocked_total` | counter |
| `chronos_client_duplicated_redirects_total` | counter |
| `chronos_client_errors_total` | counter |
| `chronos_client_latency_seconds` | timer |
| `chronos_client_redirection_errors_total` | counter |
| `chronos_client_redirection_latency_seconds` | timer |
| `chronos_client_redirection_requests_total` | counter |
| `chronos_client_requests_total` | counter |
| `chronos_closed_workflow_buffer_event_counter_total` | counter |
| `chronos_command_total` | counter |
| `chronos_complete_workflow_task_affinity_disabled_count` | counter |
| `chronos_complete_workflow_task_affinity_enabled_count` | counter |
| `chronos_concurrency_update_failure_total` | counter |
| `chronos_condition_failed_errors_total` | counter |
| `chronos_consistent_query_timeout_total` | counter |
| `chronos_data_loss_errors_total` | counter |
| `chronos_dd_cluster_metadata_callback_lock_latency_seconds` | timer |
| `chronos_dd_cluster_metadata_lock_latency_seconds` | timer |
| `chronos_dd_current_suspected_deadlocks` | gauge |
| `chronos_dd_namespace_registry_lock_latency_seconds` | timer |
| `chronos_dd_shard_controller_lock_latency_seconds` | timer |
| `chronos_dd_shard_io_semaphore_latency_seconds` | timer |
| `chronos_dd_shard_lock_latency_seconds` | timer |
| `chronos_dd_suspected_deadlocks_total` | counter |
| `chronos_delete_executions_failure_total` | counter |
| `chronos_delete_executions_not_found_total` | counter |
| `chronos_delete_executions_success_total` | counter |
| `chronos_deployment_version_missing_from_user_data_total` | counter |
| `chronos_deprecated_worker_versioning_poll_total` | counter |
| `chronos_describe_workflow_signal_backlinks_total` | counter |
| `chronos_direct_query_dispatch_affinity_latency_seconds` | timer |
| `chronos_direct_query_dispatch_affinity_success_total` | counter |
| `chronos_direct_query_dispatch_clear_stickiness_latency_seconds` | timer |
| `chronos_direct_query_dispatch_clear_stickiness_success_total` | counter |
| `chronos_direct_query_dispatch_latency_seconds` | timer |
| `chronos_direct_query_dispatch_non_affinity_latency_seconds` | timer |
| `chronos_direct_query_dispatch_non_affinity_success_total` | counter |
| `chronos_direct_query_dispatch_timeout_before_non_affinity_total` | counter |
| `chronos_dlq_message_count` | gauge |
| `chronos_dlq_writes_total` | counter |
| `chronos_duplicate_replication_events_total` | counter |
| `chronos_dynamic_config_update_failure` | gauge |
| `chronos_dynamic_rate_limit_multiplier` | gauge |
| `chronos_dynamic_worker_pool_scheduler_active_workers` | gauge |
| `chronos_dynamic_worker_pool_scheduler_buffer_size` | gauge |
| `chronos_dynamic_worker_pool_scheduler_dequeued_tasks_total` | counter |
| `chronos_dynamic_worker_pool_scheduler_enqueued_tasks_total` | counter |
| `chronos_dynamic_worker_pool_scheduler_rejected_tasks_total` | counter |
| `chronos_eager_dispatch_requests_sent_total` | counter |
| `chronos_eager_dispatch_requests_total` | counter |
| `chronos_eager_dispatch_results_total` | counter |
| `chronos_elasticsearch_bulk_processor_bulk_request_took_latency_seconds` | timer |
| `chronos_elasticsearch_bulk_processor_bulk_size` | histogram |
| `chronos_elasticsearch_bulk_processor_commit_latency_seconds` | timer |
| `chronos_elasticsearch_bulk_processor_corrupted_data_total` | counter |
| `chronos_elasticsearch_bulk_processor_duplicate_request_total` | counter |
| `chronos_elasticsearch_bulk_processor_errors_total` | counter |
| `chronos_elasticsearch_bulk_processor_queued_requests` | histogram |
| `chronos_elasticsearch_bulk_processor_request_latency_seconds` | timer |
| `chronos_elasticsearch_bulk_processor_requests_total` | counter |
| `chronos_elasticsearch_bulk_processor_wait_add_latency_seconds` | timer |
| `chronos_elasticsearch_bulk_processor_wait_start_latency_seconds` | timer |
| `chronos_elasticsearch_custom_order_by_clause_counter_total` | counter |
| `chronos_elasticsearch_document_generate_failures_counter_total` | counter |
| `chronos_elasticsearch_document_parse_failures_counter_total` | counter |
| `chronos_empty_completion_commands_total` | counter |
| `chronos_encounter_not_found_workflow_count` | counter |
| `chronos_encounter_pass_retention_workflow_count` | counter |
| `chronos_encounter_zombie_workflow_count` | counter |
| `chronos_event_blob_size` | histogram |
| `chronos_event_reapply_skipped_count` | counter |
| `chronos_execution_force_terminations_total` | counter |
| `chronos_execution_info_size` | histogram |
| `chronos_execution_queue_scheduler_queue_count` | gauge |
| `chronos_execution_queue_scheduler_queue_wait_time_seconds` | timer |
| `chronos_execution_queue_scheduler_submit_rejected_total` | counter |
| `chronos_execution_queue_scheduler_task_latency_seconds` | timer |
| `chronos_execution_queue_scheduler_tasks_completed_total` | counter |
| `chronos_execution_queue_scheduler_tasks_failed_total` | counter |
| `chronos_execution_queue_scheduler_tasks_submitted_total` | counter |
| `chronos_execution_state_size` | histogram |
| `chronos_execution_time_skipping_config_updated_count` | counter |
| `chronos_execution_time_skipping_transitioned_count` | counter |
| `chronos_execution_time_skipping_transitioned_error_count` | counter |
| `chronos_executions_outstanding` | gauge |
| `chronos_executor_deferred_total` | counter |
| `chronos_executor_done_total` | counter |
| `chronos_executor_dropped_total` | counter |
| `chronos_executor_err_total` | counter |
| `chronos_external_payload_upload_size` | histogram |
| `chronos_failed_workflow_tasks_total` | counter |
| `chronos_fair_reader_stuck_detected_total` | counter |
| `chronos_fairness_key_count_estimate` | gauge |
| `chronos_finalizer_items_completed_total` | counter |
| `chronos_finalizer_items_unfinished_total` | counter |
| `chronos_finalizer_latency_seconds` | timer |
| `chronos_finalizer_run_timeouts_total` | counter |
| `chronos_finalizer_runs_total` | counter |
| `chronos_force_loaded_task_queue_partition_unnecessarily_count` | counter |
| `chronos_force_loaded_task_queue_partitions_count` | counter |
| `chronos_forward_task_errors_total` | counter |
| `chronos_forwarded_per_tl_total` | counter |
| `chronos_forwarded_total` | counter |
| `chronos_generate_replication_tasks_latency_seconds` | timer |
| `chronos_get_engine_for_shard_errors_total` | counter |
| `chronos_get_engine_for_shard_latency_seconds` | timer |
| `chronos_gomaxprocs` | gauge |
| `chronos_handover_ready_shard_count` | gauge |
| `chronos_handover_wait_latency_seconds` | timer |
| `chronos_header_size` | histogram |
| `chronos_heartbeat_timeout_total` | counter |
| `chronos_history_archiver_archive_non_retryable_error_total` | counter |
| `chronos_history_archiver_archive_success_total` | counter |
| `chronos_history_archiver_archive_transient_error_total` | counter |
| `chronos_history_archiver_blob_exists_total` | counter |
| `chronos_history_archiver_blob_size` | histogram |
| `chronos_history_archiver_duplicate_archivals_total` | counter |
| `chronos_history_archiver_history_size` | histogram |
| `chronos_history_archiver_total_upload_size` | histogram |
| `chronos_history_count` | histogram |
| `chronos_history_event_notification_fail_delivery_count` | counter |
| `chronos_history_event_notification_fanout_latency_seconds` | timer |
| `chronos_history_event_notification_inflight_message_gauge` | gauge |
| `chronos_history_event_notification_queueing_latency_seconds` | timer |
| `chronos_history_passive_replication_test_hook_total` | counter |
| `chronos_history_principal_size_skipped_total` | counter |
| `chronos_history_principal_size_total` | counter |
| `chronos_history_size` | histogram |
| `chronos_history_workflow_execution_cache_latency_seconds` | timer |
| `chronos_history_workflow_execution_cache_lock_hold_duration_seconds` | timer |
| `chronos_host_health` | gauge |
| `chronos_host_rps_limit` | gauge |
| `chronos_http_service_requests_total` | counter |
| `chronos_indexed_attributes_size` | histogram |
| `chronos_invalid_task_queue_name_total` | counter |
| `chronos_invalid_task_queue_partition_total` | counter |
| `chronos_lease_failures_total` | counter |
| `chronos_lease_requests_total` | counter |
| `chronos_loaded_physical_task_queue_count` | gauge |
| `chronos_loaded_task_queue_count` | gauge |
| `chronos_loaded_task_queue_family_count` | gauge |
| `chronos_loaded_task_queue_partition_count` | gauge |
| `chronos_local_to_local_matches_total` | counter |
| `chronos_local_to_remote_matches_total` | counter |
| `chronos_lock_latency_seconds` | timer |
| `chronos_lock_requests_total` | counter |
| `chronos_membership_changed_count` | counter |
| `chronos_memory_allocated` | gauge |
| `chronos_memory_frees` | gauge |
| `chronos_memory_gc_pause_ms_seconds` | timer |
| `chronos_memory_heap` | gauge |
| `chronos_memory_heap_objects` | gauge |
| `chronos_memory_heapidle` | gauge |
| `chronos_memory_heapinuse` | gauge |
| `chronos_memory_heapreleased` | gauge |
| `chronos_memory_mallocs` | gauge |
| `chronos_memory_num_gc` | histogram |
| `chronos_memory_num_gc_last` | gauge |
| `chronos_memory_pause_total_ns_last` | gauge |
| `chronos_memory_stack` | gauge |
| `chronos_multiple_completion_commands_total` | counter |
| `chronos_mutable_state_checksum_invalidated_total` | counter |
| `chronos_mutable_state_checksum_mismatch_total` | counter |
| `chronos_mutable_state_dirty_total` | counter |
| `chronos_mutable_state_size` | histogram |
| `chronos_namespace_dlq_ack_level` | gauge |
| `chronos_namespace_dlq_max_level` | gauge |
| `chronos_namespace_host_rps_limit` | gauge |
| `chronos_namespace_rate_limit_poll_wait_latency_seconds` | timer |
| `chronos_namespace_registry_refresh_failures_total` | counter |
| `chronos_namespace_registry_refresh_latency_seconds` | timer |
| `chronos_namespace_registry_slow_callbacks_total` | counter |
| `chronos_namespace_registry_watch_reconnections_total` | counter |
| `chronos_namespace_registry_watch_start_failures_total` | counter |
| `chronos_namespace_replication_apply_end_to_end_latency_seconds` | timer |
| `chronos_namespace_replication_apply_outcomes_total` | counter |
| `chronos_namespace_replication_chasm_apply_end_to_end_latency_seconds` | timer |
| `chronos_namespace_replication_chasm_apply_latency_seconds` | timer |
| `chronos_namespace_replication_chasm_apply_outcomes_total` | counter |
| `chronos_namespace_replication_chasm_local_pending_age_seconds` | timer |
| `chronos_namespace_replication_chasm_local_pending_threshold_exceeded_total` | counter |
| `chronos_namespace_replication_chasm_peer_pending_age_seconds` | timer |
| `chronos_namespace_replication_chasm_peer_pending_threshold_exceeded_total` | counter |
| `chronos_namespace_replication_dlq_enqueue_requests_total` | counter |
| `chronos_namespace_replication_shadow_completion_latency_seconds` | timer |
| `chronos_namespace_replication_shadow_completion_outcomes_total` | counter |
| `chronos_namespace_replication_shadow_preparation_outcomes_total` | counter |
| `chronos_namespace_replication_shadow_receive_comparison_outcomes_total` | counter |
| `chronos_namespace_replication_shadow_trigger_outcomes_total` | counter |
| `chronos_namespace_replication_task_ack_level` | gauge |
| `chronos_new_timer_notifications_total` | counter |
| `chronos_no_poller_tasks_total` | counter |
| `chronos_non_retryable_tasks_total` | counter |
| `chronos_num_goroutines` | gauge |
| `chronos_numshards_gauge` | gauge |
| `chronos_operation_total` | counter |
| `chronos_orphaned_child_workflow_replacement_total` | counter |
| `chronos_out_of_order_buffered_events_total` | counter |
| `chronos_pagination_token_branch_mismatch_total` | counter |
| `chronos_parent_close_policy_processor_errors_total` | counter |
| `chronos_parent_close_policy_processor_requests_total` | counter |
| `chronos_parent_workflow_resend_attempts_total` | counter |
| `chronos_parent_workflow_resend_failures_total` | counter |
| `chronos_parent_workflow_resend_latency_seconds` | timer |
| `chronos_parent_workflow_resend_limited_total` | counter |
| `chronos_parent_workflow_resend_skipped_total` | counter |
| `chronos_partition_cache_size` | gauge |
| `chronos_partition_scale_events_total` | counter |
| `chronos_partition_scale_max_clamped_total` | counter |
| `chronos_partition_scale_read` | gauge |
| `chronos_partition_scale_target` | gauge |
| `chronos_partition_scale_write` | gauge |
| `chronos_paused_activities_total` | counter |
| `chronos_pending_polls` | gauge |
| `chronos_pending_tasks` | histogram |
| `chronos_persisted_mutable_state_size` | histogram |
| `chronos_persistence_error_with_type_total` | counter |
| `chronos_persistence_errors_resource_exhausted_total` | counter |
| `chronos_persistence_errors_total` | counter |
| `chronos_persistence_latency_seconds` | timer |
| `chronos_persistence_requests_total` | counter |
| `chronos_persistence_session_refresh_attempts_total` | counter |
| `chronos_persistence_session_refresh_failures_total` | counter |
| `chronos_persistence_shard_rps` | histogram |
| `chronos_persistence_sql_idle_conn` | gauge |
| `chronos_persistence_sql_in_use` | gauge |
| `chronos_persistence_sql_max_open_conn` | gauge |
| `chronos_persistence_sql_open_conn` | gauge |
| `chronos_physical_approximate_backlog_age_seconds` | gauge |
| `chronos_physical_approximate_backlog_count` | gauge |
| `chronos_poll_latency_seconds` | timer |
| `chronos_poll_success_sync_total` | counter |
| `chronos_poll_success_total` | counter |
| `chronos_poll_timeouts_total` | counter |
| `chronos_poller_autoscaling_heartbeat_count` | counter |
| `chronos_poller_scale_decision_total` | counter |
| `chronos_priority_backlog_forwarded_total` | counter |
| `chronos_prometheus_metric_definition_conflicts_total` | counter |
| `chronos_query_buffer_exceeded_total` | counter |
| `chronos_query_registry_invalid_state_total` | counter |
| `chronos_queue_actions_total` | counter |
| `chronos_queue_alert_shadow_total` | counter |
| `chronos_queue_latency_schedule_seconds` | timer |
| `chronos_queue_predicate_resolution_loss_total` | counter |
| `chronos_queue_reader_count` | histogram |
| `chronos_queue_slice_count` | histogram |
| `chronos_queue_slice_count_total` | counter |
| `chronos_queue_slice_pending_keys` | histogram |
| `chronos_queue_state_size` | histogram |
| `chronos_queue_state_size_total` | counter |
| `chronos_rate_limited_task_runnable_wait_time_seconds` | timer |
| `chronos_reachability_exit_point_count` | counter |
| `chronos_read_namespace_errors_total` | counter |
| `chronos_reclaim_resources_delete_executions_failure_total` | counter |
| `chronos_reclaim_resources_delete_executions_success_total` | counter |
| `chronos_reclaim_resources_namespace_delete_failure_total` | counter |
| `chronos_reclaim_resources_namespace_delete_success_total` | counter |
| `chronos_reject_workflow_update_message_total` | counter |
| `chronos_remote_to_local_matches_total` | counter |
| `chronos_remote_to_remote_matches_total` | counter |
| `chronos_remove_engine_for_shard_latency_seconds` | timer |
| `chronos_replication_backfill_events_latency_seconds` | timer |
| `chronos_replication_delete_execution_task_generation_failure_total` | counter |
| `chronos_replication_dlq_ack_level` | gauge |
| `chronos_replication_dlq_dropped_total` | counter |
| `chronos_replication_dlq_enqueue_failed_total` | counter |
| `chronos_replication_dlq_max_level` | gauge |
| `chronos_replication_dlq_non_empty_total` | counter |
| `chronos_replication_duplicated_task_total` | counter |
| `chronos_replication_gradual_connect_percent` | gauge |
| `chronos_replication_latency_seconds` | timer |
| `chronos_replication_orphaned_history_branch_total` | counter |
| `chronos_replication_outlier_namespace_total` | counter |
| `chronos_replication_sender_rate_limit_latency_seconds` | timer |
| `chronos_replication_service_error_total` | counter |
| `chronos_replication_stream_channel_full_total` | counter |
| `chronos_replication_stream_error_total` | counter |
| `chronos_replication_stream_panic_total` | counter |
| `chronos_replication_stream_read_buffer_hits_total` | counter |
| `chronos_replication_stream_read_buffer_miss_lag` | histogram |
| `chronos_replication_stream_read_buffer_misses_total` | counter |
| `chronos_replication_stream_stuck_total` | counter |
| `chronos_replication_task_cleanup_count` | counter |
| `chronos_replication_task_cleanup_failed_total` | counter |
| `chronos_replication_task_generation_latency_seconds` | timer |
| `chronos_replication_task_load_latency_seconds` | timer |
| `chronos_replication_task_load_size` | histogram |
| `chronos_replication_task_processing_latency_seconds` | timer |
| `chronos_replication_task_queue_latency_seconds` | timer |
| `chronos_replication_task_send_attempt` | histogram |
| `chronos_replication_task_send_backlog` | histogram |
| `chronos_replication_task_send_error_total` | counter |
| `chronos_replication_task_send_latency_seconds` | timer |
| `chronos_replication_task_send_skipped_total` | counter |
| `chronos_replication_task_transmission_latency_seconds` | timer |
| `chronos_replication_tasks_applied_total` | counter |
| `chronos_replication_tasks_attempt` | histogram |
| `chronos_replication_tasks_back_fill_latency_seconds` | timer |
| `chronos_replication_tasks_back_fill_total` | counter |
| `chronos_replication_tasks_error_by_type_total` | counter |
| `chronos_replication_tasks_failed_total` | counter |
| `chronos_replication_tasks_fetched` | histogram |
| `chronos_replication_tasks_lag` | histogram |
| `chronos_replication_tasks_recv_backlog` | histogram |
| `chronos_replication_tasks_recv_total` | counter |
| `chronos_replication_tasks_send_total` | counter |
| `chronos_replication_tasks_shed_by_gradual_connect_total` | counter |
| `chronos_replication_tasks_skipped_total` | counter |
| `chronos_replicator_dlq_enqueue_fails_total` | counter |
| `chronos_replicator_errors_total` | counter |
| `chronos_replicator_latency_seconds` | timer |
| `chronos_replicator_messages_total` | counter |
| `chronos_request_cancel_info_count` | histogram |
| `chronos_request_cancel_info_size` | histogram |
| `chronos_request_workflow_update_message_total` | counter |
| `chronos_resource_exhausted_retry_delay_floor_total` | counter |
| `chronos_respond_bridge_failed_total` | counter |
| `chronos_respond_query_failed_total` | counter |
| `chronos_respond_workflow_update_message_total` | counter |
| `chronos_restarts_total` | counter |
| `chronos_scavenger_errors_total` | counter |
| `chronos_scavenger_skips_total` | counter |
| `chronos_scavenger_success_total` | counter |
| `chronos_scavenger_validation_failures_total` | counter |
| `chronos_scavenger_validation_requests_total` | counter |
| `chronos_scavenger_validation_skips_total` | counter |
| `chronos_schedule_action_delay_seconds` | timer |
| `chronos_schedule_action_e2e_delay_seconds` | timer |
| `chronos_schedule_action_errors_total` | counter |
| `chronos_schedule_action_success_total` | counter |
| `chronos_schedule_backfiller_completed_total` | counter |
| `chronos_schedule_backfiller_task_total` | counter |
| `chronos_schedule_buffer_overruns_total` | counter |
| `chronos_schedule_buffered_start_dropped_total` | counter |
| `chronos_schedule_callback_ignored_total` | counter |
| `chronos_schedule_callback_latency_seconds` | timer |
| `chronos_schedule_callback_reattach_total` | counter |
| `chronos_schedule_cancel_workflow_errors_total` | counter |
| `chronos_schedule_compute_limit_exceeded_total` | counter |
| `chronos_schedule_compute_limit_warning_total` | counter |
| `chronos_schedule_generate_latency_seconds` | timer |
| `chronos_schedule_generator_paused_ticks_total` | counter |
| `chronos_schedule_generator_ticks_total` | counter |
| `chronos_schedule_idle_task_total` | counter |
| `chronos_schedule_invariants_scanner_errors_total` | counter |
| `chronos_schedule_invariants_scanner_overdue_next_action_time_cap_hit_total` | counter |
| `chronos_schedule_invariants_scanner_overdue_next_action_time_stale_candidate_total` | counter |
| `chronos_schedule_invariants_scanner_overdue_next_action_time_total` | counter |
| `chronos_schedule_invariants_scanner_stuck_open_total` | counter |
| `chronos_schedule_invariants_scanner_unknown_state_total` | counter |
| `chronos_schedule_invoker_execute_task_total` | counter |
| `chronos_schedule_invoker_process_buffer_task_total` | counter |
| `chronos_schedule_migration_completed_total` | counter |
| `chronos_schedule_migration_deferred_total` | counter |
| `chronos_schedule_migration_failed_total` | counter |
| `chronos_schedule_migration_started_total` | counter |
| `chronos_schedule_missed_catchup_window_total` | counter |
| `chronos_schedule_overlap_skipped_total` | counter |
| `chronos_schedule_payload_size_total` | counter |
| `chronos_schedule_rate_limited_total` | counter |
| `chronos_schedule_terminate_workflow_errors_total` | counter |
| `chronos_schedule_to_close_timeout_total` | counter |
| `chronos_schedule_to_start_timeout_total` | counter |
| `chronos_scheduler_generator_loop_completed_total` | counter |
| `chronos_semaphore_failures_total` | counter |
| `chronos_semaphore_latency_seconds` | timer |
| `chronos_semaphore_requests_total` | counter |
| `chronos_service_authorization_latency_seconds` | timer |
| `chronos_service_dial_error_total` | counter |
| `chronos_service_dial_latency_seconds` | timer |
| `chronos_service_dial_success_total` | counter |
| `chronos_service_error_with_type_total` | counter |
| `chronos_service_errors_authorize_failed_total` | counter |
| `chronos_service_errors_context_timeout_total` | counter |
| `chronos_service_errors_entity_not_found_total` | counter |
| `chronos_service_errors_execution_already_started_total` | counter |
| `chronos_service_errors_incomplete_history_total` | counter |
| `chronos_service_errors_invalid_argument_total` | counter |
| `chronos_service_errors_namespace_not_active_total` | counter |
| `chronos_service_errors_nondeterministic_total` | counter |
| `chronos_service_errors_resource_exhausted_total` | counter |
| `chronos_service_errors_retry_task_total` | counter |
| `chronos_service_errors_shard_ownership_lost_total` | counter |
| `chronos_service_errors_total` | counter |
| `chronos_service_errors_unauthorized_total` | counter |
| `chronos_service_grpc_conn_accepted_total` | counter |
| `chronos_service_grpc_conn_active` | gauge |
| `chronos_service_grpc_conn_closed_total` | counter |
| `chronos_service_latency_nouserlatency_seconds` | timer |
| `chronos_service_latency_seconds` | timer |
| `chronos_service_latency_userlatency_seconds` | timer |
| `chronos_service_panics_total` | counter |
| `chronos_service_pending_requests` | gauge |
| `chronos_service_requests_total` | counter |
| `chronos_shard_closed_count` | counter |
| `chronos_shard_info_size` | histogram |
| `chronos_shard_linger_success_seconds` | timer |
| `chronos_shard_linger_timeouts_total` | counter |
| `chronos_shardinfo_immediate_queue_backlog_age_seconds` | timer |
| `chronos_shardinfo_immediate_queue_lag` | histogram |
| `chronos_shardinfo_scheduled_queue_lag_seconds` | timer |
| `chronos_sharditem_acquisition_latency_seconds` | timer |
| `chronos_sharditem_created_count` | counter |
| `chronos_sharditem_removed_count` | counter |
| `chronos_signal_external_workflow_execution_failures_total` | counter |
| `chronos_signal_info_count` | histogram |
| `chronos_signal_info_size` | histogram |
| `chronos_signal_request_id_count` | histogram |
| `chronos_signal_request_id_size` | histogram |
| `chronos_signal_with_start_workflow_start_deduped_total` | counter |
| `chronos_signal_with_start_workflow_task_backoff_count` | counter |
| `chronos_slow_versioning_data_propagation_total` | counter |
| `chronos_speculative_workflow_task_commits_total` | counter |
| `chronos_speculative_workflow_task_rollbacks_total` | counter |
| `chronos_stale_mutable_state_total` | counter |
| `chronos_start_deployment_transition_count` | counter |
| `chronos_start_to_close_timeout_total` | counter |
| `chronos_start_workflow_request_deduped_total` | counter |
| `chronos_started_total` | counter |
| `chronos_state_machine_timer_processing_failures_total` | counter |
| `chronos_state_machine_timer_skips_total` | counter |
| `chronos_state_transition_count` | histogram |
| `chronos_stopped_total` | counter |
| `chronos_sync_throttle_count` | counter |
| `chronos_syncmatch_latency_seconds` | timer |
| `chronos_syncshard_remote_count` | counter |
| `chronos_syncshard_remote_failed_total` | counter |
| `chronos_task_alertable_attempt` | histogram |
| `chronos_task_attempt` | histogram |
| `chronos_task_batch_complete_counter_total` | counter |
| `chronos_task_completed_dropped_total` | counter |
| `chronos_task_count` | histogram |
| `chronos_task_deleted` | gauge |
| `chronos_task_dependency_task_not_completed_total` | counter |
| `chronos_task_dispatch_latency_seconds` | timer |
| `chronos_task_dlq_failures_total` | counter |
| `chronos_task_dlq_latency_seconds` | timer |
| `chronos_task_errors_corruption_total` | counter |
| `chronos_task_errors_discarded_total` | counter |
| `chronos_task_errors_internal_total` | counter |
| `chronos_task_errors_namespace_handover_total` | counter |
| `chronos_task_errors_not_active_counter_total` | counter |
| `chronos_task_errors_standby_retry_counter_total` | counter |
| `chronos_task_errors_throttled_total` | counter |
| `chronos_task_errors_total` | counter |
| `chronos_task_errors_version_mismatch_total` | counter |
| `chronos_task_errors_workflow_busy_total` | counter |
| `chronos_task_lag_per_tl` | gauge |
| `chronos_task_latency_load_seconds` | timer |
| `chronos_task_latency_processing_seconds` | timer |
| `chronos_task_latency_queue_seconds` | timer |
| `chronos_task_latency_schedule_seconds` | timer |
| `chronos_task_latency_seconds` | timer |
| `chronos_task_persistence_latency_seconds` | timer |
| `chronos_task_processed` | gauge |
| `chronos_task_processing_no_persistence_latency_seconds` | timer |
| `chronos_task_queue_started_total` | counter |
| `chronos_task_queue_stopped_total` | counter |
| `chronos_task_queue_user_data_replication_apply_end_to_end_latency_seconds` | timer |
| `chronos_task_queue_user_data_replication_apply_outcomes_total` | counter |
| `chronos_task_queue_user_data_replication_equal_revision_conflicts_total` | counter |
| `chronos_task_requests_total` | counter |
| `chronos_task_rescheduler_pending_tasks` | histogram |
| `chronos_task_retry_transient_total` | counter |
| `chronos_task_rewrites_total` | counter |
| `chronos_task_schedule_to_start_latency_seconds` | timer |
| `chronos_task_scheduler_throttled_total` | counter |
| `chronos_task_skipped_total` | counter |
| `chronos_task_terminal_failures_total` | counter |
| `chronos_task_throttle_admitted_rate` | gauge |
| `chronos_task_throttle_gate_admitted_total` | counter |
| `chronos_task_throttle_gate_suppressed_total` | counter |
| `chronos_task_throttle_keys_tracked` | gauge |
| `chronos_task_throttle_rejections_total` | counter |
| `chronos_task_write_latency_seconds` | timer |
| `chronos_task_write_throttle_count` | counter |
| `chronos_taskqueue_deleted` | gauge |
| `chronos_taskqueue_outstanding` | gauge |
| `chronos_taskqueue_processed` | gauge |
| `chronos_tasks_added_total` | counter |
| `chronos_tasks_dropped_total` | counter |
| `chronos_tasks_per_shardinfo_update` | histogram |
| `chronos_time_between_shardinfo_update_seconds` | timer |
| `chronos_timer_info_count` | histogram |
| `chronos_timer_info_size` | histogram |
| `chronos_total_activity_count` | histogram |
| `chronos_total_child_execution_count` | histogram |
| `chronos_total_namespaces` | gauge |
| `chronos_total_request_cancel_external_count` | histogram |
| `chronos_total_signal_count` | histogram |
| `chronos_total_signal_external_count` | histogram |
| `chronos_total_user_timer_count` | histogram |
| `chronos_verify_describe_mutable_state_latency_seconds` | timer |
| `chronos_verify_replication_task_failed_total` | counter |
| `chronos_verify_replication_task_not_found_total` | counter |
| `chronos_verify_replication_task_success_total` | counter |
| `chronos_verify_replication_tasks_latency_seconds` | timer |
| `chronos_version_check_failed_total` | counter |
| `chronos_version_check_latency_seconds` | timer |
| `chronos_version_check_request_failed_total` | counter |
| `chronos_version_check_success_total` | counter |
| `chronos_versioning_data_propagation_latency_seconds` | timer |
| `chronos_wf_too_many_pending_activities_total` | counter |
| `chronos_wf_too_many_pending_cancel_requests_total` | counter |
| `chronos_wf_too_many_pending_child_workflows_total` | counter |
| `chronos_wf_too_many_pending_external_workflow_signals_total` | counter |
| `chronos_worker_commands_sent_total` | counter |
| `chronos_worker_deployment_created_total` | counter |
| `chronos_worker_deployment_limit_exceeded_total` | counter |
| `chronos_worker_deployment_task_queue_family_bloom_filter_outcome_total` | counter |
| `chronos_worker_deployment_version_catalog_query_count` | counter |
| `chronos_worker_deployment_version_created_managed_by_controller_total` | counter |
| `chronos_worker_deployment_version_created_total` | counter |
| `chronos_worker_deployment_version_delete_propagation_failure_total` | counter |
| `chronos_worker_deployment_version_not_found_during_delete_total` | counter |
| `chronos_worker_deployment_versioning_one_time_override_count` | counter |
| `chronos_worker_deployment_versioning_override_count` | counter |
| `chronos_worker_heartbeat_count` | counter |
| `chronos_worker_plugin_name` | gauge |
| `chronos_worker_registry_activity_slots_used` | histogram |
| `chronos_worker_registry_capacity_utilization` | gauge |
| `chronos_worker_registry_eviction_blocked_by_age` | gauge |
| `chronos_worker_registry_worker_count` | gauge |
| `chronos_worker_registry_workers_added_total` | counter |
| `chronos_worker_registry_workers_per_process` | histogram |
| `chronos_worker_registry_workers_removed_total` | counter |
| `chronos_worker_storage_driver_type` | gauge |
| `chronos_workflow_backoff_timer_total` | counter |
| `chronos_workflow_cancel_total` | counter |
| `chronos_workflow_cleanup_delete_total` | counter |
| `chronos_workflow_context_cleared_total` | counter |
| `chronos_workflow_continued_as_new_total` | counter |
| `chronos_workflow_cron_backoff_timer_total` | counter |
| `chronos_workflow_delayed_start_backoff_timer_total` | counter |
| `chronos_workflow_eager_execution_denied_total` | counter |
| `chronos_workflow_eager_execution_total` | counter |
| `chronos_workflow_failed_total` | counter |
| `chronos_workflow_heartbeat_notification_buffered_input_total` | counter |
| `chronos_workflow_heartbeat_notification_estimated_first_buffered_input_total` | counter |
| `chronos_workflow_query_failure_count` | counter |
| `chronos_workflow_query_success_count` | counter |
| `chronos_workflow_query_timeout_count` | counter |
| `chronos_workflow_resend_scheduler_at_capacity_total` | counter |
| `chronos_workflow_reset_count` | counter |
| `chronos_workflow_retry_backoff_timer_total` | counter |
| `chronos_workflow_rollover_count` | counter |
| `chronos_workflow_run_timeout_overrides_total` | counter |
| `chronos_workflow_schedule_to_close_latency_seconds` | timer |
| `chronos_workflow_success_total` | counter |
| `chronos_workflow_suggest_rollover_count` | counter |
| `chronos_workflow_target_version_changed_count` | counter |
| `chronos_workflow_task_attempt` | histogram |
| `chronos_workflow_task_completion_buffer_inflight_bytes` | gauge |
| `chronos_workflow_task_completion_buffer_lost_total` | counter |
| `chronos_workflow_task_completion_paginated_bytes` | histogram |
| `chronos_workflow_task_heartbeat_timeout_count` | counter |
| `chronos_workflow_task_query_latency_seconds` | timer |
| `chronos_workflow_task_timeout_overrides_total` | counter |
| `chronos_workflow_tasks_completed_total` | counter |
| `chronos_workflow_terminate_total` | counter |
| `chronos_workflow_timeout_total` | counter |
| `chronos_workflow_update_aborted_total` | counter |
| `chronos_workflow_update_client_timeout_total` | counter |
| `chronos_workflow_update_registry_size` | histogram |
| `chronos_workflow_update_registry_size_limited_total` | counter |
| `chronos_workflow_update_request_rate_limited_total` | counter |
| `chronos_workflow_update_request_too_many_total` | counter |
| `chronos_workflow_update_sent_to_worker_again_total` | counter |
| `chronos_workflow_update_sent_to_worker_total` | counter |
| `chronos_workflow_update_server_timeout_total` | counter |
| `chronos_workflow_update_wait_stage_accepted_total` | counter |
| `chronos_workflow_update_wait_stage_completed_total` | counter |

#### I.5.2 SDK metrics (54)

| Chronos SDK metric | Type |
| --- | --- |
| `chronos_sdk_activity_execution_cancelled_total` | counter |
| `chronos_sdk_activity_execution_failed_total` | counter |
| `chronos_sdk_activity_execution_latency_seconds` | timer |
| `chronos_sdk_activity_poll_no_task_total` | counter |
| `chronos_sdk_activity_schedule_to_start_latency_seconds` | timer |
| `chronos_sdk_activity_succeed_endtoend_latency_seconds` | timer |
| `chronos_sdk_activity_task_error_total` | counter |
| `chronos_sdk_affinity_cache_hit_total` | counter |
| `chronos_sdk_affinity_cache_miss_total` | counter |
| `chronos_sdk_affinity_cache_size` | gauge |
| `chronos_sdk_affinity_cache_total_forced_eviction_total` | counter |
| `chronos_sdk_bridge_poll_no_task_total` | counter |
| `chronos_sdk_bridge_task_endtoend_latency_seconds` | timer |
| `chronos_sdk_bridge_task_execution_failed_total` | counter |
| `chronos_sdk_bridge_task_execution_latency_seconds` | timer |
| `chronos_sdk_bridge_task_schedule_to_start_latency_seconds` | timer |
| `chronos_sdk_corrupted_signals_total` | counter |
| `chronos_sdk_inline_activity_canceled_total` | counter |
| `chronos_sdk_inline_activity_error_total` | counter |
| `chronos_sdk_inline_activity_execution_cancelled_total` | counter |
| `chronos_sdk_inline_activity_execution_failed_total` | counter |
| `chronos_sdk_inline_activity_execution_latency_seconds` | timer |
| `chronos_sdk_inline_activity_failed_total` | counter |
| `chronos_sdk_inline_activity_succeed_endtoend_latency_seconds` | timer |
| `chronos_sdk_inline_activity_total` | counter |
| `chronos_sdk_long_request_failure_total` | counter |
| `chronos_sdk_long_request_latency_seconds` | timer |
| `chronos_sdk_long_request_resource_exhausted_total` | counter |
| `chronos_sdk_long_request_total` | counter |
| `chronos_sdk_num_pollers` | gauge |
| `chronos_sdk_poller_start_total` | counter |
| `chronos_sdk_request_failure_total` | counter |
| `chronos_sdk_request_latency_seconds` | timer |
| `chronos_sdk_request_resource_exhausted_total` | counter |
| `chronos_sdk_request_total` | counter |
| `chronos_sdk_resource_slots_cpu_usage` | gauge |
| `chronos_sdk_resource_slots_mem_usage` | gauge |
| `chronos_sdk_unregistered_activity_invocation_total` | counter |
| `chronos_sdk_worker_start_total` | counter |
| `chronos_sdk_worker_task_slots_available` | gauge |
| `chronos_sdk_worker_task_slots_used` | gauge |
| `chronos_sdk_workflow_active_thread_count` | gauge |
| `chronos_sdk_workflow_canceled_total` | counter |
| `chronos_sdk_workflow_completed_total` | counter |
| `chronos_sdk_workflow_endtoend_latency_seconds` | timer |
| `chronos_sdk_workflow_failed_total` | counter |
| `chronos_sdk_workflow_rollover_total` | counter |
| `chronos_sdk_workflow_task_execution_failed_total` | counter |
| `chronos_sdk_workflow_task_execution_latency_seconds` | timer |
| `chronos_sdk_workflow_task_no_completion_total` | counter |
| `chronos_sdk_workflow_task_queue_poll_empty_total` | counter |
| `chronos_sdk_workflow_task_queue_poll_succeed_total` | counter |
| `chronos_sdk_workflow_task_replay_latency_seconds` | timer |
| `chronos_sdk_workflow_task_schedule_to_start_latency_seconds` | timer |
<!-- END GENERATED I.5 METRIC REFERENCE -->

Scope note: the generated I.5 catalog above contains exactly the reference-mapped metrics from `docs/parity/metrics.csv`. Chronos+ extension metric families (jobs, quotas, approvals, archival, virtual time, early heartbeat, speculative tasks, streams, offload, session workers, alerts, webhooks) are defined in section 13 and I.1 above and intentionally have no I.5 row.
## Appendix J. SDK Parity Checklist

The Go SDK (Tier 1 and 2) must provide every item below, each with a conformance scenario.

- **Workflows:** definition and registration with names, typed inputs and results, registration options including behavior; deterministic coroutines, channels, selectors, futures, mutex and wait groups; signals, queries (built-in stack trace and metadata), updates with validators; update stages (wait for accepted or completed); update completion callbacks, links, request IDs and callback handler contract (Chronos Go extension, W30); dedupe by update ID per run; dynamic handlers; timers and sleep; child workflows with all options and parent close policies (including per-child build override server 1.32+); external signal and cancel with options structs; cancellation causes (`WithCancelCause`, `Cause`, first-cause-wins, default reason propagation) and cancellation/termination options with first-execution run ID and reason; rollover with `NewRolloverError` options initial behavior; versioning (`VersionGate`, `ChangeGate`) and worker `PreferredVersionProvider`; recorded and refreshable effects; indexed attribute and annotation upserts; user metadata static summary/details and current details; cancellation scopes and detached contexts; wait conditions; unfinished handler warnings; workflow-level retry and timeouts; start delay; cron; priority and fairness options; build behavior per workflow type and per-workflow override; rollover with target build changed and wake-on-task; compensation plan; live streams (publish with batch interval and force flush, subscribe with topics/offset/cooldown, truncate, rollover carry-over); bridge calls; workflow-side signal-or-start (`SignalWithStartWorkflow` with defaults, flags and dedupe, W33); event groups (explicit/context/per-command, first-ID-wins, implicit update group, label 400-byte limit, W32); deterministic named random stream (`RandomStream`); read-only detection (`IsReadOnly`); run-local `NewLocalVar`; approval primitive; error/panic rules; single-parameter workflow signatures; virtual-time configuration on start, options updates, fast-forward, polling and virtual-time info (W29); AI/agent proxy model, context bridge, Activity-backed tools, MCP toolset proxy, A2A providers, human-in-the-loop confirmation query/signal and session snapshot export/import.
- **Activities:** registration (functions and struct methods plus test-environment dynamic activities); options and the four timeouts including defaults; retry policy; heartbeats with details and resume; async completion (`ErrCompletionPending`, completion/heartbeat options carrying bridge serialization context); cancellation handling and types; inline activities (workflow-task heartbeating, marker durability); host sessions (`session.Create`, `session.Complete`, `session.ErrFailed` with required timeouts, 20s heartbeat default and 10s cap, default 1000 concurrent sessions); server session-worker workflow-session activity placement (`SessionPlacementWorkflowSession`, Q15); expected failures (`ApplicationError` category expected); Direct Activity client methods and handle (`ID`, `RunID`, `Get`, `Describe`, `Cancel`, `Terminate`, `Pause`, `Unpause`, `UpdateOptions`, `RestoreOriginalOptions`) including start delay, static summary/details, reuse/conflict policies, on-conflict attach options, completion callbacks, links, eager first task, long-poll describe, describe include flags, `RawResponse`, `ExecutionTime`, `TotalHeartbeatCount`, result with serialization context, batch boundaries and `PauseInfo`/paused state in describe; option updates return effective options and restore is a separate call; pause, reset and option update through the client with `activity.ErrPaused`/`activity.ErrReset`, restore-original-options batch rules and precedence; bridge serialization context in activity info and serialization contexts for workflow/activity payloads (local activity marked local); notification of pause/reset only via heartbeat context, never history.
- **Client:** connection options (address, namespace, TLS, API key, headers, identity, payload converter, failure converter, interceptors, metrics, logger, heartbeat interval, extensions, external storage, `RPCTimeout` default cap and positive retry-info minimum delays, `SDKName`/`SDKVersion`, `DisableWorkerEnvironmentInfo`) and config/env loading with flag over environment over TOML precedence; start, execute, get handle (including `FirstExecutionRunID`), signal, signal-or-start, query, update (including completion callbacks, links and request IDs), update-or-start (with wait stage and update callback options), cancel/cancel-with-options, terminate/terminate-with-options, reset (with reset options and update options), pause, unpause, update options, describe (with `RawResponse`), list, scan compatibility methods, count, history iterator and reverse history (with archived read option), schedules (including virtual-time patch), namespaces (describe capabilities/limits/custom aliases, soft delete, restore, describe restore), releases (including compute-config validation), worker registry (list, describe, count, shutdown; session options, activity bindings, poller pools) and worker settings (get/update), task queue configuration/describe, jobs, bridge endpoints and Direct calls including delete, bridge operation handler constructs (sync/async result, workflow/update/update-or-start/Direct Activity backings, dynamic fallback, cancellation callbacks, one async/one signal validation, server-version errors, link propagation), callbacks of both kinds, links, on-conflict attach options, long-poll describe and poll stages, batch operations, alerts, activity rules (create/describe/delete/list/trigger); `ErrorWhenAlreadyStarted` default false; `proxy.NewHandler (section 9.7)` returns a gRPC workflow-service proxy forwarding to the configured client with header forwarding on by default and disableable, usable with server/client interceptors; HTTP CONNECT proxy support via standard environment (`HTTPS_PROXY`/`HTTP_PROXY` for Go; `grpc_proxy` or explicit proxy config for TypeScript) and explicit target-host/Basic-Auth connection options in Python, Java and .NET, with TLS server-name override through the tunnel; complete activity by token or by ID; client methods for pause/reset/option updates and workflow pause.
- **Worker:** options for concurrency, caches, pollers, affinity, release and build, default behavior, rate limits, tuners (capacity governors; cannot combine max-concurrency options with a tuner), graceful stop and shutdown announcement, interceptors, integrations/plugins (plugin version reporting), payload offload drivers, host session concurrency, server session-worker options (`SessionOptions` single-session with stable identity and multi-session; Q15), `PreferredVersionProvider`, eager-start limits (`MaxEagerActivityReservationsPerWorkflowTask` default 3, `DisableEagerActivities`, `MaxConcurrentEagerActivityExecutionSize` default 0 unlimited, auto-disable under task queue activity rate limit), stable mutually exclusive poller behaviors (`WorkflowTaskPollerBehavior`, `ActivityTaskPollerBehavior`, `BridgeTaskPollerBehavior`), `worker.Info` slot snapshot, environment info once on first accepted heartbeat, SDK metadata override; automatic completion pagination against server 1.32+ with 3.5 MiB pages, up to 3 concurrent intermediate pages, `CompletionBufferLost` retry from page 0 with 100ms doubling to 5s and proactive `RequestTooLarge` check; speculative-task discard capability; early-heartbeat capability and worker control queue command handling (`CancelActivity`, `EarlyHeartbeat`); activity binding-change reports on heartbeats and leased binding/automatic rescheduling; poller scaling decision application, automatic poller enrollment default initial 5/min 1/max 100, `PollerPoolInfo{TargetPollers}`, weighted poller-group snapshots keeping at least one pending poll per group; run, stop, and replay mode; bridge handler registration including operation handler and `bridgeHandler` completion callback handlers; per-workflow-type behavior; worker settings application over the control channel (cache size and simple/autoscaling poller behavior).
- **Testing:** test environment with time skipping, activity, child and inline activity mocks, delayed callbacks, heartbeat listeners, history assertions, `TestActivityEnvironment` with `RegisterDynamicActivity`, plugin support through one `SetWorkerOptions(worker.Options{Plugins:...})` call with cleanup limits/deadlock warning, no executable hashing for activity scheduling, replayer from JSON histories, embedded server (T16) with config loader/services/interrupt/custom metrics options and Postgres test default; virtual-time server integration scenarios for workflow and schedule fast-forward, propagation, skip limits, reset/termination interruption and polling; conformance scenarios for namespace soft delete/restore progress, session worker binding/drain, completion pagination limits/buffer-lost retry, speculative task commit/discard/history inclusion, early heartbeat rollout/dispatch, update callback firing on completion/rejection/close, poller scaling decisions/auto-enrollment/poller groups, activity binding/lease-expiry rescheduling, event group command/event markers and signal-or-start from workflow.
- **Data:** payload converters chain (composite order nil, byte slice, proto JSON, proto, JSON; transfer-type conversion), failure converter with encodable common attributes, payload codec with `PayloadCodecProvider`, `WorkflowTaskFailureError` opt-in task failure, `EncodeHeaders`/`CodecContextPropagator` header codec propagation, serialization contexts for workflow/activity/bridge payloads (including activity-info context for async Direct Activity completion), `NewPayloadValidationError(details)`, codec endpoint (encode, decode, download; `NewPayloadCodecHTTPHandler` for workers and `NewPayloadHTTPHandler` with `PayloadHTTPHandlerOptions{Codecs, ExternalStorage}` for UI/CLI with `/download` and `preserveStorageRefs`), payload offload with S3-compatible (including multi-region access points and SigV4A) and Google Cloud Storage first-party drivers plus a local-disk development driver, `StorageDriver` `Name()`/`Type()`/`Store`/`Retrieve`, claims, selector with store/select/retrieve contexts, namespace and target info including bridge operation info, `StorageDriverLimiter`/no-op limiter, `ExternalStorage{Drivers, PayloadSizeThreshold, DriverSelector, Concurrency}` with concurrency defaults 64 driver operations and 8 per message, threshold 0 means default 256 KiB and 1 offloads all, 50 MiB maximum payload, SHA-256 verification, concurrent uploads/downloads, and codec-encoded storage references readable without configured storage.
- **Observability:** logger, metrics (T17) with the metrics and failure reasons in Appendix I.2, tracing interceptor and `interceptor/tracing` package, context propagation of headers including `CodecContextPropagator`/`EncodeHeaders`, OpenTelemetry v2 extension (T33), and the Datadog, Tally/Prometheus, OpenTracing, configuration and system-info integration packages listed in section 9.4.
- **Extensions and bridge (T28, T33, T34):** one-call extension registration of interceptors, propagators, converters, codecs, definitions and hooks; framework-neutral agent adapter; AI/agent plugin contract (model/MCP/A2A activities registered on worker start, worker-only credentials, deterministic workflow proxies, disabled model-library retries, typed errors, human-in-the-loop confirmation, session snapshot rollover) and the Google ADK Go adapter; `bridge` package unified operation handler (sync/async result, typed/untyped workflow/update/update-with-start/Direct Activity start, dynamic fallback, bridge-aware client link/request propagation, one async backing/one signal validation, cancellation callbacks, server-version error mapping, bridge link converters), completion callback handler contract (`bridgeHandler` kind, completion notification request/acknowledgement, source context, same namespace, 10s deadline, idempotent retry), `HandlerError`, `UnsuccessfulOperationError`, HTTP callbacks (`bridge` kind), links, on-conflict attach options, long-poll describe and poll result; serverless worker adapters for on-demand providers (T15), including AWS Lambda per-invocation worker (`integrations/lambda`) and Google Cloud Run worker bootstrap/config (`integrations/cloud`), AWS Secrets Manager secret source, and the standalone determinism analyzer adapter (`integrations/check`).
- **TypeScript SDK (T09)** and the other languages (T23 to T25) must pass the same language-neutral scenarios.
