-- Master sesi ujian (docs/spec/sesi-ulang.md): sif peserta, berlaku untuk
-- semua event.

-- name: ListExamSessions :many
SELECT x.id, x.code, x.name, x.position, x.created_at, x.updated_at,
       (SELECT count(*) FROM students st WHERE st.session_id = x.id) AS student_count
FROM exam_sessions x
WHERE (sqlc.narg('q')::text IS NULL OR x.name ILIKE '%' || sqlc.narg('q')::text || '%' OR x.code ILIKE '%' || sqlc.narg('q')::text || '%')
ORDER BY x.position, x.code
LIMIT $1 OFFSET $2;

-- name: CountExamSessions :one
SELECT count(*) FROM exam_sessions x
WHERE (sqlc.narg('q')::text IS NULL OR x.name ILIKE '%' || sqlc.narg('q')::text || '%' OR x.code ILIKE '%' || sqlc.narg('q')::text || '%');

-- name: GetExamSession :one
SELECT x.id, x.code, x.name, x.position, x.created_at, x.updated_at,
       (SELECT count(*) FROM students st WHERE st.session_id = x.id) AS student_count
FROM exam_sessions x
WHERE x.id = $1;

-- name: CreateExamSession :one
INSERT INTO exam_sessions (code, name, position)
VALUES ($1, $2, COALESCE((SELECT max(position) FROM exam_sessions), 0) + 1)
RETURNING id;

-- name: UpdateExamSession :exec
UPDATE exam_sessions SET code = $2, name = $3, updated_at = now() WHERE id = $1;

-- name: DeleteExamSessions :exec
DELETE FROM exam_sessions WHERE id = ANY($1::uuid[]);

-- name: SessionsInUse :many
-- Sesi yang masih dipakai peserta atau sedang dibuka di jadwal (tidak boleh dihapus).
SELECT x.name,
       (SELECT count(*) FROM students st WHERE st.session_id = x.id)::int AS students,
       (SELECT count(*) FROM exam_schedules sc WHERE sc.open_session_id = x.id)::int AS schedules
FROM exam_sessions x
WHERE x.id = ANY($1::uuid[])
  AND (EXISTS (SELECT 1 FROM students st WHERE st.session_id = x.id)
       OR EXISTS (SELECT 1 FROM exam_schedules sc WHERE sc.open_session_id = x.id))
ORDER BY x.position, x.code;

-- name: FirstExamSession :one
-- Sesi bawaan untuk peserta yang dibuat tanpa sesi (impor versi lama).
SELECT id FROM exam_sessions ORDER BY position, code LIMIT 1;
