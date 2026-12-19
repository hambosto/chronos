## AGENTS.md (54 lines)

- L10 [pool]: "- PostgreSQL 15, 16 and 17 only via `pgx/v5` v5.13.0/`pgxpool`/`sqlc` v1.31.1/`golang-migrate` v4.20.1; ConnectRPC `connectrpc.com/connect` v1.21.1 + protobuf v1.36.12 + "
- L15 [init()]: "- Source-reading policy: reading the reference platform's public MIT-licensed source, API definitions, tests and docs is permitted to build inventories and understand exa"
- L17 [global]: "- Never edit `go.mod` or `go.sum` manually. Add, upgrade or remove dependencies only with `go get` commands (`go get module@version`, `go get -u ./...`), pin tools with `"
- L18 [timer]: "- One transaction function per state change with expected `db_version`; history is append-only with dense event IDs; mutable state must rebuild from history; catalog, tas"
- L22 [global]: "- Apply `docs/DECISIONS.md` resolutions exactly: e.g. pending bridge operations default 30 (documented) over newer 2,000; Direct bridge calls enabled by default but unsup"
- L53 [sync.]: "- Preserve the PRD's fixed stack and dependency rules, keep generated code in sync via `make generate`, run relevant tests with `-race`/`goleak`, and update `docs/DECISIO"
- Verdicts: statements enumerate Go design decisions; defects are numbered in GO_AUDIT.md (G-101+ this pass), fixes applied in Phase 5. Statements without a G-ID are idiomatic as written.

## TASKS.md (244 lines)

- L13 [package ]: "- [ ] **M0.1 Repository and module skeleton** (`00`, `19`, `21`): create the two Go modules plus `go.work`, `examples`, `cmd/chronos`, `internal/` package layout, `api/`,"
- L16 [init()]: "- [ ] **M0.4 Database migrations, health and bootstrap** (`02`, `05`, `08`, `18`): embedded `golang-migrate` migrations runner (`chronos migrate`), initial schema migrati"
- L23 [timer]: "- [ ] **M1.1 Core schema and migrations** (`05`, `26`): implement all PRD 6 core tables (`namespaces`, `current_executions`, `executions`, `history_events`, `queue_tasks`"
- L24 [context]: "- [ ] **M1.2 Transaction layer, IDs and optimistic concurrency** (`03`, `05`, `18`, `20`): `internal/persistence` ports/types, `internal/persistence/postgres` pgx/sqlc queries, singl"
- L25 [global]: "- [ ] **M1.3 Namespaces and isolation (N01)** (`02`, `05`, `06`): namespace register/describe/list/update/deprecate/delete, retention default 72h with minimum 1h local/24"
- L28 [timer]: "- [ ] **M1.6 Workflow start and ID policies (W01, W02)** (`02`, `05`, `06`, `27`, `28`): one transaction applying reuse/conflict policies against `current_executions`, in"
- L29 [Get[A-Z]]: "- [ ] **M1.7 History append, mutable state and verify (I1, I2, I7)** (`03`, `04`, `05`, `15`, `23`): engine mutable-state model, append-only dense `history_events` with C"
- L34 [SKIP LOCKED]: "- [ ] **M2.1 Dispatcher claim and long-poll (Q01)** (`02`, `03`, `04`, `06`, `07`): `queue_tasks` claim with `FOR UPDATE SKIP LOCKED`, stale-task validation/drop, token f"
- L35 [atomic]: "- [ ] **M2.2 Workflow task lifecycle and completion** (`03`, `04`, `05`, `06`, `28`, `29`): Start/Complete/Fail workflow task APIs, claim appends `WorkflowTaskStarted`, a"
- L37 [context]: "- [ ] **M2.4 Go SDK module core: client, worker, payload and errors** (`11`, `17`, `18`, `20`, `27`): separate `sdk` module, `client.Dial`/options/headers/identity, start"
- L38 [goroutine]: "- [ ] **M2.5 Deterministic workflow scheduler** (`07`, `11`, `18`, `35`): coroutine scheduler with one runnable coroutine at a time in fixed order, `workflow.Go`, channel"
- L39 [timer]: "- [ ] **M2.6 Replay engine and replayer (W03, T05)** (`02`, `07`, `11`, `15`, `35`): command/event matching in replay, recorded result feeding, non-determinism detection "
- L45 [init()]: "- [ ] **M3.2 Activity retry policy (A01)** (`02`, `06`, `27`, `29`, `34`): retry policy parser/defaults (initial 1s, coefficient 2.0, max 100x, unlimited attempts, non-re"
- L46 [timer]: "- [ ] **M3.3 Timer processor core and activity timeouts (A02)** (`02`, `04`, `05`, `06`, `07`, `27`, `29`): `timer_tasks` processor claiming due rows in batches with `SKI"
- ... and 87 more matching lines (see GO_AUDIT grep log).
- Verdicts: statements enumerate Go design decisions; defects are numbered in GO_AUDIT.md (G-101+ this pass), fixes applied in Phase 5. Statements without a G-ID are idiomatic as written.

## docs/prd/00-overview.md (42 lines)

- L7 [timer]: "**Parity policy (read first).** Chronos targets the full feature set of the open-source reference platform's server, API, CLI, Web UI, Go SDK and language-neutral SDK beh"
- L9 [timer]: "**Naming policy.** Chronos uses its own names for concepts that are specific or branded in the reference platform (glossary in section 2.1). Generic words such as workflo"
- Verdicts: statements enumerate Go design decisions; defects are numbered in GO_AUDIT.md (G-101+ this pass), fixes applied in Phase 5. Statements without a G-ID are idiomatic as written.

## docs/prd/01-tech-stack-and-glossary.md (122 lines)

- L3 [package ]: "Versions below are the current latest stable releases verified on 2026-12-18. Keep them current with `go get` and the package manager commands for each toolchain; the exa"
- L8 [init()]: "| API definition | Protobuf (`google.golang.org/protobuf` v1.36.12) with `buf` v1.76.0 for lint, breaking-change checks and codegen |"
- L9 [init()]: "| API transport | ConnectRPC (`connectrpc.com/connect` v1.21.1): gRPC, gRPC-Web and JSON over HTTP from one definition |"
- L10 [pool]: "| Database | PostgreSQL 15, 16, 17 via `github.com/jackc/pgx/v5` v5.13.0 and `pgxpool` |"
- L16 [context]: "| Concurrency helpers | `golang.org/x/sync` v0.25.0 (`errgroup`), `golang.org/x/time` v0.16.0 (`rate`), `context` everywhere |"
- L22 [sync.]: "| Testing | `testing` (including `testing/synctest`), `github.com/testcontainers/testcontainers-go` v0.45.0, `pgregory.net/rapid` v1.3.0 (property tests), `go.uber.org/go"
- L31 [sync.]: "- **Never edit `go.mod` or `go.sum` manually.** Add, upgrade, downgrade or remove dependencies only with Go commands from the repository root (for example `go get github."
- L32 [global]: "- **Pin every tool through the module graph.** Add or update tools with `go get -tool <package>@<version>` (for example `go get -tool github.com/bufbuild/buf/cmd/buf@v1.7"
- L43 [sync.]: "| [glossary term] Operation Handler / [glossary term] Operation Handler (unified synchronous, workflow, update and activity handler) | **Bridge operation handler** |"
- L49 [context]: "| [glossary term] serialization context | Bridge serialization context |"
- L50 [context]: "| Principal `auth_context` opaque authorization attributes | **Principal auth context** (`auth_context`) |"
- L60 [context]: "| Detached context (disconnected context) | **Detached context**, `NewDetachedContext` |"
- L63 [init()]: "| [glossary term] task queue, [glossary term] execution | **Affinity** queue, affinity routing |"
- L71 [Get[A-Z]]: "| GetVersion, Patched | `VersionGate`, `ChangeGate` |"
- ... and 3 more matching lines (see GO_AUDIT grep log).
- Verdicts: statements enumerate Go design decisions; defects are numbered in GO_AUDIT.md (G-101+ this pass), fixes applied in Phase 5. Statements without a G-ID are idiomatic as written.

## docs/prd/02-parity-matrix-and-scope.md (189 lines)

