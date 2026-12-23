-- Authored for PostgreSQL only. sqlc compiles this tree into query/
-- (pgx $ placeholders); what sqlc cannot express (pool wiring,
-- LISTEN/advisory locking) lives in the thin pool/ adapter package,
-- never as hand-written SQL in Go.

-- name: ClaimWorkflowTask :many
SELECT id, namespace_id, workflow_id, run_id, attempt, version
FROM queue_tasks
WHERE namespace_id = sqlc.arg(namespace_id)
  AND queue = sqlc.arg(queue)
  AND kind = 'workflow'
  AND visible_at <= sqlc.arg(now)
ORDER BY priority DESC, vtime, visible_at, id
LIMIT sqlc.arg(limit_count);
