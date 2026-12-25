-- name: ListDevices :many
SELECT d.id, d.student_id, s.exam_no, s.name AS student_name,
       d.device_id, d.os, d.name, d.ip, d.blur_count, d.verified,
       d.verified_at, d.last_seen_at
FROM devices d
JOIN students s ON s.id = d.student_id
WHERE (sqlc.narg('q')::text IS NULL OR s.name ILIKE '%' || sqlc.narg('q')::text || '%' OR s.exam_no ILIKE '%' || sqlc.narg('q')::text || '%')
  AND (sqlc.narg('verified')::boolean IS NULL OR d.verified = sqlc.narg('verified')::boolean)
ORDER BY d.last_seen_at DESC, d.id
LIMIT $1 OFFSET $2;

-- name: CountDevices :one
SELECT count(*)::bigint FROM devices d
JOIN students s ON s.id = d.student_id
WHERE (sqlc.narg('q')::text IS NULL OR s.name ILIKE '%' || sqlc.narg('q')::text || '%' OR s.exam_no ILIKE '%' || sqlc.narg('q')::text || '%')
  AND (sqlc.narg('verified')::boolean IS NULL OR d.verified = sqlc.narg('verified')::boolean);

-- name: GetDeviceByStudentDevice :one
SELECT * FROM devices WHERE student_id = $1 AND device_id = $2;

-- name: UpsertDevice :one
INSERT INTO devices (student_id, device_id, os, name, ip, last_seen_at)
VALUES ($1, $2, $3, $4, $5, now())
ON CONFLICT (student_id, device_id) DO UPDATE
SET os = EXCLUDED.os,
    name = EXCLUDED.name,
    ip = EXCLUDED.ip,
    last_seen_at = now(),
    updated_at = now()
RETURNING *;

-- name: SetDeviceVerified :exec
UPDATE devices
SET verified = $2,
    verified_at = CASE WHEN $2 THEN now() ELSE NULL END,
    verified_by = $3,
    updated_at = now()
WHERE id = $1;

-- name: DeleteDevice :exec
DELETE FROM devices WHERE id = $1;

-- name: IncrementDeviceBlur :exec
UPDATE devices
SET blur_count = blur_count + 1, updated_at = now()
WHERE student_id = $1 AND device_id = $2;
