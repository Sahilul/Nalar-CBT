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

-- name: ListScheduleRoster :many
-- Semua peserta jadwal (anggota group target atau punya attempt) beserta hasilnya bila ada, jurusan, dan ruang.
WITH sch AS (
    SELECT id, event_id, room_id FROM exam_schedules WHERE id = sqlc.arg(schedule_id)::uuid
), members AS (
    SELECT gm.student_id FROM exam_schedule_groups sg
    JOIN group_members gm ON gm.group_id = sg.group_id
    WHERE sg.schedule_id = sqlc.arg(schedule_id)::uuid
    UNION
    SELECT ea.student_id FROM exam_attempts ea WHERE ea.schedule_id = sqlc.arg(schedule_id)::uuid
)
SELECT st.id AS student_id, st.exam_no, st.name AS student_name,
       COALESCE(m.name, '')::text AS major_name,
       a.id AS attempt_id,
       COALESCE(a.status, 'not_started')::text AS status,
       a.score, a.started_at, a.submitted_at, a.deadline_at,
       COALESCE(a.blur_count, 0)::int AS blur_count,
       COALESCE(r.name, '')::text AS room_name,
       COALESCE(a.try_no, 1)::int AS try_no,
       EXISTS (SELECT 1 FROM ai_grading_jobs j WHERE j.attempt_id = a.id
               AND j.status IN ('queued', 'running'))::boolean AS ai_pending
FROM members mb
JOIN students st ON st.id = mb.student_id
CROSS JOIN sch
LEFT JOIN majors m ON m.id = st.major_id
LEFT JOIN exam_attempts a ON a.schedule_id = sch.id AND a.student_id = st.id
LEFT JOIN event_rooms r ON r.id = COALESCE(
    a.room_id,
    (SELECT rm.room_id FROM event_room_members rm
     JOIN event_rooms er ON er.id = rm.room_id
     WHERE rm.student_id = st.id AND er.event_id = sch.event_id
     ORDER BY er.name LIMIT 1),
    sch.room_id)
ORDER BY st.exam_no;

-- name: ListQuestionsForEvaluate :many
-- Kunci jawaban untuk penilaian, plus kolom matriks (penilaian per baris)
-- dan waktu dibuat (soal yang ditambah setelah attempt dikumpulkan diabaikan).
SELECT id, question_type, answer_key, absolute_eval, case_sensitive,
       COALESCE(payload->'columns', '[]'::jsonb)::jsonb AS columns,
       created_at
FROM questions
WHERE id = ANY(sqlc.arg(ids)::uuid[]);

-- name: ListRegradeAttempts :many
-- Attempt satu jadwal untuk Nilai ulang: yang sudah dikumpulkan, dan yang
-- sedang mengulang tetapi punya percobaan lama.
SELECT a.id FROM exam_attempts a
WHERE a.schedule_id = $1
  AND (a.status IN ('submitted', 'graded')
       OR EXISTS (SELECT 1 FROM attempt_tries t WHERE t.attempt_id = a.id))
ORDER BY a.id;
