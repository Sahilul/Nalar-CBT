-- name: ListCorrectableBanks :many
SELECT DISTINCT qb.id, qb.code, qb.name, s.id AS subject_id, s.name AS subject_name
FROM question_banks qb
JOIN subjects s ON s.id = qb.subject_id
JOIN subject_correctors sc ON sc.subject_id = s.id
WHERE sc.user_id = $1
ORDER BY qb.name;

-- name: ListEssayAnswers :many
SELECT aa.attempt_id, aa.question_id, aa.answer, aa.updated_at,
       q.question_type, q.payload, q.answer_key, q.absolute_eval,
       ea.student_id, st.exam_no, st.name AS student_name,
       ea.schedule_id, sc.name AS schedule_name
FROM (
    SELECT DISTINCT ON (a.attempt_id, a.question_id) a.attempt_id, a.question_id, a.answer, a.updated_at
    FROM attempt_answers a
    JOIN exam_attempts x ON x.id = a.attempt_id
    WHERE x.schedule_id = $1
    ORDER BY a.attempt_id, a.question_id, a.version DESC, a.created_at DESC
) aa
JOIN questions q ON q.id = aa.question_id
JOIN exam_attempts ea ON ea.id = aa.attempt_id
JOIN students st ON st.id = ea.student_id
JOIN exam_schedules sc ON sc.id = ea.schedule_id
WHERE q.question_type = ANY($2::smallint[])
ORDER BY st.exam_no, aa.question_id
LIMIT $3 OFFSET $4;

-- name: CountEssayAnswers :one
SELECT count(DISTINCT (aa.attempt_id, aa.question_id))::bigint
FROM attempt_answers aa
JOIN questions q ON q.id = aa.question_id
JOIN exam_attempts ea ON ea.id = aa.attempt_id
WHERE ea.schedule_id = $1
  AND q.question_type = ANY($2::smallint[]);

-- name: UpsertEssayReview :one
INSERT INTO essay_reviews (attempt_id, question_id, reviewer_id, score, note, agreed)
VALUES ($1, $2, $3, $4, $5, $6)
ON CONFLICT (attempt_id, question_id, reviewer_id) DO UPDATE
SET score = EXCLUDED.score,
    note = EXCLUDED.note,
    agreed = EXCLUDED.agreed,
    updated_at = now()
RETURNING *;

-- name: ListEssayReviews :many
SELECT er.id, er.attempt_id, er.question_id, er.reviewer_id,
       u.name AS reviewer_name, er.score, er.note, er.agreed, er.updated_at
FROM essay_reviews er
LEFT JOIN users u ON u.id = er.reviewer_id
WHERE er.attempt_id = $1
ORDER BY er.updated_at DESC;
