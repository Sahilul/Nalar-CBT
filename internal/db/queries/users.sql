-- name: ListUsers :many
SELECT u.id, u.username, u.email, u.name, u.role_id, u.is_active,
       u.last_login_at, u.created_at, u.updated_at,
       r.code AS role_code, r.name AS role_name
FROM users u
JOIN roles r ON r.id = u.role_id
WHERE (sqlc.narg('q')::text IS NULL OR u.username ILIKE '%' || sqlc.narg('q')::text || '%' OR u.name ILIKE '%' || sqlc.narg('q')::text || '%')
  AND (sqlc.narg('role_code')::text IS NULL OR r.code = sqlc.narg('role_code')::text)
ORDER BY u.username
LIMIT sqlc.arg('lim') OFFSET sqlc.arg('off');

-- name: CountUsers :one
SELECT count(*)::bigint
FROM users u
JOIN roles r ON r.id = u.role_id
WHERE (sqlc.narg('q')::text IS NULL OR u.username ILIKE '%' || sqlc.narg('q')::text || '%' OR u.name ILIKE '%' || sqlc.narg('q')::text || '%')
  AND (sqlc.narg('role_code')::text IS NULL OR r.code = sqlc.narg('role_code')::text);

-- name: UpdateUser :exec
UPDATE users
SET username = $2, email = $3, name = $4, role_id = $5, is_active = $6, updated_at = now()
WHERE id = $1;

-- name: DeleteUsers :exec
DELETE FROM users WHERE id = ANY($1::uuid[]);

-- name: SetUserActive :exec
UPDATE users SET is_active = $2, updated_at = now() WHERE id = $1;

-- name: CountActiveAdminsIn :one
-- Jumlah admin aktif di antara id yang diberikan.
SELECT count(*)::bigint
FROM users u
JOIN roles r ON r.id = u.role_id
WHERE r.code = 'admin' AND u.is_active AND u.id = ANY(sqlc.arg('ids')::uuid[]);

-- name: CountActiveAdminsExcept :one
-- Jumlah admin aktif selain id yang diberikan.
SELECT count(*)::bigint
FROM users u
JOIN roles r ON r.id = u.role_id
WHERE r.code = 'admin' AND u.is_active AND NOT (u.id = ANY(sqlc.arg('ids')::uuid[]));
