-- name: ListReligions :many
SELECT id, code, name FROM religions ORDER BY id;

-- name: ListMajors :many
SELECT id, code, name, created_at, updated_at FROM majors
WHERE (sqlc.narg('q')::text IS NULL OR name ILIKE '%' || sqlc.narg('q')::text || '%' OR code ILIKE '%' || sqlc.narg('q')::text || '%')
ORDER BY name, id
LIMIT $1 OFFSET $2;

-- name: CountMajors :one
SELECT count(*) FROM majors
WHERE (sqlc.narg('q')::text IS NULL OR name ILIKE '%' || sqlc.narg('q')::text || '%' OR code ILIKE '%' || sqlc.narg('q')::text || '%');

-- name: CreateMajor :one
INSERT INTO majors (code, name) VALUES ($1, $2) RETURNING *;

-- name: UpdateMajor :exec
UPDATE majors SET code = $2, name = $3, updated_at = now() WHERE id = $1;

-- name: DeleteMajors :exec
DELETE FROM majors WHERE id = ANY($1::uuid[]);

-- name: ListSubjects :many
SELECT s.id, s.code, s.name, s.created_at, s.updated_at,
       COALESCE((SELECT array_agg(sr.religion_id) FROM subject_religions sr WHERE sr.subject_id = s.id), '{}')::smallint[] AS religion_ids,
       COALESCE((SELECT array_agg(sm.major_id) FROM subject_majors sm WHERE sm.subject_id = s.id), '{}')::uuid[] AS major_ids,
       COALESCE((SELECT array_agg(sc.user_id) FROM subject_correctors sc WHERE sc.subject_id = s.id), '{}')::uuid[] AS corrector_ids
FROM subjects s
WHERE (sqlc.narg('q')::text IS NULL OR s.name ILIKE '%' || sqlc.narg('q')::text || '%' OR s.code ILIKE '%' || sqlc.narg('q')::text || '%')
ORDER BY s.name, s.id
LIMIT $1 OFFSET $2;

-- name: CountSubjects :one
SELECT count(*) FROM subjects s
WHERE (sqlc.narg('q')::text IS NULL OR s.name ILIKE '%' || sqlc.narg('q')::text || '%' OR s.code ILIKE '%' || sqlc.narg('q')::text || '%');

-- name: GetSubject :one
SELECT s.id, s.code, s.name, s.created_at, s.updated_at,
       COALESCE((SELECT array_agg(sr.religion_id) FROM subject_religions sr WHERE sr.subject_id = s.id), '{}')::smallint[] AS religion_ids,
       COALESCE((SELECT array_agg(sm.major_id) FROM subject_majors sm WHERE sm.subject_id = s.id), '{}')::uuid[] AS major_ids,
       COALESCE((SELECT array_agg(sc.user_id) FROM subject_correctors sc WHERE sc.subject_id = s.id), '{}')::uuid[] AS corrector_ids
FROM subjects s
WHERE s.id = $1;

-- name: ListGuru :many
SELECT u.id, u.username, u.name
FROM users u
JOIN roles r ON r.id = u.role_id
WHERE r.code = 'guru' AND u.is_active
ORDER BY u.name;

-- name: CreateSubject :one
INSERT INTO subjects (code, name) VALUES ($1, $2) RETURNING *;

-- name: UpdateSubject :exec
UPDATE subjects SET code = $2, name = $3, updated_at = now() WHERE id = $1;

-- name: DeleteSubjects :exec
DELETE FROM subjects WHERE id = ANY($1::uuid[]);

-- name: DeleteSubjectReligions :exec
DELETE FROM subject_religions WHERE subject_id = $1;

-- name: InsertSubjectReligion :exec
INSERT INTO subject_religions (subject_id, religion_id) VALUES ($1, $2) ON CONFLICT DO NOTHING;

-- name: DeleteSubjectMajors :exec
DELETE FROM subject_majors WHERE subject_id = $1;

-- name: InsertSubjectMajor :exec
INSERT INTO subject_majors (subject_id, major_id) VALUES ($1, $2) ON CONFLICT DO NOTHING;

-- name: DeleteSubjectCorrectors :exec
DELETE FROM subject_correctors WHERE subject_id = $1;

-- name: InsertSubjectCorrector :exec
INSERT INTO subject_correctors (subject_id, user_id) VALUES ($1, $2) ON CONFLICT DO NOTHING;

-- name: ListGroups :many
SELECT g.id, g.parent_id, g.name, g.created_at, g.updated_at,
       (SELECT count(*) FROM group_members gm WHERE gm.group_id = g.id) AS member_count
FROM groups g
ORDER BY g.name;

-- name: CreateGroup :one
INSERT INTO groups (parent_id, name) VALUES ($1, $2) RETURNING *;

-- name: UpdateGroup :exec
UPDATE groups SET parent_id = $2, name = $3, updated_at = now() WHERE id = $1;

-- name: LockGroupsForDelete :exec
-- Jadwal dan sub-group baru yang merujuk group ini menunggu kunci (foreign key).
SELECT id FROM groups WHERE id = ANY($1::uuid[]) ORDER BY id FOR UPDATE;

-- name: ListGroupsWithOtherChildren :many
-- Group terpilih yang masih punya sub-group di luar pilihan.
SELECT DISTINCT p.name FROM groups g
JOIN groups p ON p.id = g.parent_id
WHERE p.id = ANY(@ids::uuid[]) AND NOT (g.id = ANY(@ids::uuid[]))
ORDER BY p.name;

-- name: ListGroupOpenSchedules :many
-- Jadwal yang memakai group ini dan belum lewat atau masih dikerjakan.
SELECT DISTINCT s.name FROM exam_schedule_groups sg
JOIN exam_schedules s ON s.id = sg.schedule_id
WHERE sg.group_id = ANY(@ids::uuid[])
  AND (s.exam_date >= @today::date
       OR EXISTS (SELECT 1 FROM exam_attempts a WHERE a.schedule_id = s.id
                  AND a.status IN ('in_progress', 'paused', 'transition', 'blocked')))
ORDER BY s.name;

-- name: DeleteGroups :exec
DELETE FROM groups WHERE id = ANY($1::uuid[]);

-- name: ListGroupMembers :many
SELECT s.id, s.exam_no, s.name, m.name AS major_name
FROM group_members gm
JOIN students s ON s.id = gm.student_id
LEFT JOIN majors m ON m.id = s.major_id
WHERE gm.group_id = $1
ORDER BY s.name;

-- name: AddGroupMember :exec
INSERT INTO group_members (group_id, student_id) VALUES ($1, $2) ON CONFLICT DO NOTHING;

-- name: RemoveGroupMembers :exec
DELETE FROM group_members WHERE group_id = $1 AND student_id = ANY($2::uuid[]);
