-- name: ListBankQuestionsForStats :many
SELECT q.id, q.question_type, q.payload, q.answer_key, q.absolute_eval, q.case_sensitive,
       q.sequence, q.created_at
FROM questions q
WHERE q.bank_id = $1
ORDER BY q.sequence, q.id;

-- name: ListBankGradedAttempts :many
-- Populasi analisis: semua attempt yang sudah dinilai di jadwal yang memakai
-- bank ini, termasuk yang tidak menjawab soal tertentu (dihitung salah).
SELECT DISTINCT ea.id, ea.score, ea.submitted_at
FROM exam_attempts ea
JOIN exam_schedule_parts p ON p.schedule_id = ea.schedule_id
WHERE p.bank_id = $1 AND ea.status = 'graded';

-- name: ListBankAnswersForStats :many
SELECT DISTINCT ON (aa.attempt_id, aa.question_id) aa.question_id, aa.attempt_id, aa.answer
FROM attempt_answers aa
JOIN exam_attempts ea ON ea.id = aa.attempt_id
JOIN questions q ON q.id = aa.question_id
WHERE q.bank_id = $1
  AND ea.status = 'graded'
ORDER BY aa.attempt_id, aa.question_id, aa.version DESC, aa.created_at DESC;

-- name: ListBankReviewsForStats :many
-- Nilai koreksi (0-100) tiap jawaban uraian bank ini: nilai guru bila ada,
-- selain itu nilai AI; yang terbaru bila ada beberapa.
SELECT DISTINCT ON (er.attempt_id, er.question_id) er.attempt_id, er.question_id, er.score
FROM essay_reviews er
JOIN questions q ON q.id = er.question_id
JOIN exam_attempts ea ON ea.id = er.attempt_id
WHERE q.bank_id = $1
  AND ea.status = 'graded'
ORDER BY er.attempt_id, er.question_id, (er.source = 'guru') DESC, er.updated_at DESC;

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
INSERT INTO bank_statistics (bank_id, sample_size, mean, std_dev, min_score, max_score, reliability, reliability_method, generated_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, now())
ON CONFLICT (bank_id) DO UPDATE
SET sample_size = EXCLUDED.sample_size,
    mean = EXCLUDED.mean,
    std_dev = EXCLUDED.std_dev,
    min_score = EXCLUDED.min_score,
    max_score = EXCLUDED.max_score,
    reliability = EXCLUDED.reliability,
    reliability_method = EXCLUDED.reliability_method,
    generated_at = now();

-- name: ListItemStatistics :many
SELECT ist.id, ist.question_id, ist.bank_id, ist.sample_size, ist.correct_count,
       ist.p_value, ist.discrimination, ist.distractors, ist.generated_at,
       q.question_type, q.sequence, q.payload, q.answer_key
FROM item_statistics ist
JOIN questions q ON q.id = ist.question_id
WHERE ist.bank_id = $1
ORDER BY q.sequence, q.id;

-- name: GetBankStatistic :one
SELECT * FROM bank_statistics WHERE bank_id = $1;

-- name: ListBanksForSummary :many
-- author_id NULL = semua bank (admin); terisi = bank milik guru itu.
-- Bank yang punya hasil ujian di atas.
SELECT qb.id, qb.code, qb.name, s.name AS subject_name, u.name AS author_name,
       (SELECT count(*)::bigint FROM questions q WHERE q.bank_id = qb.id) AS question_count,
       (SELECT count(DISTINCT ea.id)::bigint
        FROM exam_attempts ea
        JOIN exam_schedule_parts p ON p.schedule_id = ea.schedule_id
        WHERE p.bank_id = qb.id AND ea.status = 'graded') AS result_count,
       bs.generated_at
FROM question_banks qb
JOIN subjects s ON s.id = qb.subject_id
JOIN users u ON u.id = qb.author_id
LEFT JOIN bank_statistics bs ON bs.bank_id = qb.id
WHERE (sqlc.narg(author_id)::uuid IS NULL OR qb.author_id = sqlc.narg(author_id)::uuid)
ORDER BY (SELECT count(*) FROM exam_attempts ea JOIN exam_schedule_parts p ON p.schedule_id = ea.schedule_id
          WHERE p.bank_id = qb.id AND ea.status = 'graded') = 0, qb.name;

-- name: CountBankResultsSince :one
-- Hasil (attempt dinilai) dari jadwal yang memakai bank ini setelah waktu tertentu.
SELECT count(DISTINCT ea.id)::bigint
FROM exam_attempts ea
JOIN exam_schedule_parts p ON p.schedule_id = ea.schedule_id
WHERE p.bank_id = sqlc.arg(bank_id)::uuid AND ea.status = 'graded'
  AND ea.submitted_at > sqlc.arg(since)::timestamptz;

-- name: ListBankSchedules :many
-- Jadwal yang memakai bank ini dan sudah punya hasil.
SELECT sc.id, sc.name, e.name AS event_name,
       count(ea.id) FILTER (WHERE ea.status = 'graded')::bigint AS graded
FROM exam_schedule_parts p
JOIN exam_schedules sc ON sc.id = p.schedule_id
JOIN events e ON e.id = sc.event_id
LEFT JOIN exam_attempts ea ON ea.schedule_id = sc.id
WHERE p.bank_id = $1
GROUP BY sc.id, sc.name, e.name
HAVING count(ea.id) FILTER (WHERE ea.status = 'graded') > 0
ORDER BY sc.name;
