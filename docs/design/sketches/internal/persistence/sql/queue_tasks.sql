-- Authored ONCE for every SQL backend. sqlc compiles this tree per
-- engine into query/ (PostgreSQL pgx $ placeholders,
-- PostgreSQL pgx $ placeholders); dialect deltas that
-- sqlc cannot express (SKIP LOCKED syntax, BEGIN IMMEDIATE) live in
-- the thin pool/ adapter package, never as forked SQL trees.

-- name: ClaimWorkflowTask :many
SELECT id, namespace_id, workflow_id, run_id, attempt, version
FROM queue_tasks
WHERE namespace_id = sqlc.arg(namespace_id)
  AND queue = sqlc.arg(queue)
  AND kind = 'workflow'
  AND visible_at <= sqlc.arg(now)
ORDER BY priority DESC, vtime, visible_at, id
LIMIT sqlc.arg(limit_count);