- L15 [timer]: "| W07 | Durable timers and sleep | 1 |"
- L26 [context]: "| W18 | Headers and context propagation | 2 |"
- L31 [timer]: "| W23 | User metadata: static summary and details (Markdown) on workflows, activities and timers | 2 |"
- L34 [init()]: "| A01 | Activity retry policy (initial interval, backoff, max interval, max attempts, non-retryable error types) | 1 |"
- L37 [sync.]: "| A04 | Async completion by task token | 1 |"
- L44 [context]: "| A11 | Direct Activities: top-level durable activity executions with their own ID and no event history (start, execute, list, count, describe with long-poll and optional"
- L48 [init()]: "| Q03 | Affinity queues and workflow cache | 2 |"
- L60 [interface]: "| N06 | Pluggable authorizer and claim mapper interfaces | 2 |"
- L86 [sync.]: "| T13 | Bridge: endpoint registry, services, synchronous and asynchronous calls, completion callbacks, cross-namespace and cross-cluster calls | 3 |"
- L88 [pool]: "| T15 | On-demand workers: the server starts workers through compute providers (AWS Lambda, Google Cloud Run worker pools, Modal, AWS Bedrock AgentCore) when tasks are wa"
- L93 [context]: "| T20 | Cancellation scopes, detached contexts, wait conditions, unfinished handler detection and warnings | 2 |"
- L101 [channel]: "| W26 | Live streams: a durable, offset-addressed event channel hosted by a workflow. The workflow, its activities and external clients publish to topics, and subscribers"
- L107 [context]: "| W32 | Event groups: attach explicit labeled or unlabeled event group markers to workflow commands through context or per-command options, emit an implicit inbound group"
- L108 [atomic]: "| W33 | Signal-or-start from workflow: a workflow-side signal-or-start call that creates or signals the target workflow atomically, propagates links and request IDs, dedu"
- ... and 19 more matching lines (see GO_AUDIT grep log).
- Verdicts: statements enumerate Go design decisions; defects are numbered in GO_AUDIT.md (G-101+ this pass), fixes applied in Phase 5. Statements without a G-ID are idiomatic as written.

## docs/prd/03-architecture.md (43 lines)

- L10 [timer]: "|  auth, routing,  state machine,     task queues,    timers, outbox, |"
- L12 [init()]: "|  validation      CAS, outbox        affinity        schedules, jobs |"
- L14 [advisory]: "|  SQL, LISTEN/NOTIFY, advisory locks"
- L23 [LISTEN]: "3. **Dispatcher:** task queues. Pollers long-poll, and tasks are claimed with `FOR UPDATE SKIP LOCKED`. `LISTEN/NOTIFY` on one dedicated long-lived connection per process"
- L24 [singleton]: "4. **Background:** timer processor, outbox processor (child starts, external signals, parent notifications, bridge calls), schedule engine, retention pruner, archiver, jo"
- L26 [SKIP LOCKED]: "Tier 1 uses no shard ownership: any replica may process any task because every task claim is a single `SKIP LOCKED` statement and every state change is a single transacti"
- L33 [atomic]: "- **I4:** the commands from one workflow task are applied atomically and in order."
- L40 [goroutine]: "One composition root (`internal/bootstrap`) constructs everything and owns process lifecycle via `errgroup`: every goroutine has an owner, a stop condition and an error path; c"
- Verdicts: statements enumerate Go design decisions; defects are numbered in GO_AUDIT.md (G-101+ this pass), fixes applied in Phase 5. Statements without a G-ID are idiomatic as written.

## docs/prd/04-event-and-command-model.md (29 lines)

- L8 [Get[A-Z]]: "- *Workflow task:* Scheduled, Started, Completed, TimedOut, Failed. Speculative workflow tasks may exist in mutable state and in the task queue without persisted Schedule"
- L20 [atomic]: "Commands carry optional `event_group_markers` populated from explicit event groups and, for update-handler commands, the implicit inbound update group; the server copies "
- L22 [context]: "**Naming of SDK helpers and events.** Compensation helpers are called a compensation plan (`NewCompensationPlan`). The cleanup context that survives cancellation is a det"
- L24 [context]: "**Event envelope:** `event_id`, `event_time`, `event_type`, `version` (for replication), `attributes` (typed per event), `task_id` (the originating task), optional `event"
- Verdicts: statements enumerate Go design decisions; defects are numbered in GO_AUDIT.md (G-101+ this pass), fixes applied in Phase 5. Statements without a G-ID are idiomatic as written.

## docs/prd/05-data-model.md (165 lines)

- L9 [global]: "is_global boolean NOT NULL DEFAULT false, active_cluster text,"
- L31 [context]: "started_by_principal jsonb, last_worker_principal jsonb, closed_by_principal jsonb,   -- N08: {type, name, auth_context?}; auth_context is opaque bytes and never sensitiv"
- L36 [init()]: "parent jsonb,                   -- {namespace, workflow_id, run_id, initiated_event_id}"
- L42 [init()]: "affinity_queue text, affinity_worker text,"
- L46 [init()]: "virtual_time jsonb,             -- W29: config, accumulated skipped duration, initial skipped duration, session skip count, fast-forward info"
- L47 [timer]: "mutable_state jsonb NOT NULL,   -- pending activities, timers, children, buffered events, update state (including update completion callbacks), request IDs, pause/reset/o"
- L59 [context]: "principal jsonb,                -- N08: authenticated principal that caused the event (type, name, optional opaque auth_context)"
- L77 [timer]: "-- Timers: user timers, activity and workflow timeouts, retries, start delay, retention"
- L78 [timer]: "CREATE TABLE timer_tasks ("
- L82 [timer]: "CREATE INDEX timer_tasks_due ON timer_tasks (fire_at, id);"
- L102 [context]: "annotations jsonb, indexed_attributes jsonb, principal jsonb,   -- principal stores only type and name for filtering; never auth_context"
- L156 [context]: "Also required (shape left to you, documented in `DECISIONS.md`): `releases` and `builds` (Q05; build has metadata, compute config, drainage status and last checked time),"
- L158 [timer]: "Trade-off to document: pending activities, timers and children live in the `mutable_state` JSONB column for simplicity. Benchmark the cost of rewriting it on every transa"
- L160 [context]: "Pending activities in `mutable_state` carry `pause_info` (source `manual` or `rule`, identity, reason, request_id, paused_at, and rule_id when source is `rule`), the rese"
- ... and 1 more matching lines (see GO_AUDIT grep log).
- Verdicts: statements enumerate Go design decisions; defects are numbered in GO_AUDIT.md (G-101+ this pass), fixes applied in Phase 5. Statements without a G-ID are idiomatic as written.

## docs/prd/06-execution-semantics-01-14.md (158 lines)

- L9 [timer]: "One transaction: apply the ID reuse and conflict policy against `current_executions`; insert the execution; append `ExecutionStarted` (event 1) and `WorkflowTaskScheduled"
- L13 [timer]: "With `start_delay` the first workflow task waits behind a timer (W21). Start delay is incompatible with cron and schedules; only the initial run is delayed, not rollovers"
- L17 [pool]: "1. **Poll:** a worker long-polls a task queue (up to 60s). Waiting happens outside any transaction (LISTEN, timer, or the request context) and holds no pool connection. E"
- L18 [init()]: "2. **Deliver:** the response carries the task token and the history (full history, or only the events since the last completed task for an affinity poll), plus any querie"
- L20 [timer]: "4. **Complete:** the worker sends commands. In one transaction the engine locks the execution row, checks `db_version` and the token, appends `WorkflowTaskCompleted`, the"
- L21 [timer]: "5. **Buffered events:** signals, activity results and timer firings that arrive while a workflow task is outstanding are held in `mutable_state.buffered_events` and appen"
- L22 [panic]: "6. **Timeout and failure:** a workflow task timeout (default 10s, maximum 120s) appends `WorkflowTaskTimedOut` and reschedules with exponential backoff capped at 10 minut"
- L23 [channel]: "7. **Large completions, speculative tasks, session binding and early heartbeats:** a completion larger than the 4 MiB request cap can be split into ordered intermediate p"
- L27 [timer]: "The SDK replays by matching each command the workflow code produces against the next command-producing event in history. Any mismatch (different activity type, different "
- L29 [panic]: "Compatibility rules: changing a workflow signature or result type can break replay; changing an activity's arguments or options is compatible when the activity type and a"
- L34 [init()]: "- Retries happen on the server with no new history events until the final outcome. On a retryable failure compute the next interval (`min(max_interval, initial * coeff^(a"
- L35 [timer]: "- Timeouts are timer rows: schedule-to-start, start-to-close, schedule-to-close, heartbeat. Validation follows Appendix B: at least one of start-to-close and schedule-to-"
- L36 [sync.]: "- Async completion: a worker returns `activity.ErrCompletionPending`, and any process later completes or fails the activity by task token, or by activity ID plus workflow"
- L40 [context]: "short activities executed on the workflow worker with no dispatch round trip. While an inline activity runs, the workflow task heartbeats at about 80% of the 10s workflow"
- ... and 17 more matching lines (see GO_AUDIT grep log).
- Verdicts: statements enumerate Go design decisions; defects are numbered in GO_AUDIT.md (G-101+ this pass), fixes applied in Phase 5. Statements without a G-ID are idiomatic as written.

