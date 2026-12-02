-- +goose Up
INSERT INTO permissions (code, module, action, description)
VALUES ('agama.create', 'agama', 'create', 'Tambah agama')
ON CONFLICT (code) DO NOTHING;

INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM roles r JOIN permissions p ON p.code = 'agama.create'
WHERE r.code = 'admin'
ON CONFLICT DO NOTHING;

-- +goose Down
DELETE FROM role_permissions
WHERE permission_id IN (SELECT id FROM permissions WHERE code = 'agama.create');
DELETE FROM permissions WHERE code = 'agama.create';
