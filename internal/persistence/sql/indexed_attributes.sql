-- name: ListIndexedAttributeDefs :many
SELECT namespace_id, name, type FROM indexed_attribute_defs
WHERE namespace_id = sqlc.arg(namespace_id)
ORDER BY name;

-- name: GetIndexedAttributeDef :one
SELECT namespace_id, name, type FROM indexed_attribute_defs
WHERE namespace_id = sqlc.arg(namespace_id) AND name = sqlc.arg(name);
