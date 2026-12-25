## 3. Parity Matrix and Feature Scope

Every row has an ID and is in scope. The tier only sets build order: Tier 1 gates first, then Tier 2, then Tier 3 (rolling release — tiers are gates on `main`, not versioned releases, section 19). Each row needs at least one conformance test named after its ID (`TestConformance_W06_UpdateValidators`) and a status line in `docs/PARITY.md`, generated from test results and never hand-edited.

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
| A05 | Activity cancellation via heartbeat; boolean wait-for-cancellation (§7.4 — no try/wait/abandon type list for activities) | 1 |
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
| V05 | Catalog compatibility APIs: `ScanWorkflows` (deprecated alias delegating unchanged to list with query + page size) plus legacy `ListOpenWorkflows`/`ListClosedWorkflows` (structured start-time/execution/type filters, not the catalog query grammar; page size clamped to a namespace-configurable maximum defaulting to 1,000). Keyset pagination is Chronos-catalog-internal | 2 |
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
| T10 | Reference-platform gRPC wire compatibility (translated gateway in `internal/wire`: reference SDKs connect through the versioned wire surface; the native Chronos API is separate, section 8) | 3 |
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
| T22 | Versioned schema migrations and rolling binary upgrades (schema-version steps only; builds are identified by VCS revision, section 19) | 2 |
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

**Audit procedure (run in M0, again before M14, and again before the Tier 3 gate (M14)).** Fetch the current reference documentation index and the pages it links for: SDK feature guides, the CLI command reference, the server API reference and protobuf definitions, the events reference, the self-hosted guide, the platform defaults and limits page, the cross-namespace (bridge) documentation, and the release notes. List every feature, CLI command, API method, event type, command type, setting and limit. Map each one to a matrix row. For anything unmapped, add a row with a conformance stub and record the item, its source URL and the date in `docs/PARITY_AUDIT.md`. An unmapped item blocks the Tier 3 parity claim.

**Baseline audit.** This PRD was reconciled on 2026-12-16 against the reference platform's public documentation for why the platform exists, its job queue and Direct Activities, CLI command reference, events reference, self-hosted guide and self-hosted cross-namespace calls. Source URLs and page mappings are recorded in `docs/PARITY_AUDIT.md` and `docs/parity/`. The agent's first audit supersedes this baseline. Anything the reference platform ships after the audit date is not covered until the next audit, and the README states the date of the last audit.

**Second audit pass (2026-12-17).** Reconciled against the full documentation index (`llms.txt`), the events, commands, workflow task errors and indexed attribute references, the self-hosted defaults page, the CLI workflow, admin and worker references, and the Live Streams, Payload Offload and On-Demand Workers pages. It added rows W26, W27, A13, A14, Q10, Q11, D02, T28 to T30 and X16, extended T15 and T25, corrected the update event model, and produced Appendices A to J, which hold the concrete limits, defaults, catalogs and grammars that the agent must implement.

**API and proto reconciliation pass (2026-12-17).** Reconciled the open-source service contract, public protobuf API, reference server source behavior and Go SDK source cloned into local scratch storage, alongside the cached public documentation. The audit now accounts for all 123 service RPCs of the current API definition and their Chronos mappings, and resolved the previous unverified list from source constants and handlers: query dispatch buffering and reject behavior (no client-selectable eventual/strong mode); default values for callbacks (32 per workflow), release builds (100), fairness (disabled), workflow pause (disabled), worker heartbeats and worker commands (enabled), worker registry eviction (5-minute TTL, 1-minute scan, 1-minute minimum age, 1,000,000 entries), virtual time (both flags disabled, 200 skips per session, 10-year accumulated cap), standalone activity flags and bridge limits (self-hosted schedule-to-close default unlimited); worker session defaults; schedule update field replacement, optional conflict token, 7-day idle auto-deletion and CLI behavior; archival deletion after successful archive; archived listing and history APIs; the metadata query mapping; callback SDK support; Cloud Run flag surfaces; unified activity operations; Direct Activity callbacks, links, conflict attach options and eager execution; open-source activity rules and worker settings RPCs (API contract implemented by Chronos even where the reference handlers currently return unimplemented); and virtual time semantics. It added rows W28, W29 and Q14 and corrected the affected rows, semantics, API catalog, appendices, audit mapping and decisions. The full source list, mapping, remaining discrepancies and change log are in `docs/PARITY_AUDIT.md`.

