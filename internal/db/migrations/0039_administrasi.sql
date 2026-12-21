-- Izin menu Pelaksanaan > Administrasi (berita acara dan daftar hadir).
-- Menu Kartu ujian memakai kartu.view dan kartu.print yang sudah ada sejak 0003.

-- +goose Up
INSERT INTO permissions (code, module, action, description)
VALUES ('administrasi.view', 'administrasi', 'view', 'Lihat dan cetak berita acara serta daftar hadir')
ON CONFLICT (code) DO NOTHING;

INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM roles r JOIN permissions p ON p.code = 'administrasi.view'
WHERE r.code IN ('admin', 'operator')
ON CONFLICT DO NOTHING;

-- +goose Down
DELETE FROM role_permissions
WHERE permission_id IN (SELECT id FROM permissions WHERE code = 'administrasi.view');
DELETE FROM permissions WHERE code = 'administrasi.view';
