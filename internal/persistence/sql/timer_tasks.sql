-- name: ClaimDueTimer :one
SELECT id, namespace_id, workflow_id, run_id, kind, fire_at, event_id, attempt, version, payload
FROM timer_tasks
WHERE (kind LIKE 'activity_%' OR kind = 'user_timer'
       OR kind = 'execution_timeout' OR kind = 'run_timeout'
       OR kind = 'workflow_task_timeout')
  AND timer_tasks.fire_at <= sqlc.arg(now)
  -- When run and execution timeouts are both due (run defaults
  -- to execution), execution wins deterministically: parallel
  -- claimers must not race the timeout_type outcome (§7.2).
  AND NOT (timer_tasks.kind = 'run_timeout' AND EXISTS (
        SELECT 1 FROM timer_tasks e
        WHERE e.namespace_id = timer_tasks.namespace_id
          AND e.workflow_id = timer_tasks.workflow_id
          AND e.run_id = timer_tasks.run_id
          AND e.kind = 'execution_timeout'
          AND e.fire_at <= sqlc.arg(now)))
ORDER BY fire_at, id
FOR UPDATE SKIP LOCKED
LIMIT 1;

-- name: NextTimerWaitMs :one
SELECT CAST(COALESCE(EXTRACT(EPOCH FROM (MIN(fire_at) - now())) * 1000, -1) AS bigint)
FROM timer_tasks
WHERE kind LIKE 'activity_%' OR kind = 'user_timer'
   OR kind = 'execution_timeout' OR kind = 'run_timeout'
   OR kind = 'workflow_task_timeout';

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