## docs/prd/07-execution-semantics-15-23.md (208 lines)

- L5 [timer]: "gated by a dynamic config feature flag (`workflow.pauseEnabled`, default false). Appends `ExecutionPaused` (identity, reason, request ID) and marks the run paused; the ca"
- L9 [context]: "stops retries without closing the activity. A running attempt continues; if it heartbeats, the SDK signals pause through the activity context (`activity.ErrPaused` in Go)"
- L17 [timer]: "patch timeouts (schedule-to-close, start-to-close, schedule-to-start, heartbeat), retry policy, task queue or for a Direct Activity before first dispatch the start delay "
- L23 [context]: "An activity execution with no parent workflow. It has the same retry policy, four timeouts, heartbeats, cancellation, async completion, pause, unpause, reset and option u"
- L37 [init()]: "`following` workflows never inherit a version. A pinned workflow passes its build to a pinned child when the child's task queue belongs to the same release: the child's f"
- L57 [atomic]: "reset with move (W25) resets an execution and assigns it to a chosen build in the same operation; reset with update options applies a build override atomically after rese"
- L61 [panic]: "the Go worker option `PreferredVersionProvider` can choose which supported version a new `VersionGate` marker records without changing replay safety. It receives workflow"
- L63 [sleep]: "- Tests: roll out, ramp to 10%, roll back, and show that a `pinned` execution survives a rollout while a `following` one moves; deleting a draining build fails unless dra"
- L73 [sync.]: "a cluster-scoped registry of endpoints with unique names; creating a duplicate name fails. An endpoint maps a name to a target namespace and task queue (both required tog"
- L81 [sync.]: "a call has a schedule-to-close timeout and maximum (Chronos default maximum unlimited (`0`), configurable by dynamic config (`bridge.maxScheduleToClose`); the reference s"
- L85 [mutex]: "per caller-namespace and endpoint pair. It opens after 5 consecutive retryable errors (timeouts count), stays open 60 seconds, then allows one probe (half-open) claimed a"
- L89 [sync.]: "the engine dispatches a task of kind `bridge` to the handler's task queue (`PollBridgeTasks`). A handler answers synchronously with the result, or asynchronously by retur"
- L93 [init()]: "`POST /namespaces/{namespace}/bridge/callback` with a signed token. Delivery uses the outbox with retries and backoff and is idempotent. Callbacks attached to a workflow "
- L95 [context]: "#### Serialization context (T32)"
- ... and 15 more matching lines (see GO_AUDIT grep log).
- Verdicts: statements enumerate Go design decisions; defects are numbered in GO_AUDIT.md (G-101+ this pass), fixes applied in Phase 5. Statements without a G-ID are idiomatic as written.

## docs/prd/08-execution-semantics-24-31.md (174 lines)

- L5 [goroutine]: "payload converter, then payload codec, then offload. Offload therefore stores already-encrypted bytes. A payload whose serialized size, including metadata, reaches or exc"
- L9 [interface]: "the driver interface is `converter.StorageDriver` with `Name() string` (unique name stored in each claim), `Type() string` (stable type identifier, for example `aws.s3dri"
- L32 [pool]: "a build of a release may have one or more *scaling groups*, each identified by a key (default `default`), with a compute provider that starts workers and scaler settings."
- L44 [init()]: "minimum instances 0, maximum 30, initial instances 0, utilization target 0.8, scale-down stabilization 90s, scale-up cooldown 2000ms, scale-down cooldown 60000ms, and met"
- L48 [pool]: "a Lambda invocation is limited to 15 minutes; AgentCore microVMs run up to 8 hours with a default 15-minute idle timeout; Modal functions obey their function timeout; Clo"
- L60 [global]: "each worker sends `RecordWorkerHeartbeat` on an interval (default 60 seconds; the client option `WorkerHeartbeatInterval` accepts 1s to 60s inclusive or a negative value "
- L72 [channel]: "`GetWorkerSettings` and `UpdateWorkerSettings` (reference worker-configuration methods; mapping in the audit) target exactly one worker selected by `worker_instance_key` "
- L74 [channel]: "#### Worker control channel"
- L76 [channel]: "a worker can advertise a dedicated per-worker control queue (Chronos internal queue name `chronos-system/worker-control/<namespace>/<groupingKey>`, carried in workflow an"
- L84 [init()]: "a stopping worker calls `ShutdownWorker`. The dispatcher completes its outstanding long polls with empty responses, stops dispatching to it, resets its affinity queue so "
- L91 [context]: "`session.Create(ctx, session.Options{CreationTimeout, ExecutionTimeout})` schedules a session-creation activity on the shared queue. `ExecutionTimeout` and `CreationTimeo"
- L99 [context]: "an extension bundles interceptors, context propagators, payload converters, codecs, definitions (workflows, activities, bridge handlers) and start and stop hooks; registe"
- L103 [context]: "a worker plugin contract registers model-call, model-context-protocol (MCP) and agent-to-agent (A2A) activities at worker start and closes cached MCP toolsets at worker s"
- L108 [init()]: "`sdk/agent` provides `agent.Loop(ctx, cfg)`, a deterministic workflow loop that calls a model activity, executes requested tool calls as activities concurrently with retr"
- ... and 9 more matching lines (see GO_AUDIT grep log).
- Verdicts: statements enumerate Go design decisions; defects are numbered in GO_AUDIT.md (G-101+ this pass), fixes applied in Phase 5. Statements without a G-ID are idiomatic as written.

## docs/prd/09-execution-semantics-32-37.md (146 lines)

- L5 [context]: "workflow task completion can be split into ordered pages. `page_number` is 0-indexed; `intermediate_page=true` marks a non-final page; the final page has `page_number` eq"
- L9 [goroutine]: "a speculative workflow task can exist only in memory without persisted `WorkflowTaskScheduled`/`WorkflowTaskStarted` events. It is created by an update arriving at an idl"
- L13 [timer]: "an experimental best-effort notification sent to the worker that currently has a workflow task started when its first eligible buffered input arrives or when an update is"
- L20 [context]: "`UpdateWorkflow` requests carry `request_id`, `completion_callbacks`, `links` and a propagated bridge serialization context. A request with callbacks requires a non-empty"
- L28 [context]: "callbacks fire when an update reaches a terminal state: completion (success or failure outcome), validator rejection (using the stored rejection failure), or workflow clo"
- L32 [sync.]: "callback additions are validated against aggregate limits before the update reaches the worker, including callbacks of other updates still pending or in flight (`Validate"
- L43 [init()]: "namespace capability `poller_autoscaling` is always true in the self-hosted server; `automatic_poller_enrollment` follows `frontend.pollerAutoscalingAutoEnroll` (default "
- L47 [sync.]: "poll responses may include `PollerScalingDecision{poll_request_delta_suggestion}`. The server suggests `-1` (scale down) when a poll has waited at least `matching.pollerS"
- L64 [context]: "every bridge operation can be implemented with a single **bridge operation handler** that receives a context with the operation's 10-second handler deadline, the operatio"
- L66 [sync.]: "#### Async backing rules"
- L68 [sync.]: "update-backed operations must use the accepted wait stage, set an update ID (defaulting to the request ID), pass an explicit callback URL and return an async result with "
- L72 [sync.]: "a handler may query, signal or signal-or-start existing workflows through the bridge-aware client as part of a synchronous operation, with as many calls as fit inside the"
- L80 [context]: "a dynamic bridge operation handler receives the operation name through handler metadata and its input as a raw payload value, allowing one fallback handler to serve unkno"
- L93 [context]: "when the source call closes for success, failure, timeout or cancellation, the server starts the callback operation and passes a strongly typed completion notification re"
- ... and 3 more matching lines (see GO_AUDIT grep log).
- Verdicts: statements enumerate Go design decisions; defects are numbered in GO_AUDIT.md (G-101+ this pass), fixes applied in Phase 5. Statements without a G-ID are idiomatic as written.

