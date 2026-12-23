-- name: RecordPoller :exec
INSERT INTO task_queue_pollers (namespace_id, queue, kind, identity, last_poll_at, last_access_at)
VALUES (sqlc.arg(namespace_id), sqlc.arg(queue), sqlc.arg(kind), sqlc.arg(identity), sqlc.arg(now), sqlc.arg(now))
ON CONFLICT (namespace_id, queue, kind, identity) DO UPDATE
  SET last_poll_at = EXCLUDED.last_poll_at,
      last_access_at = EXCLUDED.last_access_at;

-- name: ListPollers :many
SELECT identity, last_poll_at, last_access_at FROM task_queue_pollers
WHERE namespace_id = sqlc.arg(namespace_id)
  AND queue = sqlc.arg(queue)
  AND kind = sqlc.arg(kind)
  AND last_poll_at > sqlc.arg(now)::timestamptz - interval '5 minutes'
ORDER BY identity;

-- name: BacklogStats :one
SELECT count(*)::bigint AS backlog_count
FROM queue_tasks
WHERE namespace_id = sqlc.arg(namespace_id)
  AND queue = sqlc.arg(queue)
  AND kind = sqlc.arg(kind);

-- name: OldestVisibleAtNs :one
SELECT COALESCE((extract(epoch from min(visible_at)) * 1000000000)::bigint, 0) AS oldest_ns
FROM queue_tasks
WHERE namespace_id = sqlc.arg(namespace_id)
  AND queue = sqlc.arg(queue)
  AND kind = sqlc.arg(kind);

-- name: RecordQueueEvent :exec
INSERT INTO queue_events (namespace_id, queue, kind, event, at)
VALUES (sqlc.arg(namespace_id), sqlc.arg(queue), sqlc.arg(kind), sqlc.arg(event), sqlc.arg(now));

-- name: QueueRateWindow :many
SELECT event, count(*)::bigint AS n FROM queue_events
WHERE namespace_id = sqlc.arg(namespace_id)
  AND queue = sqlc.arg(queue)
  AND kind = sqlc.arg(kind)
  AND at > sqlc.arg(now)::timestamptz - interval '30 seconds'
GROUP BY event;