**Current-main source reconciliation pass (2026-12-17).** Re-read the current reference server, public API protobuf, Go SDK and CLI source for features added after the baseline audit: namespace soft delete and restore jobs, server-side session workers (single-session, multi-session and workflow-session activity placement), workflow update completion callbacks, workflow task completion pagination, early workflow task heartbeats, speculative workflow tasks, poller scaling decisions, automatic poller enrollment, weighted poller groups, activity binding deltas with automatic activity rescheduling, worker registry session/binding fields, worker control commands and namespace capabilities and limits. It added the 15-method reference operator service mapping (all 123 WorkflowService RPCs and all 15 OperatorService RPCs have a Chronos mapping, 138 total) and rows W30, W31, Q15, Q16, Q17, Q18 and N09. It also records reference server/SDK gaps where the API contract exists but the reference implementation is partial (session-worker and early-heartbeat Go SDK support, update-callback Go public API, durable activity binding state and automatic rescheduling, worker settings and activity-rule triggers) and defines the Chronos behavior. At the end of that pass section 3.1 had 119 parity rows (35 Tier 1, 62 Tier 2, 22 Tier 3) and with the 16 Chronos+ rows the matrix had 135 tracked rows (41/71/23); the unified bridge handler pass below updates the current totals. Sources, mappings, discrepancies and the change log are in `docs/PARITY_AUDIT.md`.

**Unified bridge handler, event group and configuration pass (2026-12-17).** Re-read the 830-page documentation snapshot and the public reference server, Go SDK, API and CLI repositories. It added rows W32 (event groups), W33 (signal-or-start from workflow), T35 (bridge operation handler) and T36 (bridge handler completion callbacks). It corrected the bridge serialization context table and endpoint-edit warnings, Direct call limitations and delete availability, shared/nullable principal `authentication_context`, UI configuration semantics (including that `refreshInterval` is the configuration reload interval, not a data refresh interval), server and client configuration/option names, and service/SDK metric failure reasons; it expanded the Go SDK API surface for cancellation causes, versioning preferences and overrides, event groups, workflow-side signal-or-start, read-only execution, deterministic random streams, local variables, worker eager-execution/poller options, payload codecs and external storage, bridge link converters and standalone activity handles, and recorded that the reference Go SDK now exposes experimental completion notification types while the standalone-callback documentation still says Go and Java are unsupported. It excluded the separate companion gRPC proxy and pre-release schema/code-generator tools. Section 3.1 now has 123 parity rows (35 Tier 1, 64 Tier 2, 24 Tier 3) and with the 16 Chronos+ rows the matrix has 139 tracked rows (41/73/25). Sources, mappings, discrepancies and the change log are in `docs/PARITY_AUDIT.md`.

**Fourth audit pass (2026-12-17).** Reconciled the remaining CLI, indexed-attribute, release/build, authentication, payload-offload and metric references. It split service request-rate limits from persistence query-rate limits, corrected schedule action workflow-ID composition, activity CLI targeting (cancel, terminate, delete, describe, list, count and result target Direct Activities only; complete and fail target both), activity-operation flags, release/build inheritance and lazy target-build refresh, the payload-offload threshold rule (`0` means the 256 KiB default; `1` offloads every payload), the reference callback SDK support statement and the `N02` authorization mapping. It added the pending-activity `PauseInfo` attribute and glossary entry, rows V05 and T34, the deleted-build and build-compute-config rules, missing CLI flags and config keys, and completed the event, command, failure-cause, metric and UI reference mappings. This paragraph supersedes the earlier pass narratives for those items; the full source list, mapping, unverified items and change log are in `docs/PARITY_AUDIT.md`.

