-- name: ListBankQuestionsForStats :many
SELECT q.id, q.question_type, q.payload, q.answer_key, q.absolute_eval, q.sequence
FROM questions q
WHERE q.bank_id = $1
ORDER BY q.sequence, q.id;

-- name: ListBankAnswersForStats :many
SELECT DISTINCT ON (aa.attempt_id, aa.question_id) aa.question_id, aa.attempt_id, aa.answer, ea.score
FROM attempt_answers aa
JOIN exam_attempts ea ON ea.id = aa.attempt_id
JOIN questions q ON q.id = aa.question_id
WHERE q.bank_id = $1
  AND ea.status = 'graded'
ORDER BY aa.attempt_id, aa.question_id, aa.version DESC, aa.created_at DESC;

-- name: UpsertItemStatistic :exec
INSERT INTO item_statistics (question_id, bank_id, sample_size, correct_count, p_value, discrimination, distractors, generated_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, now())
ON CONFLICT (question_id) DO UPDATE
SET sample_size = EXCLUDED.sample_size,
    correct_count = EXCLUDED.correct_count,
    p_value = EXCLUDED.p_value,
    discrimination = EXCLUDED.discrimination,
    distractors = EXCLUDED.distractors,
    generated_at = now();

-- name: UpsertBankStatistic :exec
INSERT INTO bank_statistics (bank_id, sample_size, mean, std_dev, min_score, max_score, reliability, generated_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, now())
ON CONFLICT (bank_id) DO UPDATE
SET sample_size = EXCLUDED.sample_size,
    mean = EXCLUDED.mean,
    std_dev = EXCLUDED.std_dev,
    min_score = EXCLUDED.min_score,
    max_score = EXCLUDED.max_score,
    reliability = EXCLUDED.reliability,
    generated_at = now();

-- name: ListItemStatistics :many
SELECT ist.id, ist.question_id, ist.bank_id, ist.sample_size, ist.correct_count,
       ist.p_value, ist.discrimination, ist.distractors, ist.generated_at,
       q.question_type, q.sequence
FROM item_statistics ist
JOIN questions q ON q.id = ist.question_id
WHERE ist.bank_id = $1
ORDER BY q.sequence, q.id;

-- name: GetBankStatistic :one
SELECT * FROM bank_statistics WHERE bank_id = $1;

-- name: ListBanksForSummary :many
SELECT qb.id, qb.code, qb.name, s.name AS subject_name, u.name AS author_name,
       (SELECT count(*)::bigint FROM questions q WHERE q.bank_id = qb.id) AS question_count
FROM question_banks qb
JOIN subjects s ON s.id = qb.subject_id
JOIN users u ON u.id = qb.author_id
WHERE ($1::uuid IS NULL OR qb.author_id = $1)
ORDER BY qb.name;
