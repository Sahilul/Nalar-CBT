-- name: ListQuestions :many
SELECT q.id, q.bank_id, q.question_type, q.payload, q.answer_key,
       q.absolute_eval, q.case_sensitive, q.sequence, q.created_at, q.updated_at, q.blueprint_item_id
FROM questions q
WHERE q.bank_id = $1
  AND (sqlc.narg('question_type')::smallint IS NULL OR q.question_type = sqlc.narg('question_type')::smallint)
ORDER BY q.sequence, q.created_at
LIMIT $2 OFFSET $3;

-- name: CountQuestions :one
SELECT count(*)::bigint
FROM questions q
WHERE q.bank_id = $1
  AND (sqlc.narg('question_type')::smallint IS NULL OR q.question_type = sqlc.narg('question_type')::smallint);

-- name: GetQuestion :one
SELECT id, bank_id, question_type, payload, answer_key,
       absolute_eval, case_sensitive, sequence, created_at, updated_at, blueprint_item_id
FROM questions
WHERE id = $1;

-- name: CreateQuestion :one
INSERT INTO questions (bank_id, question_type, payload, answer_key, absolute_eval, case_sensitive, sequence, blueprint_item_id)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
RETURNING *;

-- name: UpdateQuestion :exec
UPDATE questions
SET question_type = $2, payload = $3, answer_key = $4,
    absolute_eval = $5, case_sensitive = $6, sequence = $7, blueprint_item_id = $8, updated_at = now()
WHERE id = $1;

-- name: DeleteQuestions :exec
DELETE FROM questions WHERE bank_id = $1 AND id = ANY(sqlc.arg('ids')::uuid[]);

-- name: CountQuestionsByType :many
SELECT question_type, count(*)::bigint AS total
FROM questions
WHERE bank_id = $1
GROUP BY question_type
ORDER BY question_type;

-- name: NextQuestionSequence :one
SELECT COALESCE(max(sequence), 0) + 1 AS next_sequence
FROM questions
WHERE bank_id = $1;

-- name: SetQuestionsBlueprintItem :execrows
UPDATE questions
SET blueprint_item_id = sqlc.narg('blueprint_item_id')::uuid, updated_at = now()
WHERE bank_id = sqlc.arg('bank_id') AND id = ANY(sqlc.arg('ids')::uuid[]);

-- name: ListQuestionCompetences :many
SELECT q.id, bi.code, bi.name
FROM questions q
JOIN blueprint_items bi ON bi.id = q.blueprint_item_id
WHERE q.id = ANY($1::uuid[]);

-- name: ListCompetenceOptionsForBank :many
SELECT bi.id, b.code AS blueprint_code, bi.code, bi.name
FROM blueprint_items bi
JOIN blueprints b ON b.id = bi.blueprint_id
JOIN question_banks qb ON qb.id = $1
WHERE b.is_active AND (b.subject_id IS NULL OR b.subject_id = qb.subject_id)
ORDER BY b.code, bi.part, bi.sequence, bi.code;

-- name: QuestionHasAnswers :one
SELECT EXISTS (SELECT 1 FROM attempt_answers WHERE question_id = $1)::bool;

-- name: CountAnsweredQuestions :one
SELECT count(DISTINCT question_id) FROM attempt_answers WHERE question_id = ANY($1::uuid[]);
