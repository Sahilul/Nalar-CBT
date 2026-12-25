-- name: ListStudents :many
SELECT s.id, s.exam_no, s.name, s.major_id, m.name AS major_name,
       s.religion_id, r.name AS religion_name, s.is_active, s.photo_path,
       s.created_at, s.updated_at, s.session_id, ses.name AS session_name
FROM students s
LEFT JOIN majors m ON m.id = s.major_id
LEFT JOIN religions r ON r.id = s.religion_id
LEFT JOIN exam_sessions ses ON ses.id = s.session_id
WHERE (sqlc.narg('q')::text IS NULL OR s.name ILIKE '%' || sqlc.narg('q')::text || '%' OR s.exam_no ILIKE '%' || sqlc.narg('q')::text || '%')
  AND (sqlc.narg('major_id')::uuid IS NULL OR s.major_id = sqlc.narg('major_id')::uuid)
  AND (sqlc.narg('group_id')::uuid IS NULL OR EXISTS (
        SELECT 1 FROM group_members gm WHERE gm.student_id = s.id AND gm.group_id = sqlc.narg('group_id')::uuid))
  AND (sqlc.narg('room_id')::uuid IS NULL OR EXISTS (
        SELECT 1 FROM event_room_members rm WHERE rm.student_id = s.id AND rm.room_id = sqlc.narg('room_id')::uuid))
  AND (sqlc.narg('event_id')::uuid IS NULL OR EXISTS (
        SELECT 1 FROM event_room_members rm JOIN event_rooms er ON er.id = rm.room_id
        WHERE rm.student_id = s.id AND er.event_id = sqlc.narg('event_id')::uuid))
  AND (sqlc.narg('session_id')::uuid IS NULL OR s.session_id = sqlc.narg('session_id')::uuid)
  AND (sqlc.narg('not_group_id')::uuid IS NULL OR NOT EXISTS (
        SELECT 1 FROM group_members gm WHERE gm.student_id = s.id AND gm.group_id = sqlc.narg('not_group_id')::uuid))
ORDER BY s.name, s.exam_no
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
  AND (sqlc.narg('session_id')::uuid IS NULL OR s.session_id = sqlc.narg('session_id')::uuid)
  AND (sqlc.narg('not_group_id')::uuid IS NULL OR NOT EXISTS (
        SELECT 1 FROM group_members gm WHERE gm.student_id = s.id AND gm.group_id = sqlc.narg('not_group_id')::uuid));

-- name: GetStudent :one
SELECT s.id, s.exam_no, s.name, s.major_id, m.name AS major_name,
       s.religion_id, r.name AS religion_name, s.is_active, s.photo_path,
       s.created_at, s.updated_at, s.session_id, ses.name AS session_name,
       s.password
FROM students s
LEFT JOIN majors m ON m.id = s.major_id
LEFT JOIN religions r ON r.id = s.religion_id
LEFT JOIN exam_sessions ses ON ses.id = s.session_id
WHERE s.id = $1;

-- name: CreateStudent :one
INSERT INTO students (exam_no, name, major_id, religion_id, password_hash, is_active, session_id, password)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8) RETURNING id;

-- name: UpdateStudent :exec
-- password dan password_hash NULL berarti password tidak diubah.
UPDATE students
SET exam_no = $2, name = $3, major_id = $4, religion_id = $5, is_active = $6, session_id = $7,
    password = COALESCE(sqlc.narg('password'), password),
    password_hash = COALESCE(sqlc.narg('password_hash'), password_hash),
    updated_at = now()
WHERE id = $1;

-- name: UpdateStudentPhoto :exec
UPDATE students SET photo_path = $2, updated_at = now() WHERE id = $1;

-- name: SetStudentsActive :exec
UPDATE students SET is_active = $2, updated_at = now() WHERE id = ANY($1::uuid[]);

-- name: LockStudentsForDelete :exec
SELECT id FROM students WHERE id = ANY($1::uuid[]) ORDER BY id FOR UPDATE;

-- name: LockStudentAttempts :exec
-- Attempt yang sudah ada tidak bisa berganti status (mis. mulai) sampai
-- transaksi hapus selesai.
SELECT id FROM exam_attempts WHERE student_id = ANY($1::uuid[]) ORDER BY id FOR UPDATE;

-- name: ListStudentsWithWork :many
SELECT s.exam_no FROM students s
WHERE s.id = ANY($1::uuid[])
  AND EXISTS (SELECT 1 FROM exam_attempts a WHERE a.student_id = s.id AND a.status <> 'not_started')
ORDER BY s.exam_no;

-- name: DeleteStudents :exec
DELETE FROM students WHERE id = ANY($1::uuid[]);

-- name: ListStudentIDsByExamNo :many
-- Nomor di $1 sudah huruf besar (NormalizeExamNo); data lama bisa huruf kecil.
SELECT id, exam_no FROM students WHERE upper(exam_no) = ANY($1::text[]);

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
  AND (sqlc.narg('session_id')::uuid IS NULL OR s.session_id = sqlc.narg('session_id')::uuid);
