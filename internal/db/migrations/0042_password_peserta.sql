-- Password peserta disimpan apa adanya supaya bisa dicetak di kartu ujian
-- tanpa dibuat ulang. Login tetap memakai password_hash. Kosong berarti
-- password lama yang hanya tersimpan sebagai hash.

-- +goose Up
ALTER TABLE students ADD COLUMN password text NOT NULL DEFAULT '';

-- Fitur buat password baru dihapus, izinnya tidak dipakai lagi.
DELETE FROM permissions WHERE code = 'peserta.regenerate';

-- +goose Down
INSERT INTO permissions (code, module, action, description)
VALUES ('peserta.regenerate', 'peserta', 'regenerate', 'Regenerate password peserta')
ON CONFLICT (code) DO NOTHING;
INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM roles r JOIN permissions p ON p.code = 'peserta.regenerate'
WHERE r.code = 'admin'
ON CONFLICT DO NOTHING;
ALTER TABLE students DROP COLUMN password;
