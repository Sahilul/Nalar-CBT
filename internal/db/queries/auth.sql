-- name: GetRoleByCode :one
SELECT id, code, name, description, is_system, created_at, updated_at
FROM roles
WHERE code = $1;

-- name: ListRoles :many
SELECT id, code, name, description, is_system, created_at, updated_at
FROM roles
ORDER BY id;

-- name: CreateUser :one
INSERT INTO users (username, email, name, password_hash, role_id, is_active)
VALUES ($1, $2, $3, $4, $5, $6)
RETURNING *;

-- name: GetUserByUsername :one
SELECT u.*, r.code AS role_code, r.name AS role_name
FROM users u
JOIN roles r ON r.id = u.role_id
WHERE u.username = $1;

-- name: GetUserByID :one
SELECT u.*, r.code AS role_code, r.name AS role_name
FROM users u
JOIN roles r ON r.id = u.role_id
WHERE u.id = $1;

-- name: UpdateUserPassword :exec
UPDATE users
SET password_hash = $2, updated_at = now()
WHERE id = $1;

-- name: TouchUserLogin :exec
UPDATE users
SET last_login_at = now(), updated_at = now()
WHERE id = $1;

-- name: ListPermissionsByRole :many
SELECT p.code
FROM permissions p
JOIN role_permissions rp ON rp.permission_id = p.id
WHERE rp.role_id = $1
ORDER BY p.code;

-- name: ListPermissions :many
SELECT id, code, module, action, description, created_at
FROM permissions
ORDER BY module, action;

-- name: InsertAuditLog :exec
INSERT INTO audit_logs (user_id, username, action, entity, entity_id, detail, ip, user_agent)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8);
