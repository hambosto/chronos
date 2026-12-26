## 6. Data Model

All timestamps are `timestamptz` (UTC). Run IDs and job IDs are UUIDv7 generated in Go. The SQL below is the required shape; add the indexes your query plans need and record them in `docs/DECISIONS.md`. The schema is human-authored and normative (recorded deviation from the database skill's no-schema-authorship rule): implementers must not improvise beyond it — a needed shape change amends this section and `DECISIONS.md` first, with benchmark evidence for hot-table tuning. No triggers, views, materialized views, stored procedures or row-level security anywhere in this schema (section 18.7). The DDL below is the normative PostgreSQL schema (the single supported backend, DECISIONS §21); there are no other-backend translations to keep in sync.

```sql
CREATE TABLE namespaces (
  id uuid PRIMARY KEY, name text UNIQUE NOT NULL,
  retention_seconds bigint NOT NULL DEFAULT 259200, description text,
  is_global boolean NOT NULL DEFAULT false, active_cluster text,
  archival jsonb, data jsonb, state text NOT NULL DEFAULT 'registered',  -- registered | deprecated | handover | soft_deleted | deleted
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
  started_by_principal jsonb, last_worker_principal jsonb, closed_by_principal jsonb,   -- N08: {type, name, authentication_context?}; authentication_context is opaque bytes and never sensitive
  next_event_id bigint NOT NULL,  -- next history event ID
  db_version bigint NOT NULL,     -- optimistic concurrency token, +1 per transaction
  execution_timeout_s int, run_timeout_s int, task_timeout_s int NOT NULL DEFAULT 10,
  start_delay_s int, retry_policy jsonb, attempt int NOT NULL DEFAULT 1,
  parent jsonb,                   -- {namespace, workflow_id, run_id, initiated_event_id}
  first_run_id uuid NOT NULL, rolled_from_run_id uuid, reset_from_run_id uuid,
  -- original_execution_run_id is NOT a column (§92): it is carried in ExecutionStarted attributes only, copied from the predecessor run at every start/rollover/retry.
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
  principal jsonb,                -- N08: authenticated principal that caused the event (type, name, optional opaque authentication_context)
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
CREATE TABLE task_queue_pollers (
  namespace_id uuid NOT NULL, queue text NOT NULL,
  kind text NOT NULL CHECK (kind IN ('workflow', 'activity', 'bridge')),
  identity text NOT NULL,
  last_poll_at timestamptz NOT NULL, last_access_at timestamptz NOT NULL,
  PRIMARY KEY (namespace_id, queue, kind, identity)
); -- Q02 describe core (M2.3): poll liveness stamped from the
   -- Transact DB timestamp; pollers older than 5 minutes are
   -- expired at read time (DECISIONS §65). No foreign keys (§6).

CREATE TABLE queue_events (
  id bigserial PRIMARY KEY, namespace_id uuid NOT NULL, queue text NOT NULL,
  kind text NOT NULL CHECK (kind IN ('workflow', 'activity', 'bridge')),
  event text NOT NULL CHECK (event IN ('add', 'dispatch', 'delete')),
  at timestamptz NOT NULL DEFAULT now()
) WITH (fillfactor = 80, autovacuum_vacuum_scale_factor = 0.05, autovacuum_analyze_scale_factor = 0.02);
CREATE INDEX queue_events_window ON queue_events (namespace_id, queue, kind, at);
-- Q02 30-second rate fold: start/claim/reschedule record
-- add/dispatch events inside their state-change transactions.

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
  annotations jsonb, indexed_attributes jsonb, principal jsonb,   -- principal stores only type and name for filtering; never authentication_context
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
  id uuid PRIMARY KEY, name text NOT NULL UNIQUE, key_hash text NOT NULL UNIQUE, prefix text NOT NULL,
  role text NOT NULL,             -- admin | operator | writer | reader | worker
  namespaces text[] NOT NULL DEFAULT '{}',   -- empty = all
  expires_at timestamptz,
  created_at timestamptz NOT NULL DEFAULT now(), revoked_at timestamptz
);
```

Also required (shape left to you, documented in `DECISIONS.md`): `releases` and `builds` (Q05; build has metadata, compute config, drainage status and last checked time), `fairness_vtime` (Q08), `concurrency_groups` with counters (X02), `jobs` and `job_attempts` (X01), `approvals` (X04; decision, decider principal, comment, decided_at), `declarative_definitions` (X03), `webhook_triggers` and `webhook_deliveries` (X05), `bridge_endpoints` (T13/T32; target namespace and task queue or URL, Markdown description, access policy with default deny, serialization context settings), `bridge_calls` (T13/T14; Direct bridge call ID space, callback list with state and attempts, links, operation token, principal fields), `worker_heartbeats` (Q10; registry entry with worker settings Q14, session options for multi-session workers, expiry timestamp default 5 minutes after last heartbeat, durable group state and pending activity binding-change operations with ack token/version, activity lease/version state for automatic rescheduling), `namespace_restores` or equivalent restore record (N09; restore ID, state, host cluster, start/close time, job run ID, total/processed counts, ETA, failure reason; one active restore per namespace), `workflow_task_completion_buffers` or equivalent bounded per-workflow-task intermediate-page buffer (Q16; page number, bytes, task token/attempt/version, process and namespace accounting), `session_bindings` (Q15; workflow to worker queue/exclusive flag, optional if kept in `executions.session_binding` and mutable state), `clusters`, `cluster_versions`, `replication_tasks`, `replication_conflicts` and `version_histories` (T11), `archival_tasks` (N05), `archival_records` (N05 index for listing archived executions), `dynamic_config` (D01), `rate_limit_state` (L01), `quotas` and `usage_counters` (X14), `batch_jobs` and `batch_job_items` (V03), `alert_rules` and `alert_events` (X10), `schedule_backfills` (S04), `offload_refs` (D02 garbage collection extension), `sessions` (A14, if not kept in mutable state).

Trade-off to document: pending activities, timers and children live in the `mutable_state` JSONB column for simplicity. Benchmark the cost of rewriting it on every transaction and say what you would normalize first.

Pending activities in `mutable_state` carry `pause_info` (source `manual` or `rule`, identity, reason, request_id, paused_at, and rule_id when source is `rule`), the reset/option-update snapshot and current effective options; this is what the workflow describe response renders as `PauseInfo` and what the pending-activity filter tests with `PauseInfo IS NOT NULL`. `PauseInfo` is never a namespace catalog attribute and has no row in `catalog`. `bridge_calls` and `executions(kind='bridge_call')` store callback records (`kind` = `bridge` or `bridgeHandler`, `state`, attempts, next attempt time, source context and its size, target URL or task queue/service/operation, completion-notification links), links, principal fields and serialization context metadata; Direct Activity records store callbacks in their enabled kinds, links, conflict-attach request IDs and serialization context in `mutable_state`. Callback rows of kind `bridgeHandler` are delivered as bridge tasks to the same namespace and are never sent to an external callback URL. Event group markers travel in `history_events.event_group_markers` and in the corresponding workflow task completion command; mutable state keeps the ambient group scope only while a workflow task runs. Principal JSON stores the authenticated type and name at write time plus optional opaque `authentication_context` from the authorizer; the catalog stores only type/name fields for filtering and never stores or exposes `authentication_context`. The catalog stores `parent_run_id` and `root_run_id` for the system attributes `ParentRunId` and `RootRunId`, `batch_namespace` for `BatchNamespace`, and `external_payload_count`/`external_payload_size_bytes` for `ExternalPayloadCount`/`ExternalPayloadSizeBytes`; the external-payload counters are updated in the same transaction as offload reference changes and cover payloads stored or retrieved for the execution, remaining 0 when none are externalized. `releases` and `builds` store current/ramping routing, owner identity, drainage status/last checked time, metadata, scaling groups and provider-specific compute configuration. `offload_refs` stores the claim-check references and driver names used by the Chronos offload garbage collector.

**Schema conventions (section 18):**Namespace retention default is 72h (`retention_seconds` DEFAULT 259200; DECISIONS §64): minimum 1h for local namespaces and 24h for global namespaces; a registration value of 0 selects the default (Appendix A is authoritative).  enum-like `text` columns (`state`, `status`, `kind`, behavior) carry `CHECK` constraints listing exactly the values in the comments above. There are deliberately no foreign keys: retention/archival delete order across history, catalog and task rows would make cascades unsafe, so integrity is enforced by the transaction functions (DECISIONS §12). Hot tables (`executions`, `queue_tasks`, `timer_tasks`, `catalog`, `history_events`) get an explicit `fillfactor` below the default and tuned autovacuum settings, recorded in `docs/DECISIONS.md` with benchmark evidence (section 16) — never guessed. All lease, timer and retry-delay comparisons (`visible_at`, `expires_at`, `fire_at`) use database time (`now()`/`clock_timestamp()` inside SQL), never application wall-clock, so a skewed server clock cannot expire or extend a lease. the backend wakeup is issued inside the state-change transaction where transactional notification exists (PostgreSQL `pg_notify`; bounded polling fallback on other backends — wakeups affect latency only, never correctness, section 7.1/§18.7). The `mutable_state` JSONB rewrite cost is measured by the section 16 benchmarks; the first normalization candidate if it dominates is pending activities.

---

