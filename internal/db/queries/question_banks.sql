-- name: ListQuestionBanks :many
SELECT b.id, b.code, b.name, b.subject_id, s.name AS subject_name,
       b.author_id, u.name AS author_name, b.sequence, b.is_locked,
       b.description, b.created_at, b.updated_at,
       (SELECT count(*) FROM question_bank_blueprint_limits l WHERE l.bank_id = b.id) AS limit_count
FROM question_banks b
JOIN subjects s ON s.id = b.subject_id
JOIN users u ON u.id = b.author_id
WHERE ($1::text = '' OR b.code ILIKE '%' || $1 || '%' OR b.name ILIKE '%' || $1 || '%')
  AND ($2::uuid = '00000000-0000-0000-0000-000000000000'::uuid OR b.subject_id = $2)
  AND ($3::uuid = '00000000-0000-0000-0000-000000000000'::uuid OR b.author_id = $3)
-- Bank terbaru di atas, supaya bank yang baru dibuat langsung terlihat.
ORDER BY b.created_at DESC, b.code;

-- name: GetQuestionBank :one
SELECT b.id, b.code, b.name, b.subject_id, s.name AS subject_name,
       b.author_id, u.name AS author_name, b.sequence, b.is_locked,
       b.description, b.created_at, b.updated_at,
       (SELECT count(*) FROM question_bank_blueprint_limits l WHERE l.bank_id = b.id) AS limit_count
FROM question_banks b
JOIN subjects s ON s.id = b.subject_id
JOIN users u ON u.id = b.author_id
WHERE b.id = $1;

-- name: CreateQuestionBank :one
INSERT INTO question_banks (code, name, subject_id, author_id, sequence, description)
VALUES ($1, $2, $3, $4, $5, $6)
RETURNING *;

-- name: UpdateQuestionBank :exec
UPDATE question_banks
SET code = $2, name = $3, subject_id = $4, sequence = $5, description = $6, updated_at = now()
WHERE id = $1;

-- name: SetQuestionBankLocked :exec
UPDATE question_banks SET is_locked = $2, updated_at = now() WHERE id = $1;

-- name: DeleteQuestionBanks :exec
DELETE FROM question_banks WHERE id = ANY($1::uuid[]);

-- name: ListBanksInSchedules :many
SELECT DISTINCT b.code FROM question_banks b
JOIN exam_schedule_parts p ON p.bank_id = b.id
WHERE b.id = ANY($1::uuid[])
ORDER BY b.code;

-- name: ListBankLimits :many
SELECT * FROM question_bank_blueprint_limits WHERE bank_id = $1 ORDER BY question_type;

-- name: DeleteBankLimits :exec
DELETE FROM question_bank_blueprint_limits WHERE bank_id = $1;

-- name: InsertBankLimit :exec
INSERT INTO question_bank_blueprint_limits (bank_id, question_type, max_questions, weight, option_count)
VALUES ($1, $2, $3, $4, $5);
