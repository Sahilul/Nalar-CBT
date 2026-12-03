-- Halaman Mode Fokus dihapus (2026-12-03); izinnya ikut dihapus supaya
-- tidak muncul lagi di matriks Hak Akses.

-- +goose Up
-- +goose StatementBegin
DELETE FROM permissions WHERE code = 'fokus.view';
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
INSERT INTO permissions (code, module, action, description)
VALUES ('fokus.view', 'fokus', 'view', 'Akses Mode Fokus')
ON CONFLICT (code) DO NOTHING;
-- +goose StatementEnd
