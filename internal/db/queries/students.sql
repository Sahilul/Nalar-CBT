-- name: ListStudents :many
SELECT s.id, s.exam_no, s.name, s.major_id, m.name AS major_name,
       s.religion_id, r.name AS religion_name, s.is_active, s.photo_path,
       s.created_at, s.updated_at
FROM students s
LEFT JOIN majors m ON m.id = s.major_id
LEFT JOIN religions r ON r.id = s.religion_id
WHERE (sqlc.narg('q')::text IS NULL OR s.name ILIKE '%' || sqlc.narg('q')::text || '%' OR s.exam_no ILIKE '%' || sqlc.narg('q')::text || '%')
  AND (sqlc.narg('major_id')::uuid IS NULL OR s.major_id = sqlc.narg('major_id')::uuid)
  AND (sqlc.narg('group_id')::uuid IS NULL OR EXISTS (
        SELECT 1 FROM group_members gm WHERE gm.student_id = s.id AND gm.group_id = sqlc.narg('group_id')::uuid))
  AND (sqlc.narg('room_id')::uuid IS NULL OR EXISTS (
        SELECT 1 FROM event_room_members rm WHERE rm.student_id = s.id AND rm.room_id = sqlc.narg('room_id')::uuid))
  AND (sqlc.narg('event_id')::uuid IS NULL OR EXISTS (
        SELECT 1 FROM event_room_members rm JOIN event_rooms er ON er.id = rm.room_id
        WHERE rm.student_id = s.id AND er.event_id = sqlc.narg('event_id')::uuid))
  AND (sqlc.narg('session_id')::uuid IS NULL OR EXISTS (
        SELECT 1 FROM exam_schedules es
        WHERE es.session_id = sqlc.narg('session_id')::uuid
          AND (EXISTS (SELECT 1 FROM exam_schedule_students ss WHERE ss.schedule_id = es.id AND ss.student_id = s.id)
               OR EXISTS (SELECT 1 FROM group_members g2 WHERE g2.group_id = es.target_group_id AND g2.student_id = s.id))))
ORDER BY s.name
LIMIT $1 OFFSET $2;

-- name: CountStudents :one
SELECT count(*) FROM students s
WHERE (sqlc.narg('q')::text IS NULL OR s.name ILIKE '%' || sqlc.narg('q')::text || '%' OR s.exam_no ILIKE '%' || sqlc.narg('q')::text || '%')
  AND (sqlc.narg('major_id')::uuid IS NULL OR s.major_id = sqlc.narg('major_id')::uuid)
  AND (sqlc.narg('group_id')::uuid IS NULL OR EXISTS (
        SELECT 1 FROM group_members gm WHERE gm.student_id = s.id AND gm.group_id = sqlc.narg('group_id')::uuid))
  AND (sqlc.narg('room_id')::uuid IS NULL OR EXISTS (
        SELECT 1 FROM event_room_members rm WHERE rm.student_id = s.id AND rm.room_id = sqlc.narg('room_id')::uuid))
  AND (sqlc.narg('event_id')::uuid IS NULL OR EXISTS (
        SELECT 1 FROM event_room_members rm JOIN event_rooms er ON er.id = rm.room_id
        WHERE rm.student_id = s.id AND er.event_id = sqlc.narg('event_id')::uuid))
  AND (sqlc.narg('session_id')::uuid IS NULL OR EXISTS (
        SELECT 1 FROM exam_schedules es
        WHERE es.session_id = sqlc.narg('session_id')::uuid
          AND (EXISTS (SELECT 1 FROM exam_schedule_students ss WHERE ss.schedule_id = es.id AND ss.student_id = s.id)
               OR EXISTS (SELECT 1 FROM group_members g2 WHERE g2.group_id = es.target_group_id AND g2.student_id = s.id))));

-- name: GetStudent :one
SELECT s.id, s.exam_no, s.name, s.major_id, m.name AS major_name,
       s.religion_id, r.name AS religion_name, s.is_active, s.photo_path,
       s.created_at, s.updated_at
FROM students s
LEFT JOIN majors m ON m.id = s.major_id
LEFT JOIN religions r ON r.id = s.religion_id
WHERE s.id = $1;

-- name: CreateStudent :one
INSERT INTO students (exam_no, name, major_id, religion_id, password_hash, is_active)
VALUES ($1, $2, $3, $4, $5, $6) RETURNING *;

-- name: UpdateStudent :exec
UPDATE students
SET exam_no = $2, name = $3, major_id = $4, religion_id = $5, is_active = $6, updated_at = now()
WHERE id = $1;

-- name: UpdateStudentPassword :exec
UPDATE students SET password_hash = $2, updated_at = now() WHERE id = $1;

-- name: UpdateStudentPhoto :exec
UPDATE students SET photo_path = $2, updated_at = now() WHERE id = $1;

-- name: SetStudentsActive :exec
UPDATE students SET is_active = $2, updated_at = now() WHERE id = ANY($1::uuid[]);

-- name: DeleteStudents :exec
DELETE FROM students WHERE id = ANY($1::uuid[]);

-- name: ListStudentIDsByExamNo :many
SELECT id, exam_no FROM students WHERE exam_no = ANY($1::text[]);

-- name: ListStudentIDsFiltered :many
SELECT s.id FROM students s
WHERE (sqlc.narg('q')::text IS NULL OR s.name ILIKE '%' || sqlc.narg('q')::text || '%' OR s.exam_no ILIKE '%' || sqlc.narg('q')::text || '%')
  AND (sqlc.narg('major_id')::uuid IS NULL OR s.major_id = sqlc.narg('major_id')::uuid)
  AND (sqlc.narg('group_id')::uuid IS NULL OR EXISTS (
        SELECT 1 FROM group_members gm WHERE gm.student_id = s.id AND gm.group_id = sqlc.narg('group_id')::uuid))
  AND (sqlc.narg('room_id')::uuid IS NULL OR EXISTS (
        SELECT 1 FROM event_room_members rm WHERE rm.student_id = s.id AND rm.room_id = sqlc.narg('room_id')::uuid))
  AND (sqlc.narg('event_id')::uuid IS NULL OR EXISTS (
        SELECT 1 FROM event_room_members rm JOIN event_rooms er ON er.id = rm.room_id
        WHERE rm.student_id = s.id AND er.event_id = sqlc.narg('event_id')::uuid))
  AND (sqlc.narg('session_id')::uuid IS NULL OR EXISTS (
        SELECT 1 FROM exam_schedules es
        WHERE es.session_id = sqlc.narg('session_id')::uuid
          AND (EXISTS (SELECT 1 FROM exam_schedule_students ss WHERE ss.schedule_id = es.id AND ss.student_id = s.id)
               OR EXISTS (SELECT 1 FROM group_members g2 WHERE g2.group_id = es.target_group_id AND g2.student_id = s.id))));
