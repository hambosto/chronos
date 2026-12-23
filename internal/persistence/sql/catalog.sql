-- name: InsertCatalog :exec
INSERT INTO catalog (
  namespace_id, workflow_id, run_id, kind, workflow_type, activity_id, activity_type,
  status, task_queue, paused, execution_time, start_time, close_time,
  history_length, history_size_bytes, state_transition_count,
  parent_workflow_id, parent_run_id, root_workflow_id, root_run_id,
  annotations, indexed_attributes, principal, release_name, build,
  used_builds, versioning_behavior, batch_namespace, batch_user,
  external_payload_count, external_payload_size_bytes
) VALUES (
  sqlc.arg(namespace_id), sqlc.arg(workflow_id), sqlc.arg(run_id), sqlc.arg(kind),
  sqlc.arg(workflow_type), sqlc.arg(activity_id), sqlc.arg(activity_type),
  sqlc.arg(status), sqlc.arg(task_queue), sqlc.arg(paused), sqlc.arg(execution_time),
  sqlc.arg(start_time), sqlc.arg(close_time), sqlc.arg(history_length),
  sqlc.arg(history_size_bytes), sqlc.arg(state_transition_count),
  sqlc.arg(parent_workflow_id), sqlc.arg(parent_run_id), sqlc.arg(root_workflow_id),
  sqlc.arg(root_run_id), sqlc.arg(annotations), sqlc.arg(indexed_attributes),
  sqlc.arg(principal), sqlc.arg(release_name), sqlc.arg(build), sqlc.arg(used_builds),
  sqlc.arg(versioning_behavior), sqlc.arg(batch_namespace), sqlc.arg(batch_user),
  sqlc.arg(external_payload_count), sqlc.arg(external_payload_size_bytes)
);

-- name: UpdateCatalog :execrows
UPDATE catalog SET
  status = sqlc.arg(status), paused = sqlc.arg(paused), close_time = sqlc.arg(close_time),
  history_length = sqlc.arg(history_length), history_size_bytes = sqlc.arg(history_size_bytes),
  state_transition_count = sqlc.arg(state_transition_count),
  annotations = sqlc.arg(annotations), indexed_attributes = sqlc.arg(indexed_attributes),
  principal = sqlc.arg(principal)
WHERE namespace_id = sqlc.arg(namespace_id) AND run_id = sqlc.arg(run_id);

-- name: GetCatalog :one
SELECT * FROM catalog
WHERE namespace_id = sqlc.arg(namespace_id) AND run_id = sqlc.arg(run_id);

-- name: LockCatalog :one
SELECT * FROM catalog
WHERE namespace_id = sqlc.arg(namespace_id) AND run_id = sqlc.arg(run_id)
FOR UPDATE;
