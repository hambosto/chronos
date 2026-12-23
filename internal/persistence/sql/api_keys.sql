-- name: InsertAPIKey :exec
INSERT INTO api_keys (id, name, key_hash, prefix, role, namespaces, expires_at, created_at, revoked_at)
VALUES (sqlc.arg(id), sqlc.arg(name), sqlc.arg(key_hash), sqlc.arg(prefix),
        sqlc.arg(role), sqlc.arg(namespaces), sqlc.arg(expires_at), sqlc.arg(created_at), sqlc.arg(revoked_at));

-- name: GetAPIKeyByHash :one
SELECT * FROM api_keys WHERE key_hash = sqlc.arg(key_hash);

-- name: GetAPIKeyByName :one
SELECT * FROM api_keys WHERE name = sqlc.arg(name);

-- name: ListAPIKeys :many
SELECT * FROM api_keys ORDER BY created_at DESC LIMIT sqlc.arg(limit_count);

-- name: RevokeAPIKey :execrows
UPDATE api_keys SET revoked_at = sqlc.arg(revoked_at) WHERE id = sqlc.arg(id);
