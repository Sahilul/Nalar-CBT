-- name: ListAuditLogs :many
SELECT id, user_id, username, action, entity, entity_id, detail, ip, user_agent, created_at
FROM audit_logs
WHERE (sqlc.narg('q')::text IS NULL OR username ILIKE '%' || sqlc.narg('q')::text || '%' OR action ILIKE '%' || sqlc.narg('q')::text || '%')
ORDER BY created_at DESC, id DESC
LIMIT $1 OFFSET $2;

-- name: CountAuditLogs :one
SELECT count(*) FROM audit_logs
WHERE (sqlc.narg('q')::text IS NULL OR username ILIKE '%' || sqlc.narg('q')::text || '%' OR action ILIKE '%' || sqlc.narg('q')::text || '%');
