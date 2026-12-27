-- name: InsertExecution :exec
INSERT INTO executions (
  namespace_id, workflow_id, run_id, kind, workflow_type, task_queue,
  state, status, paused, pause_info, next_event_id, db_version,
  execution_timeout_s, run_timeout_s, task_timeout_s, start_delay_s,
  retry_policy, attempt, parent, first_run_id, rolled_from_run_id,
  reset_from_run_id, annotations, indexed_attributes, user_metadata,
  release_name, behavior, pinned_build, build_override,
  activity_id, activity_type, affinity_queue, affinity_worker,
  session_binding, speculative_workflow_task, priority_key, virtual_time,
  mutable_state, history_length, history_bytes, version, start_time, close_time,
  execution_expiration
) VALUES (
  sqlc.arg(namespace_id), sqlc.arg(workflow_id), sqlc.arg(run_id), sqlc.arg(kind),
  sqlc.arg(workflow_type), sqlc.arg(task_queue), sqlc.arg(state), sqlc.arg(status),
  sqlc.arg(paused), sqlc.arg(pause_info), sqlc.arg(next_event_id), sqlc.arg(db_version),
  sqlc.arg(execution_timeout_s), sqlc.arg(run_timeout_s), sqlc.arg(task_timeout_s),
  sqlc.arg(start_delay_s), sqlc.arg(retry_policy), sqlc.arg(attempt), sqlc.arg(parent),
  sqlc.arg(first_run_id), sqlc.arg(rolled_from_run_id), sqlc.arg(reset_from_run_id),
  sqlc.arg(annotations), sqlc.arg(indexed_attributes), sqlc.arg(user_metadata),
  sqlc.arg(release_name), sqlc.arg(behavior), sqlc.arg(pinned_build), sqlc.arg(build_override),
  sqlc.arg(activity_id), sqlc.arg(activity_type), sqlc.arg(affinity_queue), sqlc.arg(affinity_worker),
  sqlc.arg(session_binding), sqlc.arg(speculative_workflow_task), sqlc.arg(priority_key),
  sqlc.arg(virtual_time), sqlc.arg(mutable_state), sqlc.arg(history_length),
  sqlc.arg(history_bytes), sqlc.arg(version), sqlc.arg(start_time), sqlc.arg(close_time),
  sqlc.arg(execution_expiration)
);

-- name: GetExecution :one
SELECT * FROM executions
WHERE namespace_id = sqlc.arg(namespace_id)
  AND workflow_id = sqlc.arg(workflow_id)
  AND run_id = sqlc.arg(run_id);

-- name: GetCurrentExecution :one
SELECT * FROM current_executions
WHERE namespace_id = sqlc.arg(namespace_id)
  AND workflow_id = sqlc.arg(workflow_id);

-- name: LockCurrentExecution :one
SELECT * FROM current_executions
WHERE namespace_id = sqlc.arg(namespace_id)
  AND workflow_id = sqlc.arg(workflow_id)
FOR UPDATE;

-- name: ClaimCurrentExecution :exec
INSERT INTO current_executions (namespace_id, workflow_id, run_id, state, status)
VALUES (sqlc.arg(namespace_id), sqlc.arg(workflow_id), sqlc.arg(run_id), sqlc.arg(state), sqlc.arg(status))
ON CONFLICT (namespace_id, workflow_id) DO NOTHING;

-- name: LockExecution :one
SELECT * FROM executions
WHERE namespace_id = sqlc.arg(namespace_id)
  AND workflow_id = sqlc.arg(workflow_id)
  AND run_id = sqlc.arg(run_id)
FOR UPDATE;

-- name: GetExecutionByRequestID :one
SELECT * FROM executions
WHERE namespace_id = sqlc.arg(namespace_id)
  AND workflow_id = sqlc.arg(workflow_id)
  AND mutable_state ->> 'request_id' = sqlc.arg(request_id)
ORDER BY start_time DESC
LIMIT 1;

-- name: InsertCurrentExecution :exec
INSERT INTO current_executions (namespace_id, workflow_id, run_id, state, status)
VALUES (sqlc.arg(namespace_id), sqlc.arg(workflow_id), sqlc.arg(run_id), sqlc.arg(state), sqlc.arg(status))
ON CONFLICT (namespace_id, workflow_id) DO UPDATE
  SET run_id = EXCLUDED.run_id, state = EXCLUDED.state, status = EXCLUDED.status;

-- name: UpdateCurrentExecution :execrows
UPDATE current_executions SET run_id = sqlc.arg(run_id), state = sqlc.arg(state), status = sqlc.arg(status)
WHERE namespace_id = sqlc.arg(namespace_id) AND workflow_id = sqlc.arg(workflow_id);

-- name: LockClosedExecutions :many
SELECT * FROM executions
WHERE namespace_id = sqlc.arg(namespace_id)
  AND workflow_id = sqlc.arg(workflow_id)
  AND state = 'closed'
ORDER BY start_time DESC
FOR UPDATE;

-- name: UpdateExecutionState :execrows
UPDATE executions SET
  state = sqlc.arg(state), status = sqlc.arg(status), paused = sqlc.arg(paused),
  pause_info = sqlc.arg(pause_info), next_event_id = sqlc.arg(next_event_id),
  db_version = sqlc.arg(db_version), attempt = sqlc.arg(attempt),
  annotations = sqlc.arg(annotations), indexed_attributes = sqlc.arg(indexed_attributes),
  mutable_state = sqlc.arg(mutable_state), history_length = sqlc.arg(history_length),
  history_bytes = sqlc.arg(history_bytes), close_time = sqlc.arg(close_time),
  started_by_principal = sqlc.arg(started_by_principal),
  last_worker_principal = sqlc.arg(last_worker_principal),
  closed_by_principal = sqlc.arg(closed_by_principal)
WHERE namespace_id = sqlc.arg(namespace_id)
  AND workflow_id = sqlc.arg(workflow_id)
  AND run_id = sqlc.arg(run_id)
  AND db_version = sqlc.arg(expected_db_version);
