-- +goose Up
-- Tanda setup awal selesai disimpan di settings (sebelumnya hanya di memori
-- proses). Instalasi yang sudah punya pengguna dianggap sudah setup.
INSERT INTO settings (key, value, updated_at)
SELECT 'setup.done', 'true', now()
WHERE EXISTS (SELECT 1 FROM users)
ON CONFLICT (key) DO NOTHING;

-- +goose Down
DELETE FROM settings WHERE key = 'setup.done';