## docs/prd/10-api.md (44 lines)

- L7 [context]: "| WorkflowService (clients) | StartWorkflow, SignalWorkflow, SignalOrStartWorkflow, QueryWorkflow, UpdateWorkflow (request ID, completion callbacks, links, propagated bri"
- L8 [Get[A-Z]]: "| WorkerService (workers) | PollWorkflowTasks (supports eager start, session worker options, early-heartbeat capability, worker control queue, poller scaling decision and"
- L9 [context]: "| ActivityService | Unified activity operations: PauseActivity, UnpauseActivity, ResetActivity, UpdateActivityOptions (workflow_id present targets a workflow activity, ab"
- L12 [Get[A-Z]]: "| ReleaseService | CreateRelease, ListReleases, DescribeRelease, DeleteRelease, CreateBuild, ListBuilds, DescribeBuild, DeleteBuild, SetCurrentBuild, SetRampingBuild, Set"
- L13 [context]: "| BridgeService | CreateBridgeEndpoint, UpdateBridgeEndpoint, DeleteBridgeEndpoint, GetBridgeEndpoint, ListBridgeEndpoints (endpoint includes access policy, description, "
- L15 [Get[A-Z]]: "| AdminService | AddIndexedAttributes, RemoveIndexedAttributes, ListIndexedAttributes, CreateApiKey, ListApiKeys, RevokeApiKey, GetClusterInfo, ListClusters, AddOrUpdateR"
- L16 [Get[A-Z]]: "| AlertService (X10) | ListAlertRules, GetAlertRule, SetAlertRule, DeleteAlertRule, ListAlertEvents |"
- L17 [Get[A-Z]]: "| JobsService (X01) | EnqueueJob, EnqueueJobs (up to 1000), PollJobs, AckJob, FailJob, HeartbeatJob, GetJob, ListJobs, CancelJob, RetryJob, QueueAdmin |"
- L18 [Get[A-Z]]: "| ApprovalService (X04) | ListApprovals, GetApproval, DecideApproval |"
- L20 [init()]: "| DefinitionService (X03, X15) | ApplyDefinition, ListDefinitions, DeleteDefinition, ApplyConfig |"
- L23 [init()]: "**Extension-only methods.** The 138 parity mappings are exactly the rows of `docs/parity/api-rpcs.csv` (Appendix G). Methods with no inventory row are Chronos extensions:"
- L25 [timer]: "**Authentication principal fields.** Event attribution and Direct Activity principal records use `Principal{type, name, auth_context}` where `auth_context` is opaque byte"
- L31 [channel]: "| `NamespaceCapabilities` | `eager_workflow_start`, `sync_update`, `async_update`, `worker_heartbeats`, `reported_problems_attribute`, `workflow_pause`, `direct_activitie"
- L35 [init()]: "**Compatibility method mappings.** All 123 RPCs of the current reference `WorkflowService` definition and all 15 RPCs of the reference operator service (138 RPCs total) h"
- ... and 1 more matching lines (see GO_AUDIT grep log).
- Verdicts: statements enumerate Go design decisions; defects are numbered in GO_AUDIT.md (G-101+ this pass), fixes applied in Phase 5. Statements without a G-ID are idiomatic as written.

## docs/prd/11-go-sdk.md (99 lines)

- L3 [panic]: "The SDK is a **separate Go module** (`github.com/<owner>/chronos/sdk`) so that applications do not pull in server dependencies. Public packages: `client`, `worker`, `work"
- L8 [goroutine]: "// Workflow: deterministic, replayed from history. No I/O, no time.Now, no raw goroutines."
- L53 [timer]: "`ExecuteActivity`, `ExecuteInlineActivity` (T2), `ExecuteChildWorkflow`, `ExecuteBridgeCall` (T3), `Sleep`, `NewTimer`, `NewSignalChannel`, `NewSelector`, `Go` (determini"
- L55 [goroutine]: "**Deterministic scheduler requirement:** each workflow coroutine runs on its own goroutine, but only one is runnable at a time. A dispatcher resumes coroutines in a fixed"
- L59 [context]: "- **Activity:** `activity.RecordHeartbeat(ctx, details...)`, `activity.HasHeartbeatDetails`, `activity.HeartbeatDetails`, `activity.Info` returning `AttemptInfo` (attempt"
- L60 [context]: "- **Client:** `client.New(client.Options{...}) (*client.Client, error)` — lazy, no network I/O until the first RPC, so it takes no context — with `client.Options{PayloadC"
- L61 [channel]: "- **Worker settings and virtual time:** a worker fetches its settings at startup and applies pushed `GetWorkerSettings`/`UpdateWorkerSettings` updates over the worker con"
- L62 [interface]: "- **Worker:** `worker.New(client, taskQueue, worker.Options{...}) (*worker.Worker, error)`; all option-validation failures are returned as errors. Options: `Identity`, `W"
- L68 [channel]: "- **Embedded server (T16):** `local.Start(ctx, opts)` runs the server in-process for tests and local development. Options are `WithConfig`, `WithConfigLoader(configDir, e"
- L70 [interface]: "- **Metrics (T17):** a metrics handler interface with Prometheus, StatsD and OpenMetrics implementations, emitting client and worker metrics with the names and tags in Ap"
- L71 [init()]: "- **Worker tuning (T18, Q18):** poller behaviors `WorkflowTaskPollerBehavior`, `ActivityTaskPollerBehavior` and `BridgeTaskPollerBehavior` are stable options and are mutu"
- L73 [context]: "- **Cancellation and handlers (T20):** cancellation scopes, detached contexts, wait conditions, and a warning when a workflow ends while signal or update handlers are sti"
- L75 [context]: "- **Bridge (T13, T14, T31, T32, T35, T36):** `bridge` package with a unified **bridge operation handler** (`NewOperation`, `MustNewOperation`, `NewDynamicOperation`, `Mus"
- L76 [context]: "- **Sessions, streams, offload, extensions:** `session` package (`session.Create`, `session.Complete`, `session.ErrFailed`; required `CreationTimeout` and `ExecutionTimeo"
- ... and 9 more matching lines (see GO_AUDIT grep log).
- Verdicts: statements enumerate Go design decisions; defects are numbered in GO_AUDIT.md (G-101+ this pass), fixes applied in Phase 5. Statements without a G-ID are idiomatic as written.

## docs/prd/12-chronos-plus.md (69 lines)

- L8 [SKIP LOCKED]: "- Claim with `FOR UPDATE SKIP LOCKED` ordered by priority, then `run_at`. Lease with heartbeats, a reaper requeues expired leases, retries use exponential backoff with fu"
- L35 [sleep]: "- { id: welcome, sleep: 1h }"
- L39 [sleep]: "Step kinds: `http`, `activity` (call a registered activity by name), `connector` (X13), `sleep`, `wait_signal`, `approval`, `if`, `parallel`, `foreach`, `child`, `set`. T"
- L43 [Get[A-Z]]: "`approval.Request(ctx, opts)` creates an approval row keyed by workflow ID, run ID and request ID (idempotent per key), waits on a signal or timeout, and returns the deci"
- L51 [timer]: "The history page has: a compact event timeline grouped by activity, timer and child; a waterfall showing duration and gaps; a parent and children tree; a replay stepper ("
- L55 [timer]: "- **Time-skipping dev server (X08):** `chronos dev --skip-time` advances the server clock only for timers, workflow task timers, retries and schedule next-fire calculatio"
- L57 [timer]: "- **Deadlines (X12):** a workflow calls `workflow.Deadline(ctx, workflow.DeadlineOptions{At, Escalation})` or declares a deadline in its start options. Escalation kinds: "
- L59 [init()]: "- **Config as code (X15):** `chronos apply -f dir/` reads YAML for namespaces, task queues, releases, indexed attribute definitions, schedules, concurrency groups, trigge"
- L60 [Get[A-Z]]: "- **Quotas and metering (X14):** per-namespace limits on concurrent executions, actions per second (starts, signals, updates and schedule actions count as actions), and s"
- L64 [Get[A-Z]]: "An alert rule is a namespace-scoped record with a unique name and: a filter expression over workflow attributes (using the catalog filter language), a rule kind `duration"
- Verdicts: statements enumerate Go design decisions; defects are numbered in GO_AUDIT.md (G-101+ this pass), fixes applied in Phase 5. Statements without a G-ID are idiomatic as written.

