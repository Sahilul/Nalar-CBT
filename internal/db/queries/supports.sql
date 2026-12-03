-- name: ListSupports :many
SELECT * FROM supports
WHERE bank_id = $1
ORDER BY code, created_at;

-- name: CountSupports :one
SELECT count(*) FROM supports WHERE bank_id = $1;

-- name: GetSupport :one
SELECT * FROM supports WHERE id = $1;

-- name: CreateSupport :one
INSERT INTO supports (bank_id, code, kind, name, content, media_id)
VALUES ($1, $2, $3, $4, $5, $6)
RETURNING *;

-- name: UpdateSupport :one
UPDATE supports
SET code = $2, kind = $3, name = $4, content = $5, media_id = $6, updated_at = now()
WHERE id = $1 AND bank_id = $7
RETURNING *;

-- name: DeleteSupports :exec
DELETE FROM supports WHERE bank_id = $1 AND id = ANY(sqlc.arg('ids')::uuid[]);

-- name: NextSupportCode :one
SELECT COALESCE(max(code), '') FROM supports WHERE bank_id = $1;

-- name: ListQuestionSupports :many
SELECT s.* FROM supports s
JOIN question_supports qs ON qs.support_id = s.id
WHERE qs.question_id = $1
ORDER BY s.code;

-- name: ListSupportQuestions :many
SELECT q.id FROM questions q
JOIN question_supports qs ON qs.question_id = q.id
WHERE qs.support_id = $1;

-- name: ClearQuestionSupports :exec
DELETE FROM question_supports WHERE question_id = $1;

-- name: AddQuestionSupport :exec
INSERT INTO question_supports (question_id, support_id)
VALUES ($1, $2)
ON CONFLICT DO NOTHING;
