-- name: ClaimDueTimer :one
SELECT id, namespace_id, workflow_id, run_id, kind, fire_at, event_id, attempt, version, payload
FROM timer_tasks
WHERE (kind LIKE 'activity_%' OR kind = 'user_timer'
       OR kind = 'execution_timeout' OR kind = 'run_timeout')
  AND fire_at <= sqlc.arg(now)
ORDER BY fire_at, id
FOR UPDATE SKIP LOCKED
LIMIT 1;

-- name: NextTimerWaitMs :one
SELECT CAST(COALESCE(EXTRACT(EPOCH FROM (MIN(fire_at) - now())) * 1000, -1) AS bigint)
FROM timer_tasks
WHERE kind LIKE 'activity_%' OR kind = 'user_timer'
   OR kind = 'execution_timeout' OR kind = 'run_timeout';

-- name: DeleteTimerTask :execrows
DELETE FROM timer_tasks WHERE id = sqlc.arg(id);

-- name: DeleteTimerByScheduledKind :execrows
DELETE FROM timer_tasks
WHERE namespace_id = sqlc.arg(namespace_id)
  AND workflow_id = sqlc.arg(workflow_id)
  AND run_id = sqlc.arg(run_id)
  AND event_id = sqlc.arg(event_id)
  AND kind = sqlc.arg(kind);

-- name: DeleteActivityTimers :execrows
DELETE FROM timer_tasks
WHERE namespace_id = sqlc.arg(namespace_id)
  AND workflow_id = sqlc.arg(workflow_id)
  AND run_id = sqlc.arg(run_id)
  AND event_id = sqlc.arg(event_id)
  AND kind LIKE 'activity_%';

-- name: DeleteActivityTimerByKind :execrows
DELETE FROM timer_tasks
WHERE namespace_id = sqlc.arg(namespace_id)
  AND workflow_id = sqlc.arg(workflow_id)
  AND run_id = sqlc.arg(run_id)
  AND event_id = sqlc.arg(event_id)
  AND kind = sqlc.arg(kind);
