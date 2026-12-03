-- name: ListSettings :many
SELECT key, value, updated_at FROM settings ORDER BY key;

-- name: GetSetting :one
SELECT key, value FROM settings WHERE key = $1;

-- name: UpsertSetting :exec
INSERT INTO settings (key, value, updated_by, updated_at)
VALUES ($1, $2, $3, now())
ON CONFLICT (key) DO UPDATE
SET value = EXCLUDED.value, updated_by = EXCLUDED.updated_by, updated_at = now();

-- name: ListShortcuts :many
SELECT id, role_code, label, href, icon, position
FROM shortcuts
WHERE ($1::text = '' OR role_code = $1)
ORDER BY role_code, position, label;

-- name: CreateShortcut :one
INSERT INTO shortcuts (role_code, label, href, icon, position)
VALUES ($1, $2, $3, $4, $5)
RETURNING id;

-- name: DeleteShortcut :exec
DELETE FROM shortcuts WHERE id = $1;

-- name: SetupNeeded :one
-- Setup awal hanya terbuka bila belum ada pengguna dan tanda setup.done
-- belum pernah ditulis.
SELECT (NOT EXISTS (SELECT 1 FROM users)
   AND NOT EXISTS (SELECT 1 FROM settings WHERE key = 'setup.done'))::boolean AS needed;

-- name: MarkSetupDone :exec
INSERT INTO settings (key, value, updated_at)
VALUES ('setup.done', 'true', now())
ON CONFLICT (key) DO NOTHING;
