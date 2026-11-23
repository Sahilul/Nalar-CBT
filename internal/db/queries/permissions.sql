-- name: ListPermissionsWithRoles :many
SELECT p.id, p.code, p.module, p.action, p.description,
       COALESCE(array_agg(rp.role_id) FILTER (WHERE rp.role_id IS NOT NULL), '{}')::smallint[] AS role_ids
FROM permissions p
LEFT JOIN role_permissions rp ON rp.permission_id = p.id
GROUP BY p.id, p.code, p.module, p.action, p.description
ORDER BY p.module, p.action;

-- name: DeleteRolePermissions :exec
DELETE FROM role_permissions WHERE role_id = $1;

-- name: InsertRolePermission :exec
INSERT INTO role_permissions (role_id, permission_id)
VALUES ($1, $2)
ON CONFLICT DO NOTHING;
