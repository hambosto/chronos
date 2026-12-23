-- M2.3 task-queue describe core (Q02, section 7.15): poller
-- liveness rows stamped by polls (DB now(), section 18.6) and the
-- queue add/dispatch event fold backing 30-second rates. Pollers
-- expire 5 minutes after last_poll_at; describe judges expiry
-- against now() at read time, so this sweep job is latency only.

CREATE TABLE task_queue_pollers (
  namespace_id uuid NOT NULL, queue text NOT NULL,
  kind text NOT NULL CHECK (kind IN ('workflow', 'activity', 'bridge')),
  identity text NOT NULL,
  last_poll_at timestamptz NOT NULL, last_access_at timestamptz NOT NULL,
  PRIMARY KEY (namespace_id, queue, kind, identity)
);

CREATE TABLE queue_events (
  id bigserial PRIMARY KEY, namespace_id uuid NOT NULL, queue text NOT NULL,
  kind text NOT NULL CHECK (kind IN ('workflow', 'activity', 'bridge')),
  event text NOT NULL CHECK (event IN ('add', 'dispatch', 'delete')),
  at timestamptz NOT NULL DEFAULT now()
) WITH (fillfactor = 80, autovacuum_vacuum_scale_factor = 0.05, autovacuum_analyze_scale_factor = 0.02);
CREATE INDEX queue_events_window ON queue_events (namespace_id, queue, kind, at);
