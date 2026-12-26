-- Chronos core schema (PRD section 6, M1.1). Normative PostgreSQL 17
-- DDL: exact columns, CHECK constraints on enum-like text columns, and
-- the required indexes. No triggers, views, materialized views, stored
-- procedures or row-level security (section 18.7); deliberately no
-- foreign keys (retention/archival delete order, section 6).
-- The authentication context value is never indexed: it lives only
-- inside JSONB payloads
-- (principal columns) and catalog.principal stores type/name only.
--
-- Hot tables carry fillfactor 80 + tuned autovacuum (section 6):
-- executions, queue_tasks, timer_tasks, catalog, history_events.
-- Benchmark evidence lands with section 16 (M12.2); these are the
-- starting values recorded in DECISIONS section 59.

CREATE TABLE namespaces (
  id uuid PRIMARY KEY, name text UNIQUE NOT NULL,
  retention_seconds bigint NOT NULL DEFAULT 259200, description text,
  is_global boolean NOT NULL DEFAULT false, active_cluster text,
  archival jsonb, data jsonb, state text NOT NULL DEFAULT 'registered'
    CHECK (state IN ('registered', 'deprecated', 'handover', 'soft_deleted', 'deleted')),
  restore_record jsonb,
  capability_overrides jsonb,
  custom_indexed_attribute_aliases jsonb,
  created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE current_executions (
  namespace_id uuid NOT NULL, workflow_id text NOT NULL,
  run_id uuid NOT NULL,
  state text NOT NULL CHECK (state IN ('running', 'closed')),
  status text NOT NULL CHECK (status IN ('running', 'paused', 'completed', 'failed', 'canceled', 'terminated', 'rolled_over', 'timed_out')),
  PRIMARY KEY (namespace_id, workflow_id)
);

CREATE TABLE executions (
  namespace_id uuid NOT NULL, workflow_id text NOT NULL, run_id uuid NOT NULL,
  kind text NOT NULL DEFAULT 'workflow'
    CHECK (kind IN ('workflow', 'activity', 'bridge_call')),
  workflow_type text NOT NULL, task_queue text NOT NULL,
  state text NOT NULL CHECK (state IN ('running', 'closed')),
  status text NOT NULL CHECK (status IN ('running', 'paused', 'completed', 'failed', 'canceled', 'terminated', 'rolled_over', 'timed_out')),
  paused boolean NOT NULL DEFAULT false, pause_info jsonb,
  started_by_principal jsonb, last_worker_principal jsonb, closed_by_principal jsonb,
  next_event_id bigint NOT NULL,
  db_version bigint NOT NULL,
  execution_timeout_s int, run_timeout_s int, task_timeout_s int NOT NULL DEFAULT 10,
  start_delay_s int, retry_policy jsonb, attempt int NOT NULL DEFAULT 1,
  parent jsonb,
  first_run_id uuid NOT NULL, rolled_from_run_id uuid, reset_from_run_id uuid,
  annotations jsonb, indexed_attributes jsonb, user_metadata jsonb,
  release_name text, behavior text CHECK (behavior IN ('pinned', 'following', 'unspecified')), pinned_build text,
  build_override jsonb,
  activity_id text, activity_type text,
  affinity_queue text, affinity_worker text,
  session_binding jsonb,
  speculative_workflow_task jsonb,
  priority_key smallint NOT NULL DEFAULT 3 CHECK (priority_key BETWEEN 1 AND 5),
  virtual_time jsonb,
  mutable_state jsonb NOT NULL,
  history_length bigint NOT NULL, history_bytes bigint NOT NULL,
  version bigint NOT NULL DEFAULT 0,
  start_time timestamptz NOT NULL, close_time timestamptz,
  PRIMARY KEY (namespace_id, workflow_id, run_id)
) WITH (fillfactor = 80, autovacuum_vacuum_scale_factor = 0.05, autovacuum_analyze_scale_factor = 0.02);

CREATE TABLE history_events (
  namespace_id uuid NOT NULL, workflow_id text NOT NULL, run_id uuid NOT NULL,
  event_id bigint NOT NULL, event_time timestamptz NOT NULL,
  event_type text NOT NULL, version bigint NOT NULL DEFAULT 0, data jsonb NOT NULL,
  event_group_markers jsonb,
  principal jsonb,
  PRIMARY KEY (namespace_id, workflow_id, run_id, event_id)
) WITH (fillfactor = 80, autovacuum_vacuum_scale_factor = 0.05, autovacuum_analyze_scale_factor = 0.02);

CREATE TABLE queue_tasks (
  id bigserial PRIMARY KEY, namespace_id uuid NOT NULL, queue text NOT NULL,
  kind text NOT NULL CHECK (kind IN ('workflow', 'activity', 'bridge')),
  workflow_id text NOT NULL, run_id uuid NOT NULL, scheduled_event_id bigint NOT NULL,
  attempt int NOT NULL DEFAULT 1,
  priority smallint NOT NULL DEFAULT 3,
  fairness_key text, fairness_weight real NOT NULL DEFAULT 1, vtime double precision NOT NULL DEFAULT 0,
  concurrency_key text, build text,
  visible_at timestamptz NOT NULL DEFAULT now(),
  expires_at timestamptz, created_at timestamptz NOT NULL DEFAULT now()
) WITH (fillfactor = 80, autovacuum_vacuum_scale_factor = 0.05, autovacuum_analyze_scale_factor = 0.02);
CREATE INDEX queue_tasks_claim ON queue_tasks (namespace_id, queue, kind, priority DESC, vtime, visible_at, id);

CREATE TABLE timer_tasks (
  id bigserial PRIMARY KEY, namespace_id uuid NOT NULL, workflow_id text NOT NULL, run_id uuid NOT NULL,
  kind text NOT NULL, fire_at timestamptz NOT NULL, event_id bigint, attempt int, version bigint NOT NULL DEFAULT 0, payload jsonb
) WITH (fillfactor = 80, autovacuum_vacuum_scale_factor = 0.05, autovacuum_analyze_scale_factor = 0.02);
CREATE INDEX timer_tasks_due ON timer_tasks (fire_at, id);

CREATE TABLE outbox_tasks (
  id bigserial PRIMARY KEY, namespace_id uuid NOT NULL, kind text NOT NULL,
  source_workflow_id text, source_run_id uuid, payload jsonb NOT NULL,
  attempts int NOT NULL DEFAULT 0, visible_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE catalog (
  namespace_id uuid NOT NULL, workflow_id text NOT NULL, run_id uuid NOT NULL,
  kind text NOT NULL CHECK (kind IN ('workflow', 'activity', 'bridge_call')),
  workflow_type text NOT NULL, activity_id text, activity_type text,
  status text NOT NULL CHECK (status IN ('running', 'paused', 'completed', 'failed', 'canceled', 'terminated', 'rolled_over', 'timed_out')),
  task_queue text NOT NULL, paused boolean NOT NULL DEFAULT false,
  execution_time timestamptz,
  start_time timestamptz NOT NULL, close_time timestamptz,
  history_length bigint, history_size_bytes bigint, state_transition_count bigint,
  parent_workflow_id text, parent_run_id text, root_workflow_id text, root_run_id text,
  annotations jsonb, indexed_attributes jsonb, principal jsonb,
  release_name text, build text, used_builds text[], versioning_behavior text,
  batch_namespace text, batch_user text,
  external_payload_count int NOT NULL DEFAULT 0, external_payload_size_bytes bigint NOT NULL DEFAULT 0,
  PRIMARY KEY (namespace_id, run_id)
) WITH (fillfactor = 80, autovacuum_vacuum_scale_factor = 0.05, autovacuum_analyze_scale_factor = 0.02);
CREATE INDEX catalog_start ON catalog (namespace_id, start_time DESC);
CREATE INDEX catalog_attrs ON catalog USING gin (indexed_attributes);
CREATE INDEX catalog_kind_status ON catalog (namespace_id, kind, status);
CREATE INDEX catalog_execution_id ON catalog (namespace_id, kind, workflow_id, start_time DESC);

CREATE TABLE indexed_attribute_defs (
  namespace_id uuid NOT NULL, name text NOT NULL, type text NOT NULL
    CHECK (type IN ('Bool', 'Datetime', 'Double', 'Int', 'Keyword', 'KeywordList', 'Text')),
  PRIMARY KEY (namespace_id, name)
);

CREATE TABLE api_keys (
  id uuid PRIMARY KEY, name text NOT NULL, key_hash text NOT NULL, prefix text NOT NULL,
  role text NOT NULL CHECK (role IN ('admin', 'operator', 'writer', 'reader', 'worker')),
  namespaces text[] NOT NULL DEFAULT '{}',
  expires_at timestamptz,
  created_at timestamptz NOT NULL DEFAULT now(), revoked_at timestamptz
);