## docs/prd/13-web-ui.md (23 lines)

- L14 [init()]: "10. **Approvals inbox (X04), declarative definitions (X03), webhooks (X05), alert rules and open alerts (X10), quotas (X14).**"
- L15 [pool]: "11. **Admin:** namespaces (including capabilities and limits, soft delete, restore, and restore status; soft-deleted namespaces can be filtered and restored), indexed att"
- L16 [sync.]: "12. **Local example workbench and agents page:** `/namespaces/:namespace/catalog` and `/namespaces/:namespace/catalog/:exampleId` are a local-development-only example wor"
- Verdicts: statements enumerate Go design decisions; defects are numbered in GO_AUDIT.md (G-101+ this pass), fixes applied in Phase 5. Statements without a G-ID are idiomatic as written.

## docs/prd/14-cli.md (20 lines)

- L12 [global]: "- **Admin:** `chronos namespace create|describe|list|update|delete|failover|soft-delete|restore|describe-restore`, `chronos admin cluster describe|health|list|remove|syst"
- L13 [init()]: "- **Chronos+:** `chronos jobs enqueue|list|retry|cancel`, `chronos definition apply|list|delete`, `chronos approval list|decide`, `chronos quota get|set`, `chronos alert "
- Verdicts: statements enumerate Go design decisions; defects are numbered in GO_AUDIT.md (G-101+ this pass), fixes applied in Phase 5. Statements without a G-ID are idiomatic as written.

## docs/prd/15-observability.md (9 lines)

- L3 [pool]: "- **Prometheus:** the service metric families in Appendix I.1 and the complete service metric name catalog in Appendix I.5.1, all prefixed `chronos_`: per-service request"
- L4 [context]: "- **Tracing:** OpenTelemetry spans for every API call and task, with trace context stored in workflow headers so a trace follows a workflow across activities and children"
- Verdicts: statements enumerate Go design decisions; defects are numbered in GO_AUDIT.md (G-101+ this pass), fixes applied in Phase 5. Statements without a G-ID are idiomatic as written.

## docs/prd/16-non-functional-requirements.md (15 lines)

- L9 [timer]: "| Latency | Idle schedule-to-start p99 under 50ms with NOTIFY wakeups; timer firing within 100ms of due time under normal load |"
- L12 [pool]: "| Operations | Config by env vars, flags and file, validated at startup. Graceful shutdown drains in under 30s (stop accepting → drain → close pools). `GOMEMLIMIT` is set"
- Verdicts: statements enumerate Go design decisions; defects are numbered in GO_AUDIT.md (G-101+ this pass), fixes applied in Phase 5. Statements without a G-ID are idiomatic as written.

## docs/prd/17-testing-strategy.md (45 lines)

- L4 [init()]: "2. **Conformance suite** (`test/conformance`): one scenario per parity row, named by ID, run against a real server and Postgres through the shared harness of item 8 below"
- L7 [timer]: "5. **Torture test** (`make torture`): run a fleet of 10,000 workflows that mix activities with random failures, timers, signals, updates, child workflows and rollover, wh"
- L8 [timer]: "6. **Concurrency tests:** 50 pollers contending for tasks never claim a task twice, concurrency limits are never exceeded, and two replicas never both fire the same sched"
- L10 [package ]: "8. **Integration tests** with `testcontainers-go` for every API method, auth scope check and retention path, behind the `integration` build tag. One shared container per "
- L13 [goroutine]: "11. `make test` runs unit tests with `-race -count=1`. Use `goleak` in `TestMain` of every package that starts goroutines, with an explicit ignore list for pgxpool and `n"
- L24 [context]: "- **Update and query semantics (W05, W06, W19, W30, W31, W32):** validators accept or reject deterministically, wait-for-accepted and wait-for-completed return the docume"
- L28 [init()]: "- **Affinity queues, workflow cache and host/session placement (Q03, Q15, T12, A14):** affinity task queues and workflow cache deliver tasks to the worker holding the exe"
- L29 [timer]: "- **Schedules (S01-S04, W17, W29):** cron and interval specs, calendar specs with exclusions, jitter and time zones including DST, pause/unpause, trigger, delete, overlap"
- L31 [init()]: "- **Archival (N05):** closed workflow histories and catalog records archive to filesystem, S3-compatible and Google Cloud Storage drivers, read APIs return archived histo"
- L32 [global]: "- **Replication and failover (T11, N07, N09, N06):** two engines on separate PostgreSQL instances propagate histories and catalogs, active-passive global namespaces fail "
- L33 [context]: "- **Bridge operations and callbacks (T13, T14, T31, T32, T35, T36):** endpoint registry create/describe/update/delete enforces unique names, synchronous and asynchronous "
- L36 [context]: "- **Dynamic configuration scoping and worker settings (D01, Q10, Q11, Q14, N08):** each key in Appendix A.1 loads with its scope and default and reloads live; overrides r"
- L38 [init()]: "- **Cron and start-delay interaction (W17, W21, S01):** cron-on-start creates sequential runs with same workflow ID, applies backoff on close, rejects combination with st"
- L41 [init()]: "- **Indexed-attribute definitions and limits (V02, W14, A11, Appendix E):** each supported type (Keyword, Text, Int, Double, Bool, Datetime, KeywordList) round-trips, res"
- ... and 2 more matching lines (see GO_AUDIT grep log).
- Verdicts: statements enumerate Go design decisions; defects are numbered in GO_AUDIT.md (G-101+ this pass), fixes applied in Phase 5. Statements without a G-ID are idiomatic as written.

## docs/prd/18-benchmarks.md (6 lines)

- L3 [pool]: "`chronos bench` (a CLI subcommand only — there is no HTTP load-generator endpoint) produces `docs/BENCHMARKS.md` with machine specs, Postgres version and settings, and th"
- Verdicts: statements enumerate Go design decisions; defects are numbered in GO_AUDIT.md (G-101+ this pass), fixes applied in Phase 5. Statements without a G-ID are idiomatic as written.

## docs/prd/19-repository-structure.md (161 lines)

- L26 [errgroup]: "│   ├── app/                      # composition root: construct adapters, wire dependencies, own lifecycle via errgroup"
- L38 [init()]: "│   ├── dispatcher/               # task queues, pollers, affinity routing, priority and fairness"
- L40 [timer]: "│   │   ├── timers/  outbox/      # timer firing and transactional outbox delivery"
- L96 [sync.]: "│   ├── sync-prd.sh               # regenerates PRD.md from docs/prd/*.md"
- L112 [package ]: "### 17.1 Module and package responsibilities"
- L114 [pool]: "- **Composition root (`internal/bootstrap`)** is the only package that constructs concrete infrastructure: pgx pool, PostgreSQL adapter, gateway servers, background workers, em"
- L117 [interface]: "- **Transport adapters (`internal/gateway`, `internal/stream`, `internal/wirecompatibility`)** decode and validate transport input, authenticate/authorize, translate to domain call"
- L118 [context]: "- **Domain packages (`internal/workflowexecution` and feature packages such as `catalog`, `rules`, `virtual`, `releases`, `bridge`, `alerts`, `offload`, `provision`, `registry`, `se"
- L119 [interface]: "- **Persistence adapter (`internal/persistence`, `internal/persistence/postgres`)** owns pgx, sqlc-generated queries generated from `sqlc.yaml`, embedded migrations, catalog SQL bind"
- L120 [context]: "- **Background workers (`actor loops in their owning slices`)** compose domain operations with task queues and store ports using leases and context cancellation. They are idempotent, b"
- L121 [panic]: "- **Public SDK (`sdk/`)** exports only documented packages; `sdk/internal` holds replay, deterministic scheduling and wire-conversion code that is not part of the public "
- L133 [global]: "| `internal/bootstrap` | all `internal/*` application/adapter packages, `gen`, `web` | `sdk` (including nested modules), package-level global state |"
- L134 [interface]: "| `internal/commandline` | service interfaces it declares itself and that `internal/bootstrap` implements/adapts, `internal/administrationistration`, `internal/diagnosticsnostics`, output/format helpers; `sdk/lint` a"
- L135 [interface]: "| `internal/diagnosticsnostics` | `internal/administrationistration` interfaces, schema-lifecycle helpers, `internal/persistence/postgres` only for PostgreSQL schema setup/update/create/drop | `internal/gatew"
- ... and 10 more matching lines (see GO_AUDIT grep log).
- Verdicts: statements enumerate Go design decisions; defects are numbered in GO_AUDIT.md (G-101+ this pass), fixes applied in Phase 5. Statements without a G-ID are idiomatic as written.

