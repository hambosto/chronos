-- name: InsertQueueTask :exec
INSERT INTO queue_tasks (
  namespace_id, queue, kind, workflow_id, run_id, scheduled_event_id,
  attempt, priority, fairness_key, fairness_weight, vtime,
  concurrency_key, build, visible_at, expires_at
) VALUES (
  sqlc.arg(namespace_id), sqlc.arg(queue), sqlc.arg(kind), sqlc.arg(workflow_id),
  sqlc.arg(run_id), sqlc.arg(scheduled_event_id), sqlc.arg(attempt),
  sqlc.arg(priority), sqlc.arg(fairness_key), sqlc.arg(fairness_weight),
  sqlc.arg(vtime), sqlc.arg(concurrency_key), sqlc.arg(build),
  sqlc.arg(visible_at), sqlc.arg(expires_at)
);

-- name: ClaimWorkflowTask :many
SELECT id, namespace_id, queue, kind, workflow_id, run_id, scheduled_event_id, attempt
FROM queue_tasks
WHERE namespace_id = sqlc.arg(namespace_id)
  AND queue = sqlc.arg(queue)
  AND kind = 'workflow'
  AND visible_at <= sqlc.arg(now)
  AND (expires_at IS NULL OR expires_at > sqlc.arg(now))
ORDER BY priority DESC, vtime, visible_at, id
FOR UPDATE SKIP LOCKED
LIMIT sqlc.arg(limit_count);

-- name: ClaimActivityTask :many
SELECT id, namespace_id, queue, kind, workflow_id, run_id, scheduled_event_id, attempt
FROM queue_tasks
WHERE namespace_id = sqlc.arg(namespace_id)
  AND queue = sqlc.arg(queue)
  AND kind = 'activity'
  AND visible_at <= sqlc.arg(now)
  AND (expires_at IS NULL OR expires_at > sqlc.arg(now))
ORDER BY priority DESC, vtime, visible_at, id
FOR UPDATE SKIP LOCKED
LIMIT sqlc.arg(limit_count);

-- name: LeaseQueueTask :execrows
UPDATE queue_tasks
SET visible_at = sqlc.arg(visible_at), attempt = sqlc.arg(attempt)
WHERE id = sqlc.arg(id);

-- name: DeleteActivityQueueTaskByScheduled :execrows
DELETE FROM queue_tasks
WHERE namespace_id = sqlc.arg(namespace_id)
  AND workflow_id = sqlc.arg(workflow_id)
  AND run_id = sqlc.arg(run_id)
  AND scheduled_event_id = sqlc.arg(scheduled_event_id)
  AND kind = 'activity';

-- name: DeleteQueueTask :execrows
DELETE FROM queue_tasks WHERE id = sqlc.arg(id);

-- name: DeleteQueueTaskByScheduled :execrows
DELETE FROM queue_tasks
WHERE namespace_id = sqlc.arg(namespace_id)
  AND workflow_id = sqlc.arg(workflow_id)
  AND run_id = sqlc.arg(run_id)
  AND scheduled_event_id = sqlc.arg(scheduled_event_id)
  AND kind = 'workflow';

-- name: DeleteQueueTasksForRun :execrows
DELETE FROM queue_tasks
WHERE namespace_id = sqlc.arg(namespace_id)
  AND workflow_id = sqlc.arg(workflow_id)
  AND run_id = sqlc.arg(run_id);

-- name: InsertTimerTask :exec
INSERT INTO timer_tasks (namespace_id, workflow_id, run_id, kind, fire_at, event_id, attempt, version, payload)
VALUES (sqlc.arg(namespace_id), sqlc.arg(workflow_id), sqlc.arg(run_id), sqlc.arg(kind),
        sqlc.arg(fire_at), sqlc.arg(event_id), sqlc.arg(attempt), sqlc.arg(version), sqlc.arg(payload));

-- name: InsertOutboxTask :exec
INSERT INTO outbox_tasks (namespace_id, kind, source_workflow_id, source_run_id, payload, attempts, visible_at)
VALUES (sqlc.arg(namespace_id), sqlc.arg(kind), sqlc.arg(source_workflow_id),
        sqlc.arg(source_run_id), sqlc.arg(payload), sqlc.arg(attempts), sqlc.arg(visible_at));

-- name: ClaimOutboxTask :one
SELECT id, namespace_id, kind, source_workflow_id, source_run_id, payload, attempts
FROM outbox_tasks
WHERE visible_at <= sqlc.arg(now)
ORDER BY visible_at, id
FOR UPDATE SKIP LOCKED
LIMIT 1;

-- name: DeleteOutboxTask :exec
DELETE FROM outbox_tasks WHERE id = sqlc.arg(id);

-- name: RescheduleOutboxTask :exec
UPDATE outbox_tasks
SET attempts = sqlc.arg(attempts), visible_at = sqlc.arg(visible_at)
WHERE id = sqlc.arg(id);

-- name: NextOutboxWaitNs :one
SELECT COALESCE(EXTRACT(EPOCH FROM (min(visible_at) - sqlc.arg(now))), 0) * 1000000000
FROM outbox_tasks;

-- name: DeleteTimerTasksForRun :execrows
DELETE FROM timer_tasks
WHERE namespace_id = sqlc.arg(namespace_id)
  AND workflow_id = sqlc.arg(workflow_id)
  AND run_id = sqlc.arg(run_id);

-- name: NotifyChronosTasks :exec
SELECT pg_notify('chronos_tasks', sqlc.arg(payload));

-- name: ListenChronosTasks :exec
LISTEN chronos_tasks;
