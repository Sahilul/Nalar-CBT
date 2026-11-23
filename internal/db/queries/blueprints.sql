-- name: ListBlueprints :many
SELECT b.id, b.code, b.name, b.subject_id, s.name AS subject_name, b.description,
       b.is_active, b.created_at, b.updated_at,
       (SELECT count(*) FROM blueprint_items bi WHERE bi.blueprint_id = b.id) AS item_count
FROM blueprints b
LEFT JOIN subjects s ON s.id = b.subject_id
WHERE ($1::text = '' OR b.code ILIKE '%' || $1 || '%' OR b.name ILIKE '%' || $1 || '%')
ORDER BY b.code;

-- name: GetBlueprint :one
SELECT id, code, name, subject_id, description, is_active, created_at, updated_at
FROM blueprints WHERE id = $1;

-- name: CreateBlueprint :one
INSERT INTO blueprints (code, name, subject_id, description, is_active)
VALUES ($1, $2, $3, $4, $5)
RETURNING *;

-- name: UpdateBlueprint :exec
UPDATE blueprints
SET code = $2, name = $3, subject_id = $4, description = $5, is_active = $6, updated_at = now()
WHERE id = $1;

-- name: DeleteBlueprints :exec
DELETE FROM blueprints WHERE id = ANY($1::uuid[]);

-- name: ListBlueprintItems :many
SELECT id, blueprint_id, code, name, question_type, question_count, point, wrong_point,
       part, sequence, created_at, updated_at
FROM blueprint_items
WHERE blueprint_id = $1
ORDER BY part, sequence, code;

-- name: CreateBlueprintItem :one
INSERT INTO blueprint_items (blueprint_id, code, name, question_type, question_count, point, wrong_point, part, sequence)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
RETURNING *;

-- name: UpdateBlueprintItem :exec
UPDATE blueprint_items
SET code = $2, name = $3, question_type = $4, question_count = $5, point = $6,
    wrong_point = $7, part = $8, sequence = $9, updated_at = now()
WHERE id = $1;

-- name: DeleteBlueprintItems :exec
DELETE FROM blueprint_items WHERE id = ANY($1::uuid[]);
