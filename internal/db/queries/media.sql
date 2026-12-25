-- name: ListMediaFolders :many
SELECT id, parent_id, name, created_at, updated_at
FROM media_folders
ORDER BY name;

-- name: GetMediaFolder :one
SELECT id, parent_id, name, created_at, updated_at
FROM media_folders
WHERE id = $1;

-- name: CreateMediaFolder :one
INSERT INTO media_folders (parent_id, name)
VALUES ($1, $2)
RETURNING id, parent_id, name, created_at, updated_at;

-- name: UpdateMediaFolder :exec
UPDATE media_folders
SET parent_id = $2, name = $3, updated_at = now()
WHERE id = $1;

-- name: DeleteMediaFolders :exec
DELETE FROM media_folders WHERE id = ANY($1::uuid[]);

-- name: CountMediaInFolder :one
SELECT count(*) FROM medias WHERE folder_id = $1 AND deleted_at IS NULL;

-- name: ListMedias :many
SELECT m.id, m.folder_id, m.name, m.storage_key, m.mime, m.size_bytes, m.kind,
       m.uploaded_by, m.deleted_at, m.created_at, m.updated_at,
       COALESCE(u.name, '') AS uploader_name
FROM medias m
LEFT JOIN users u ON u.id = m.uploaded_by
WHERE ($1::uuid = '00000000-0000-0000-0000-000000000000'::uuid OR m.folder_id = $1)
  AND ($2::text = '' OR m.name ILIKE '%' || $2 || '%')
  AND (sqlc.narg('trashed')::boolean IS NULL
       OR (sqlc.narg('trashed')::boolean = true AND m.deleted_at IS NOT NULL)
       OR (sqlc.narg('trashed')::boolean = false AND m.deleted_at IS NULL))
  AND (sqlc.narg('kind')::text IS NULL OR m.kind = sqlc.narg('kind')::text)
  -- Unggahan jawaban peserta tidak ditampilkan di pemilih media guru.
  AND (NOT sqlc.arg('hide_answers')::boolean OR m.folder_id IS NULL
       OR m.folder_id NOT IN (SELECT f.id FROM media_folders f WHERE f.parent_id IS NULL AND f.name = 'Jawaban Peserta'))
ORDER BY m.created_at DESC, m.id
LIMIT $3 OFFSET $4;

-- name: CountMedias :one
SELECT count(*) FROM medias m
WHERE ($1::uuid = '00000000-0000-0000-0000-000000000000'::uuid OR m.folder_id = $1)
  AND ($2::text = '' OR m.name ILIKE '%' || $2 || '%')
  AND (sqlc.narg('trashed')::boolean IS NULL
       OR (sqlc.narg('trashed')::boolean = true AND m.deleted_at IS NOT NULL)
       OR (sqlc.narg('trashed')::boolean = false AND m.deleted_at IS NULL))
  AND (sqlc.narg('kind')::text IS NULL OR m.kind = sqlc.narg('kind')::text)
  -- Unggahan jawaban peserta tidak ditampilkan di pemilih media guru.
  AND (NOT sqlc.arg('hide_answers')::boolean OR m.folder_id IS NULL
       OR m.folder_id NOT IN (SELECT f.id FROM media_folders f WHERE f.parent_id IS NULL AND f.name = 'Jawaban Peserta'));

-- name: GetMedia :one
SELECT m.id, m.folder_id, m.name, m.storage_key, m.mime, m.size_bytes, m.kind,
       m.uploaded_by, m.deleted_at, m.created_at, m.updated_at,
       COALESCE(u.name, '') AS uploader_name
FROM medias m
LEFT JOIN users u ON u.id = m.uploaded_by
WHERE m.id = $1;

-- name: CreateMedia :one
INSERT INTO medias (folder_id, name, storage_key, mime, size_bytes, kind, uploaded_by)
VALUES ($1, $2, $3, $4, $5, $6, $7)
RETURNING id, folder_id, name, storage_key, mime, size_bytes, kind,
          uploaded_by, deleted_at, created_at, updated_at;

-- name: UpdateMedia :exec
UPDATE medias
SET folder_id = $2, name = $3, updated_at = now()
WHERE id = $1;

-- name: TrashMedias :exec
UPDATE medias SET deleted_at = now(), updated_at = now()
WHERE id = ANY($1::uuid[]) AND deleted_at IS NULL;

-- name: RestoreMedias :exec
UPDATE medias SET deleted_at = NULL, updated_at = now()
WHERE id = ANY($1::uuid[]) AND deleted_at IS NOT NULL;

-- name: DeleteMedias :many
DELETE FROM medias WHERE id = ANY($1::uuid[]) RETURNING storage_key;

-- name: EmptyTrash :many
DELETE FROM medias WHERE deleted_at IS NOT NULL RETURNING storage_key;
