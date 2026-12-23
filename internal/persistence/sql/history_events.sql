-- name: AppendHistoryEvent :exec
INSERT INTO history_events (
  namespace_id, workflow_id, run_id, event_id, event_time, event_type,
  version, data, event_group_markers, principal
) VALUES (
  sqlc.arg(namespace_id), sqlc.arg(workflow_id), sqlc.arg(run_id),
  sqlc.arg(event_id), sqlc.arg(event_time), sqlc.arg(event_type),
  sqlc.arg(version), sqlc.arg(data), sqlc.arg(event_group_markers), sqlc.arg(principal)
);

-- name: ListHistoryEvents :many
SELECT * FROM history_events
WHERE namespace_id = sqlc.arg(namespace_id)
  AND workflow_id = sqlc.arg(workflow_id)
  AND run_id = sqlc.arg(run_id)
  AND event_id >= sqlc.arg(from_event_id)
ORDER BY event_id
LIMIT sqlc.arg(limit_count);
