-- name: ListScheduleResults :many
SELECT ea.id AS attempt_id, ea.student_id, st.exam_no, st.name AS student_name,
       m.name AS major_name, ea.status, ea.score, ea.started_at, ea.submitted_at,
       ea.deadline_at, ea.blur_count
FROM exam_attempts ea
JOIN students st ON st.id = ea.student_id
LEFT JOIN majors m ON m.id = st.major_id
WHERE ea.schedule_id = $1
ORDER BY st.exam_no
LIMIT $2 OFFSET $3;

-- name: CountScheduleResults :one
SELECT count(*)::bigint FROM exam_attempts WHERE schedule_id = $1;

-- name: GetAttemptDetail :one
SELECT ea.id AS attempt_id, ea.student_id, st.exam_no, st.name AS student_name,
       m.name AS major_name, ea.status, ea.score, ea.started_at, ea.submitted_at,
       ea.deadline_at, ea.blur_count, ea.current_part, ea.blocked,
       sc.name AS schedule_name, sc.duration_min, e.name AS event_name
FROM exam_attempts ea
JOIN students st ON st.id = ea.student_id
LEFT JOIN majors m ON m.id = st.major_id
JOIN exam_schedules sc ON sc.id = ea.schedule_id
JOIN events e ON e.id = sc.event_id
WHERE ea.id = $1;

-- name: ListAttemptAnswerDetails :many
SELECT aa.question_id, aa.part_index, aa.answer, aa.is_doubtful, aa.updated_at,
       q.question_type, q.payload, q.answer_key, q.absolute_eval, q.sequence
FROM (
    SELECT DISTINCT ON (x.question_id) x.question_id, x.part_index, x.answer, x.is_doubtful, x.updated_at
    FROM attempt_answers x
    WHERE x.attempt_id = $1
    ORDER BY x.question_id, x.version DESC, x.created_at DESC
) aa
JOIN questions q ON q.id = aa.question_id
ORDER BY aa.part_index, q.sequence, aa.question_id;
