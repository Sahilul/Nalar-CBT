-- name: GetAttempt :one
SELECT id, schedule_id, student_id, room_id, session_id, status, seed, current_part,
       started_at, deadline_at, paused_total_ms, paused_at, submitted_at, graded_at,
       blur_count, blocked, score, version, created_at, updated_at
FROM exam_attempts
WHERE id = $1;

-- name: GetAttemptByScheduleStudent :one
SELECT id, schedule_id, student_id, room_id, session_id, status, seed, current_part,
       started_at, deadline_at, paused_total_ms, paused_at, submitted_at, graded_at,
       blur_count, blocked, score, version, created_at, updated_at
FROM exam_attempts
WHERE schedule_id = $1 AND student_id = $2;

-- name: CreateAttempt :one
INSERT INTO exam_attempts (schedule_id, student_id, room_id, session_id, status, seed)
VALUES ($1, $2, $3, $4, 'not_started', $5)
ON CONFLICT (schedule_id, student_id) DO UPDATE SET updated_at = now()
RETURNING id, schedule_id, student_id, room_id, session_id, status, seed, current_part,
          started_at, deadline_at, paused_total_ms, paused_at, submitted_at, graded_at,
          blur_count, blocked, score, version, created_at, updated_at;

-- name: UpdateAttemptState :exec
UPDATE exam_attempts
SET status = $2,
    current_part = $3,
    started_at = $4,
    deadline_at = $5,
    paused_total_ms = $6,
    paused_at = $7,
    submitted_at = $8,
    blur_count = $9,
    blocked = $10,
    version = version + 1,
    updated_at = now()
WHERE id = $1;

-- name: ListExpiredAttempts :many
SELECT id, schedule_id, student_id, status, deadline_at
FROM exam_attempts
WHERE status IN ('in_progress','transition')
  AND deadline_at IS NOT NULL
  AND deadline_at <= now()
ORDER BY deadline_at
LIMIT $1;

-- name: UpsertAnswer :exec
INSERT INTO attempt_answers (attempt_id, question_id, part_index, answer, is_doubtful, version)
VALUES ($1, $2, $3, $4, $5, $6)
ON CONFLICT (attempt_id, question_id, created_at) DO NOTHING;

-- name: ListAnswers :many
SELECT DISTINCT ON (question_id) question_id, part_index, answer, is_doubtful, version, updated_at
FROM attempt_answers
WHERE attempt_id = $1
ORDER BY question_id, version DESC, created_at DESC;

-- name: InsertAttemptEvent :exec
INSERT INTO attempt_events (attempt_id, kind, payload)
VALUES ($1, $2, $3);

-- name: ListQuestionsForPaket :many
SELECT id, question_type, payload, sequence
FROM questions
WHERE bank_id = $1
ORDER BY sequence, id;

-- name: ListStudentSchedulesToday :many
SELECT sc.id, sc.name, sc.duration_min, sc.min_submit_min, sc.token,
       sc.token_expires_at, sc.is_active, sc.show_result, sc.use_token,
       s.starts_at AS session_starts_at, s.ends_at AS session_ends_at,
       e.name AS event_name, e.starts_on, e.ends_on,
       COALESCE(s.name, '') AS session_name,
       COALESCE(r.name, '') AS room_name,
       (SELECT count(*) FROM exam_schedule_parts p WHERE p.schedule_id = sc.id) AS part_count
FROM exam_schedules sc
JOIN events e ON e.id = sc.event_id
JOIN exam_schedule_students ss ON ss.schedule_id = sc.id
LEFT JOIN event_sessions s ON s.id = sc.session_id
LEFT JOIN event_rooms r ON r.id = sc.room_id
WHERE ss.student_id = $1
  AND (e.starts_on IS NULL OR e.starts_on <= CURRENT_DATE)
  AND (e.ends_on IS NULL OR e.ends_on >= CURRENT_DATE)
ORDER BY e.starts_on NULLS FIRST, sc.name;

-- name: GetStudentByExamNo :one
SELECT id, exam_no, name, password_hash, is_active
FROM students
WHERE exam_no = $1;

-- name: ListScheduleIDsByBank :many
SELECT DISTINCT schedule_id
FROM exam_schedule_parts
WHERE bank_id = $1;

-- name: ListQuestionsForGrading :many
SELECT id, question_type, answer_key, absolute_eval, case_sensitive
FROM questions
WHERE id = ANY($1::uuid[]);

-- name: SetAttemptScore :exec
UPDATE exam_attempts
SET score = $2, status = 'graded', graded_at = now(), updated_at = now()
WHERE id = $1;

-- name: ListAttemptsBySchedule :many
SELECT a.id, a.student_id, s.exam_no, s.name AS student_name,
       a.status, a.current_part, a.blur_count, a.blocked, a.score,
       a.started_at, a.deadline_at, a.submitted_at, a.updated_at
FROM exam_attempts a
JOIN students s ON s.id = a.student_id
WHERE a.schedule_id = $1
ORDER BY s.exam_no;

-- name: CountAttemptsByStatus :many
SELECT status, count(*)::bigint AS total
FROM exam_attempts
WHERE schedule_id = $1
GROUP BY status;

-- name: ResetAttempt :exec
WITH del_answers AS (
    DELETE FROM attempt_answers aa WHERE aa.attempt_id = sqlc.arg(id)::uuid
), del_reviews AS (
    DELETE FROM essay_reviews er WHERE er.attempt_id = sqlc.arg(id)::uuid
)
UPDATE exam_attempts
SET status = 'not_started', current_part = 0, blur_count = 0, blocked = false,
    score = NULL, started_at = NULL, deadline_at = NULL, submitted_at = NULL,
    graded_at = NULL, updated_at = now(), version = version + 1
WHERE exam_attempts.id = sqlc.arg(id)::uuid;

-- name: UnblockAttempt :exec
UPDATE exam_attempts
SET blocked = false, blur_count = 0,
    status = CASE WHEN status = 'blocked' THEN 'in_progress' ELSE status END,
    updated_at = now(), version = version + 1
WHERE id = $1;

-- name: ExtendAttemptDeadline :exec
UPDATE exam_attempts
SET deadline_at = deadline_at + $2::interval, updated_at = now(), version = version + 1
WHERE id = $1 AND deadline_at IS NOT NULL;

-- name: ListScheduleStudentsWithoutAttempt :many
SELECT s.id, s.exam_no, s.name
FROM exam_schedule_students ss
JOIN students s ON s.id = ss.student_id
LEFT JOIN exam_attempts a ON a.schedule_id = ss.schedule_id AND a.student_id = s.id
WHERE ss.schedule_id = $1 AND a.id IS NULL
ORDER BY s.exam_no;
