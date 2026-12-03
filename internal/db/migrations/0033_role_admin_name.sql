-- Nama peran "Head Master" diganti "Admin". Kode peran tetap "admin", jadi
-- izin dan akun yang ada tidak berubah.

-- +goose Up
UPDATE roles SET name = 'Admin', updated_at = now() WHERE code = 'admin' AND name = 'Head Master';

-- +goose Down
UPDATE roles SET name = 'Head Master', updated_at = now() WHERE code = 'admin' AND name = 'Admin';
