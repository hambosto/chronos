-- name: InsertNamespace :exec
INSERT INTO namespaces (
  id, name, retention_days, description, is_global, active_cluster,
  archival, state, restore_record, capability_overrides,
  custom_indexed_attribute_aliases, created_at
) VALUES (
  sqlc.arg(id), sqlc.arg(name), sqlc.arg(retention_days), sqlc.arg(description),
  sqlc.arg(is_global), sqlc.arg(active_cluster), sqlc.arg(archival),
  sqlc.arg(state), sqlc.arg(restore_record), sqlc.arg(capability_overrides),
  sqlc.arg(custom_indexed_attribute_aliases), sqlc.arg(created_at)
);

-- name: GetNamespaceByID :one
SELECT * FROM namespaces WHERE id = sqlc.arg(id);

-- name: GetNamespaceByName :one
SELECT * FROM namespaces WHERE name = sqlc.arg(name);

-- name: ListNamespaces :many
SELECT * FROM namespaces
WHERE (sqlc.narg(name_prefix) IS NULL OR name LIKE sqlc.narg(name_prefix) || '%')
ORDER BY name
LIMIT sqlc.arg(limit_count) OFFSET sqlc.arg(offset_count);

-- name: UpdateNamespace :execrows
UPDATE namespaces SET
  retention_days = sqlc.arg(retention_days),
  description = sqlc.arg(description),
  is_global = sqlc.arg(is_global),
  active_cluster = sqlc.arg(active_cluster),
  archival = sqlc.arg(archival),
  state = sqlc.arg(state),
  restore_record = sqlc.arg(restore_record),
  capability_overrides = sqlc.arg(capability_overrides),
  custom_indexed_attribute_aliases = sqlc.arg(custom_indexed_attribute_aliases)
WHERE id = sqlc.arg(id);

-- name: DeleteNamespace :execrows
DELETE FROM namespaces WHERE id = sqlc.arg(id);
