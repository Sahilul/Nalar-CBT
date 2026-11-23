-- +goose Up
-- Izin media library.
INSERT INTO permissions (code, module, action, description) VALUES
    ('media.view',   'media', 'view',   'Lihat media library'),
    ('media.upload', 'media', 'upload', 'Upload media'),
    ('media.update', 'media', 'update', 'Ubah folder/nama media'),
    ('media.delete', 'media', 'delete', 'Hapus media (tempat sampah)')
ON CONFLICT (code) DO UPDATE
SET module = EXCLUDED.module,
    action = EXCLUDED.action,
    description = EXCLUDED.description;

-- Admin: semua izin media.
INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM roles r JOIN permissions p ON p.module = 'media'
WHERE r.code = 'admin'
ON CONFLICT DO NOTHING;

-- Guru: lihat + upload + hapus media miliknya.
INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM roles r JOIN permissions p ON p.code IN (
    'media.view', 'media.upload', 'media.update', 'media.delete'
) WHERE r.code = 'guru'
ON CONFLICT DO NOTHING;

-- Folder tree media library.
CREATE TABLE IF NOT EXISTS media_folders (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    parent_id  uuid REFERENCES media_folders(id) ON DELETE CASCADE,
    name       text NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS media_folders_parent_idx ON media_folders (parent_id);

-- File media. deleted_at != NULL berarti ada di tempat sampah.
CREATE TABLE IF NOT EXISTS medias (
    id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    folder_id    uuid REFERENCES media_folders(id) ON DELETE SET NULL,
    name         text NOT NULL,
    storage_key  text NOT NULL UNIQUE,
    mime         text NOT NULL,
    size_bytes   bigint NOT NULL DEFAULT 0 CHECK (size_bytes >= 0),
    kind         text NOT NULL DEFAULT 'image' CHECK (kind IN ('image', 'audio', 'video', 'document')),
    uploaded_by  uuid REFERENCES users(id) ON DELETE SET NULL,
    deleted_at   timestamptz,
    created_at   timestamptz NOT NULL DEFAULT now(),
    updated_at   timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS medias_folder_idx ON medias (folder_id);
CREATE INDEX IF NOT EXISTS medias_deleted_idx ON medias (deleted_at);
CREATE INDEX IF NOT EXISTS medias_uploaded_by_idx ON medias (uploaded_by);

-- +goose Down
DROP TABLE IF EXISTS medias;
DROP TABLE IF EXISTS media_folders;
DELETE FROM role_permissions WHERE permission_id IN (SELECT id FROM permissions WHERE module = 'media');
DELETE FROM permissions WHERE module = 'media';