**Third audit pass (2026-12-17).** Reconciled against the full cached documentation set (830 pages), including events, commands, failures, workflow task errors, the indexed attribute and list filter references, dynamic configuration, self-hosted defaults, security, archival, multi-cluster replication, catalog and dual-catalog setup, principal attribution, live streams, payload offload, Direct Activities, activity operations, workflow pause, releases and builds, on-demand workers, the Bridge (endpoint registry, operations, security, direct calls and callbacks, Direct Activities), the CLI references for workflow, activity, schedule, batch, task-queue, admin, bridge/endpoint, worker, config, env and server, the Go SDK guides for message passing, cancellation, child workflows, schedules, timers, testing, interceptors, sessions, worker tuning, on-demand workers, async activities, expected failures, payload offload, live streams and the Google ADK integration, and the self-hosted embedded server, upgrade, multi-cluster, archival and security guides. It added rows Q12, Q13, N08, T31, T32 and T33; corrected the pause, activity operation, Direct Activity, update-or-start, schedule, archival, release, bridge, retention, catalog, event, command, failure-cause, UI and CLI sections against the sources; and populated the appendices with the verified values. A verification pass then rechecked the numeric limits, rate limits, on-demand provider defaults, activity operations, workflow pause, schedule rules and SDK names, and renamed the remaining reference-derived helper names to Chronos names (including compensation plan). The source list, mapping table, unverified items and list of changes are in `docs/PARITY_AUDIT.md`.

**Source-complete inventory and specification pass (2026-12-18).** Re-read and pinned the public API, server, CLI, Web UI, UI server, Go SDK, core SDK, cross-SDK feature suite, bridge specification, deployment charts, samples, load generator, release controller and other SDK repositories at the versions in `docs/parity/SOURCES.md`, plus an 834-page documentation snapshot. All 19 parity inventories under `docs/parity/` were regenerated with exact source paths/lines, source versions, Chronos names, PRD locations and statuses; every row is mapped or carries an exclusion/justification and no row is unverified. The complete inventory now has 27,640 rows: 26,262 covered, 52 added, 449 corrected, 489 excluded, 388 internal-only and 0 unverified, with a generated evidence row for all 140 parity rows and Appendices A-J and an independent pinned-source rescan reporting zero unmapped items. The pass added row T37 (diagnostic admin tools) and corrected T15/T01, worker-controller resources and rollout semantics, CLI v1.11.0 scaling-group region selection/provider output and deprecated legacy aliases, Go SDK service proxy server/HTTP CONNECT proxy behavior, UI local example workbench/informational agents page, system attributes `ParentRunId`/`RootRunId`/`ExternalPayloadCount`/`ExternalPayloadSizeBytes`/`BatchNamespace` and reserved internal names, failure causes, event/command enum compatibility notes, and the complete dynamic-configuration and metric reference tables. Section 3.1 now has **124** parity rows (35 Tier 1, 65 Tier 2, 24 Tier 3); with the 16 Chronos+ rows the matrix has **140** tracked rows (41 Tier 1, 74 Tier 2, 25 Tier 3). No managed-cloud feature was added; non-PostgreSQL backends remain excluded (single PostgreSQL backend, DECISIONS §21) Excluded inventory rows record the reason in `docs/parity/*.csv` and `docs/PARITY_AUDIT.md`.

**Explicit exclusions (not part of the open-source server).**

- Managed-cloud-only features: cloud account and user management, billing and action metering, cloud-level SSO/SAML management for the managed service itself, the cloud operations API, and the managed-service command group. OIDC login to the Chronos web UI and JWT/OIDC authentication on the Chronos API are in scope (N03, T27).
- Any storage backend other than PostgreSQL. Chronos standardizes on PostgreSQL for both stores — depth over breadth (DECISIONS §21/§56, superseding §19 of the same day): there is no datastore plugin selection or other-backend config at all; the dual-catalog migration settings serve PostgreSQL schema/store migration (T29) only.
- Cloud-only limits that depend on managed infrastructure (for example account-level quotas and managed worker-controller pooling). The equivalent self-hosted settings are implemented as documented in Appendices A and B.
- Separate companion tools that are not part of the open-source server or Go SDK: the reference gRPC proxy (a standalone proxying service for namespace translation, transport TLS and payload transforms) and the pre-release schema/code-generator tool. Chronos provides gateway TLS, codecs and payload transforms natively and generates its own API bindings from its protobuf contract.
- Managed-cloud-only UI mode and configuration keys whose only purpose is hosting the reference managed web experience; self-hosted UI configuration and OIDC login remain in scope.
- The reference platform's name, logos and trademarks, except in factual comparison text.

---