## docs/prd/20-go-engineering-standards.md (84 lines)

- L3 [pool]: "These rules are normative for all Go code (server, SDK, controller, examples, sketches). They change no product behavior; where a rule touches behavior-adjacent ground (t"
- L7 [interface]: "- **Layout** (section 17): commands thin under `cmd/`, private code under `internal/`, public code only in the SDK modules. No `pkg/`, and no dumping-ground packages name"
- L9 [Get[A-Z]]: "- **Initialisms** are always all-upper or all-lower, never mixed: `ID`, `URL`, `HTTP`, `HTTPS`, `SQL`, `JSON`, `XML`, `API`, `SDK`, `RPC`, `TLS`, `UUID` (CodeReview). So "
- L10 [mutex]: "- **Receivers:** one or two letters, consistent per type (`c` Client, `w` Worker, `f` Future); never `self`/`this`/`me`. Pointer receivers for types with mutexes or mutat"
- L16 [goroutine]: "- **Interfaces are defined by the consumer**, in the consumer's package, only when a second implementation, a boundary, or a test seam needs one (CodeReview). Accept inte"
- L17 [global]: "- **Constructors:** `New(deps, opts)` with required dependencies as parameters and an `Options` struct for optional configuration (canonical example in 18a). Constructors"
- L18 [interface]: "- **Generics** only at the SDK boundary where they remove real duplication (typed facades over the dynamic core, section 9.7); never in engine/store internals. Public API"
- L22 [context]: "- `context.Context` is the first parameter of every blocking or fallible exported function, is propagated to every blocking call, and is **never stored in a struct** (Cod"
- L23 [context]: "- Deadlines are set at boundaries (RPC handlers, store calls, outbound HTTP); `context.WithoutCancel` is for bounded cleanup only (e.g. releasing a lease during shutdown)"
- L27 [context]: "- Wrap with context and `%w` (`fmt.Errorf("claim task: %w", err)`); never log-and-return the same error; never discard errors with `_`. Classify with `errors.Is`/`errors."
- L31 [goroutine]: "- Every goroutine has an owner (`errgroup` or an explicit lifecycle type with `Close`/`Stop`), a stop condition and an error path (canonical example in 18a). Channels: ow"
- L32 [pool]: "- Shutdown order (section 4.2): stop accepting → drain (existing 30s bound) → close pools/listeners. `-race` and `goleak` are CI gates (section 15)."
- L36 [timer]: "- One standard: the injected `clock.Clock` (`Now() time.Time; NewTimer(d) Timer`) is the time source for engine, dispatcher, backgrounds and store lease logic (18a). `tes"
- L40 [context]: "- Native pgx only, no ORM; sqlc for static queries, hand-written transaction functions in `internal/persistence/postgres`. Parameterized queries only. Every query carries a con"
- ... and 12 more matching lines (see GO_AUDIT grep log).
- Verdicts: statements enumerate Go design decisions; defects are numbered in GO_AUDIT.md (G-101+ this pass), fixes applied in Phase 5. Statements without a G-ID are idiomatic as written.

## docs/prd/20a-go-reference-patterns.md (513 lines)

- L8 [package ]: "package client"
- L37 [context]: "// is lazy), so it takes no context.Context."
- L59 [package ]: "package client"
- L62 [context]: ""context""
- L69 [var ]: "var ErrWorkflowAlreadyStarted = errors.New("workflow already started")"
- L72 [var ]: "var ErrStaleTaskToken = errors.New("stale task token")"
- L75 [context]: "// It unwraps to the underlying cause so context.Canceled and"
- L76 [context]: "// context.DeadlineExceeded stay detectable with errors.Is."
- L91 [var ]: "var ErrServer = errors.New("server error")"
- L100 [context]: "if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {"
- L108 [var ]: "var _ = classify"
- L114 [package ]: "package workflow"
- L153 [interface]: "### 18a.3 Consumer-defined interfaces, concrete returns"
- L156 [package ]: "package engine"
- ... and 52 more matching lines (see GO_AUDIT grep log).
- Verdicts: statements enumerate Go design decisions; defects are numbered in GO_AUDIT.md (G-101+ this pass), fixes applied in Phase 5. Statements without a G-ID are idiomatic as written.

## docs/prd/21-delivery-and-devex.md (11 lines)

- No Go-design statements found (product/behavior text only). Verdict: idiomatic (no action).

## docs/prd/22-milestones-and-acceptance.md (27 lines)

- L10 [sync.]: "| M3 Activities | Schedule, poll, complete, fail, retry policy, four timeouts, heartbeat, async completion, cancellation (A01 to A05) | Chaos test kills workers mid-activ"
- L11 [timer]: "| M4 Timers | Timer processor, sleep, workflow timeouts, workflow task timeout (W07, W13 timeouts) | 10,000 timers fire within 100ms of due time at idle and survive a ser"
- L18 [timer]: "| M11 Tooling | CLI, dev mode, Go SDK test environment with time skipping, metrics and tracing (T02, T03, T04, T06) | A new user runs the quick start in under 60 seconds;"
- L20 [init()]: "| M13a Tier 2 execution depth | W17, W18, W20, W21, W22, W23, W26, W27, W28, W29, W31, W32, W33, A06, A07, A08, A09, A10, A11, A12, A13, A14, Q03, Q04, Q05, Q07, Q08, Q10"
- L22 [context]: "| M14 Full parity (Tier 3) | W19, W24, W25, W30, Q06, Q09, N04, N05, N07, N09, T10, T11, T12, T13, T14, T15, T23, T24, T25, T29, T31, T32, T35, T36, X10: bridge and direc"
- Verdicts: statements enumerate Go design decisions; defects are numbered in GO_AUDIT.md (G-101+ this pass), fixes applied in Phase 5. Statements without a G-ID are idiomatic as written.

## docs/prd/23-readme-requirements.md (6 lines)

- L3 [timer]: "In this order: name, one-line pitch, badges (CI, coverage, release, license); live demo link and a 15-second GIF of the dashboard; **Why Chronos** in three bullets; quick"
- Verdicts: statements enumerate Go design decisions; defects are numbered in GO_AUDIT.md (G-101+ this pass), fixes applied in Phase 5. Statements without a G-ID are idiomatic as written.

## docs/prd/24-agent-working-rules.md (16 lines)

- L10 [context]: "- Handle every error with context. Keep dependencies minimal and justify each in `DECISIONS.md`."
- L12 [init()]: "- **Definition of done (v0.1.0):** all Tier 1 rows pass in the conformance suite, the torture test passes, CI is green on Postgres 15, 16 and 17, benchmarks and docs are "
- L13 [init()]: "- **Definition of done (v1.0.0, parity complete):** every row in section 3.1 passes its conformance test, the final audit finds no unmapped feature, the torture and repli"
- Verdicts: statements enumerate Go design decisions; defects are numbered in GO_AUDIT.md (G-101+ this pass), fixes applied in Phase 5. Statements without a G-ID are idiomatic as written.

## docs/prd/25-beyond-parity-and-exclusions.md (6 lines)

- No Go-design statements found (product/behavior text only). Verdict: idiomatic (no action).

## docs/prd/26-appendix-a-limits-and-defaults.md (768 lines)

- L22 [context]: "| Callback source context and total callback size | 1 MiB per callback (`callback.bridgeHandler.sourceContext.maxSize`); 2 MiB total per execution; callback request timeo"
- L23 [sync.]: "| Bridge operation handler and completion callbacks (T35, T36) | handler deadline 10 seconds; at most one async backing per invocation; one signal per invocation through "
- L28 [init()]: "| Worker settings (Q14) | feature flag default true; workflow cache size and simple (`max_pollers`) or autoscaling (`min_pollers` >= 1, `max_pollers` >= min, `initial_pol"
- L29 [init()]: "| Namespace soft delete and restore (N09) | soft-delete flag `frontend.enableNamespaceSoftDelete` default false; restore convergence wait 5s (`frontend.namespaceRestoreCo"
- L30 [init()]: "| Session workers (Q15) | single-session flag `frontend.enableSingleSessionWorkers` default false; multi-session flag `frontend.enableMultiSessionWorkers` default false; "
- L32 [init()]: "| Speculative workflow tasks (W31) | in-memory schedule-to-start timeout 5s on normal/session queues and affinity queue schedule-to-start timeout on affinity queues; in-m"
- L35 [init()]: "| Poller scaling and poller groups (Q18) | `poller_autoscaling` capability always true; automatic enrollment flag `frontend.pollerAutoscalingAutoEnroll` default false; au"
- L36 [channel]: "| Worker control channel | dedicated per-worker control queue (`chronos-system/worker-control/<namespace>/<groupingKey>`), poll kind `worker_control`; activity-cancel com"
- L40 [timer]: "| Identifier length (workflow ID, workflow type, activity ID and type, timer ID, signal, query and update names and IDs, task queue name, indexed attribute names, namespa"
- L45 [global]: "| Namespace retention after close | default 72 hours; minimum 1 hour for a local namespace and 24 hours for a global namespace; 0 is rejected |"
- L50 [init()]: "| Affinity schedule-to-start timeout | 5 seconds |"
- L54 [global]: "| Service request-rate limits (RPS, per host) | gateway total `frontend.rps` 2,400 requests/second; gateway per-namespace `frontend.namespaceRPS` 2,400; concurrent long-r"
- L68 [context]: "| Bridge call limits (T13, T14) | single request timeout 10 seconds; minimum remaining request timeout 1.5 seconds; minimum remaining dispatch timeout 1 second; 30 concur"
- L74 [timer]: "| User metadata (W23) | static summary at most 200 bytes (single line); static details at most 20,000 bytes (multi-line); activity and timer summary at most 200 bytes |"
- ... and 413 more matching lines (see GO_AUDIT grep log).
- Verdicts: statements enumerate Go design decisions; defects are numbered in GO_AUDIT.md (G-101+ this pass), fixes applied in Phase 5. Statements without a G-ID are idiomatic as written.

## docs/prd/27-appendix-b-timeouts-retries-policies.md (48 lines)

- L3 [init()]: "**Workflow timeouts.** Execution timeout (whole chain including retries and rollovers): default unlimited (no timeout). Run timeout (one run): default equal to the execut"
- L7 [init()]: "**Retry policy (activities, optional for workflows).** `initial_interval` default 1 second, `backoff_coefficient` default 2.0, `maximum_interval` default 100 times the in"
- L11 [context]: "**Cancellation types.** Activities: `try_cancel` (default), `wait_cancellation_completed`, `abandon`. Child workflows: `abandon`, `try_cancel`, `wait_cancellation_complet"
- L13 [atomic]: "**Messages.** Update stages are `admitted`, `accepted` and `completed`; the standard wait options are `accepted` and `completed` (protocol persistence can carry `admitted"
- L15 [atomic]: "**Reset.** Choose an event after `WorkflowTaskStarted`; valid reset points are `WorkflowTaskStarted`, `WorkflowTaskCompleted`, `WorkflowTaskTimedOut` and `WorkflowTaskFai"
- L23 [context]: "**Bridge calls.** Timeouts: schedule-to-close maximum default unlimited (`0`, configurable; the managed reference service caps it at 60 days), schedule-to-start (zero mea"
- L31 [sync.]: "**Activity rules (W28).** Rule IDs are unique per namespace and at most the identifier limit; create rejects duplicate IDs or exceeding the default 10-rule limit with `In"
- L33 [timer]: "**Virtual time (W29).** Config fields: `enabled`, `fast_forward_config{id, duration, enable_fast_forward_propagation}`, `disable_propagation`, `max_session_skip_count` (z"
- L37 [context]: "**Update completion callbacks (W30).** `UpdateWorkflow` request fields: `request_id` (required when `completion_callbacks` is non-empty), `completion_callbacks`, `links`,"
- L41 [init()]: "**Session workers (Q15).** `WorkerSessionOptions` has exactly one of single-session (non-empty stable identity; session affinity queue named after stable identity; option"
- L43 [timer]: "**Completion pagination, speculative tasks and early heartbeat (Q16, Q17, W31).** Pagination: 0-indexed `page_number`, `intermediate_page` true for non-final pages, final"
- L45 [sync.]: "**Poller scaling, automatic enrollment and poller groups (Q18).** Namespace capability poller autoscaling is always true; automatic enrollment follows `frontend.pollerAut"
- Verdicts: statements enumerate Go design decisions; defects are numbered in GO_AUDIT.md (G-101+ this pass), fixes applied in Phase 5. Statements without a G-ID are idiomatic as written.

## docs/prd/28-appendix-c-event-catalog.md (136 lines)

- L3 [context]: "Every event has `event_id`, `event_time`, `event_type`, `version` and `task_id`, and may carry `event_group_markers` (explicit label, inbound event reference or inbound u"
- L7 [context]: "| ExecutionStarted | workflow\_type, task\_queue, input, execution, run and task timeouts, attempt, retry\_policy, cron\_schedule, first\_task\_backoff, parent (namespace"
- L11 [init()]: "| ExecutionCancelRequested | cause/reason, external\_initiated\_event\_id, external execution, identity |"
- L14 [init()]: "| ExecutionRolledOver | new\_run\_id, workflow\_type, task\_queue, input, timeouts, backoff\_start\_interval, initiator (workflow, retry, cron), failure, last\_completion"
- L21 [context]: "| UpdateAdmitted | request (including request ID, completion callbacks, links and propagated bridge serialization context), origin (reapplied by reset or replication) |"
- L22 [context]: "| UpdateAccepted | protocol\_instance\_id, accepted\_request\_message\_id, sequencing event ID, request (including completion callbacks, links and propagated bridge seria"
- L24 [init()]: "| WorkflowTaskScheduled | task\_queue (normal or affinity), start\_to\_close\_timeout, attempt; speculative tasks may hold this event only in memory until converted to no"
- L37 [timer]: "| TimerStarted | timer\_id, start\_to\_fire\_timeout, workflow\_task\_completed\_event\_id, user\_metadata |"
- L38 [timer]: "| TimerFired | timer\_id, started\_event\_id |"
- L39 [timer]: "| TimerCanceled | timer\_id, started\_event\_id, workflow\_task\_completed\_event\_id, identity |"
- L41 [init()]: "| ChildWorkflowStartFailed | cause, workflow\_id, workflow\_type, initiated\_event\_id, control |"
- L42 [init()]: "| ChildWorkflowStarted | initiated\_event\_id, execution, workflow\_type, header |"
- L43 [init()]: "| ChildWorkflowCompleted | result, initiated and started IDs |"
- L44 [init()]: "| ChildWorkflowFailed, ChildWorkflowTimedOut | failure, retry\_state, initiated and started IDs |"
- ... and 6 more matching lines (see GO_AUDIT grep log).
- Verdicts: statements enumerate Go design decisions; defects are numbered in GO_AUDIT.md (G-101+ this pass), fixes applied in Phase 5. Statements without a G-ID are idiomatic as written.

## docs/prd/29-appendix-d-commands-and-failures.md (185 lines)

- L11 [timer]: "| StartTimer | timer\_id (unique per run), start\_to\_fire\_timeout, user\_metadata |"
- L12 [timer]: "| CancelTimer | timer\_id |"
- L16 [init()]: "| Rollover | workflow\_type, task\_queue, input, timeouts, backoff\_start\_interval, retry\_policy, initiator, failure, last\_completion\_result, header, annotations, ind"
- L38 [init()]: "- **Caused by the service:** ResetWorkflow, ResetAffinityQueue (next task goes to the normal queue), FailoverCloseCommand, ForceCloseCommand, FeatureDisabled, WorkflowPau"
- L98 [init()]: "| Workflow task failure cause | 13 | `ResetAffinityQueue` |  |"
- Verdicts: statements enumerate Go design decisions; defects are numbered in GO_AUDIT.md (G-101+ this pass), fixes applied in Phase 5. Statements without a G-ID are idiomatic as written.

## docs/prd/30-appendix-e-catalog-and-filter.md (75 lines)

- No Go-design statements found (product/behavior text only). Verdict: idiomatic (no action).

## docs/prd/31-appendix-f-schedules.md (12 lines)

- L8 [init()]: "- **Operations:** create (optionally with an initial trigger or backfill), describe, update (full replacement of spec/action/policies/state; unspecified action/state fiel"
- Verdicts: statements enumerate Go design decisions; defects are numbered in GO_AUDIT.md (G-101+ this pass), fixes applied in Phase 5. Statements without a G-ID are idiomatic as written.

## docs/prd/32-appendix-g-api-catalog.md (20 lines)

- L5 [Get[A-Z]]: "| WorkflowService | StartWorkflow, ExecuteMultiOperation (update-or-start), SignalWorkflow, SignalOrStartWorkflow, QueryWorkflow, UpdateWorkflow, PollUpdate, CancelWorkfl"
- L6 [pool]: "| WorkerService | PollWorkflowTasks (eager start, session options, early-heartbeat capability, worker control queue, poller scaling decision, poller groups), CompleteWork"
- L7 [context]: "| ActivityService | PauseActivity, UnpauseActivity, ResetActivity, UpdateActivityOptions (unified targeting and fields in 7.15). Direct Activities: StartActivity (callbac"
- L10 [Get[A-Z]]: "| ReleaseService | CreateRelease, ListReleases, DescribeRelease, DeleteRelease, CreateBuild, ListBuilds, DescribeBuild, DeleteBuild, SetCurrentBuild, SetRampingBuild, Set"
- L12 [context]: "| BridgeService | CreateBridgeEndpoint (with access policy and description), UpdateBridgeEndpoint, DeleteBridgeEndpoint, GetBridgeEndpoint, ListBridgeEndpoints, PollBridg"
- L13 [Get[A-Z]]: "| AdminService | AddIndexedAttributes, RemoveIndexedAttributes, ListIndexedAttributes (maps reference GetSearchAttributes), CreateApiKey, ListApiKeys, RevokeApiKey, GetCl"
- L14 [Get[A-Z]]: "| AlertService | ListAlertRules, GetAlertRule, SetAlertRule, DeleteAlertRule, ListAlertEvents |"
- L15 [init()]: "| JobsService, ApprovalService, TriggerService, DefinitionService, EventsService, HealthService | as in section 8, plus `HealthService.Check` |"
- L17 [init()]: "Methods not in `api-rpcs.csv` (API keys, alerts, jobs, approvals, triggers, definitions, Direct Activities and Direct bridge calls beyond their parity rows, and the inter"
- Verdicts: statements enumerate Go design decisions; defects are numbered in GO_AUDIT.md (G-101+ this pass), fixes applied in Phase 5. Statements without a G-ID are idiomatic as written.

## docs/prd/33-appendix-h-cli-catalog.md (24 lines)

- L5 [context]: "- **workflow:** `cancel` (`--workflow-id` or `--query`, `--run-id`, `--headers`, `--reason`, `--rps`, `--yes`), `count` (`--query`), `delete` (`--workflow-id` or `--query"
- L7 [context]: "- **activity:** `start` (`--activity-id/-a` required, `--type`, `--task-queue`, `--input*` including `--input-base64`/`--input-file`/`--input-meta`, `--start-to-close-tim"
- L9 [init()]: "- **worker settings:** `worker settings get` (`--worker-instance-key` required, `--resource-id`), `worker settings set` (`--worker-instance-key` required, `--resource-id`"
- L12 [pool]: "- **task-queue:** `describe` (`--task-queue` required, `--task-queue-type workflow|activity|bridge` repeatable or all types when omitted, `--disable-stats`, `--legacy-mod"
- L13 [pool]: "- **release:** `create` (`--release` required), `delete` (`--release`), `list`, `describe` (`--release`), `create-build` (`--release`, `--build`), `describe-build` (`--re"
- L14 [init()]: "- **worker:** `list` (`--query`, `--include-system-workers`, `--limit`), `describe` (`--worker-instance-key` required, `--include-system-workers`), `count` (`--query`, `-"
- L15 [global]: "- **bridge:** `endpoint create|update|delete|get|list` (`--name` required, `--target-namespace`, `--target-task-queue` (both required together for a worker target) or `--"
- L16 [global]: "- **namespace:** `create` (`--retention`, `--global`, `--active-cluster`, `--cluster` repeatable, `--history-archival-state`, `--history-uri`, `--catalog-archival-state`,"
- L18 [context]: "- **diagnostic admin db (T37):** `chronos admin db` requires system/admin authorization and accepts `--address`, `--history-address`, `--namespace`, `--namespace-id`, `--"
- L21 [init()]: "- **Chronos+:** `jobs enqueue|list|retry|cancel`, `definition apply|list|delete`, `approval list|decide`, `quota get|set`, `alert list|set|delete|test`, `triggers list|de"
- Verdicts: statements enumerate Go design decisions; defects are numbered in GO_AUDIT.md (G-101+ this pass), fixes applied in Phase 5. Statements without a G-ID are idiomatic as written.

## docs/prd/34-appendix-i-metrics-ui-security.md (803 lines)

- L8 [sync.]: "| Polling and dispatch | `chronos_poll_success_total{task_queue,type}`, `chronos_poll_timeouts_total{task_queue,type}`, `chronos_no_poller_tasks{task_queue,type}`, `chron"
- L11 [timer]: "| Timers and schedules | `chronos_timer_lag_seconds`, `chronos_outbox_lag_seconds`, `chronos_schedule_action_success_total`, `chronos_schedule_missed_catchup_window_total"
- L17 [pool]: "| Bridge machinery | `chronos_dynamic_worker_pool_scheduler_enqueued_tasks_total`, `chronos_dynamic_worker_pool_scheduler_dequeued_tasks_total`, `chronos_dynamic_worker_p"
- L26 [init()]: "All SDK metrics carry the prefix `chronos_sdk_` and tags `namespace`, `task_queue`, `worker_type` (`ActivityWorker`, `WorkflowWorker`, `InlineActivityWorker`, `BridgeWork"
- L30 [init()]: "- **Workflow:** `workflow_completed_total`, `workflow_failed_total`, `workflow_canceled_total`, `workflow_rollover_total` (maps the reference rollover metric family), `wo"
- L39 [global]: "- Task queues (pollers, poller pools and scaling information, poller groups, loaded single-session queues, backlog, priority and fairness stats, configuration editor), sc"
- L51 [context]: "- **Data protection:** payload codecs for client-side encryption with key IDs in payload metadata for rotation, a codec endpoint whose CORS and authorization settings the"
- L58 [timer]: "Every service and SDK metric in the pinned source is mapped to its `chronos_` or `chronos_sdk_` name. Service names derive from the pinned metric definitions with Chronos"
- L69 [timer]: "| `chronos_acquire_shards_latency_seconds` | timer |"
- L73 [timer]: "| `chronos_activity_end_to_end_latency_seconds` | timer |"
- L82 [timer]: "| `chronos_activity_schedule_to_close_latency_seconds` | timer |"
- L83 [timer]: "| `chronos_activity_start_to_close_latency_seconds` | timer |"
- L98 [timer]: "| `chronos_archiver_archive_latency_seconds` | timer |"
- L99 [timer]: "| `chronos_archiver_archive_target_latency_seconds` | timer |"
- ... and 150 more matching lines (see GO_AUDIT grep log).
- Verdicts: statements enumerate Go design decisions; defects are numbered in GO_AUDIT.md (G-101+ this pass), fixes applied in Phase 5. Statements without a G-ID are idiomatic as written.

## docs/prd/35-appendix-j-sdk-parity.md (13 lines)

- L5 [channel]: "- **Workflows:** definition and registration with names, typed inputs and results, registration options including behavior; deterministic coroutines, channels, selectors,"
- L6 [context]: "- **Activities:** registration (functions and struct methods plus test-environment dynamic activities); options and the four timeouts including defaults; retry policy; he"
- L7 [pool]: "- **Client:** connection options (address, namespace, TLS, API key, headers, identity, payload converter, failure converter, interceptors, metrics, logger, heartbeat inte"
- L8 [channel]: "- **Worker:** options for concurrency, caches, pollers, affinity, release and build, default behavior, rate limits, tuners (capacity governors; cannot combine max-concurr"
- L10 [context]: "- **Data:** payload converters chain (composite order nil, byte slice, proto JSON, proto, JSON; transfer-type conversion), failure converter with encodable common attribu"
- L11 [context]: "- **Observability:** logger, metrics (T17) with the metrics and failure reasons in Appendix I.2, tracing interceptor and `interceptor/tracing` package, context propagatio"
- L12 [context]: "- **Extensions and bridge (T28, T33, T34):** one-call extension registration of interceptors, propagators, converters, codecs, definitions and hooks; framework-neutral ag"
- Verdicts: statements enumerate Go design decisions; defects are numbered in GO_AUDIT.md (G-101+ this pass), fixes applied in Phase 5. Statements without a G-ID are idiomatic as written.
