-- name: ListEvents :many
SELECT e.id, e.code, e.name, e.description, e.starts_on, e.ends_on, e.is_active,
       e.created_at, e.updated_at,
       (SELECT count(*) FROM event_rooms r WHERE r.event_id = e.id) AS room_count,
       (SELECT count(*) FROM event_sessions s WHERE s.event_id = e.id) AS session_count,
       (SELECT count(*) FROM exam_schedules sc WHERE sc.event_id = e.id) AS schedule_count
FROM events e
WHERE ($1::text = '' OR e.code ILIKE '%' || $1 || '%' OR e.name ILIKE '%' || $1 || '%')
ORDER BY e.starts_on DESC NULLS LAST, e.code;

-- name: GetEvent :one
SELECT e.id, e.code, e.name, e.description, e.starts_on, e.ends_on, e.is_active,
       e.created_at, e.updated_at,
       (SELECT count(*) FROM event_rooms r WHERE r.event_id = e.id) AS room_count,
       (SELECT count(*) FROM event_sessions s WHERE s.event_id = e.id) AS session_count,
       (SELECT count(*) FROM exam_schedules sc WHERE sc.event_id = e.id) AS schedule_count
FROM events e
WHERE e.id = $1;

-- name: CreateEvent :one
INSERT INTO events (code, name, description, starts_on, ends_on, is_active)
VALUES ($1, $2, $3, $4, $5, $6)
RETURNING *;

-- name: UpdateEvent :exec
UPDATE events
SET code = $2, name = $3, description = $4, starts_on = $5, ends_on = $6,
    is_active = $7, updated_at = now()
WHERE id = $1;

-- name: DeleteEvents :exec
DELETE FROM events WHERE id = ANY($1::uuid[]);

-- name: ListEventRooms :many
SELECT r.id, r.event_id, r.name, r.capacity, r.location, r.created_at, r.updated_at,
       (SELECT count(*) FROM event_room_members m WHERE m.room_id = r.id) AS member_count
FROM event_rooms r
WHERE r.event_id = $1
ORDER BY r.name;

-- name: GetEventRoom :one
SELECT r.id, r.event_id, r.name, r.capacity, r.location, r.created_at, r.updated_at,
       (SELECT count(*) FROM event_room_members m WHERE m.room_id = r.id) AS member_count
FROM event_rooms r
WHERE r.id = $1;

-- name: CreateEventRoom :one
INSERT INTO event_rooms (event_id, name, capacity, location)
VALUES ($1, $2, $3, $4)
RETURNING *;

-- name: UpdateEventRoom :exec
UPDATE event_rooms
SET name = $2, capacity = $3, location = $4, updated_at = now()
WHERE id = $1;

-- name: DeleteEventRooms :exec
DELETE FROM event_rooms WHERE id = ANY($1::uuid[]);

-- name: ListRoomMembers :many
SELECT m.room_id, m.student_id, m.seat_no, s.exam_no, s.name AS student_name,
       s.major_id, mj.name AS major_name
FROM event_room_members m
JOIN students s ON s.id = m.student_id
LEFT JOIN majors mj ON mj.id = s.major_id
WHERE m.room_id = $1
ORDER BY m.seat_no, s.name;

-- name: AddRoomMembers :exec
INSERT INTO event_room_members (room_id, student_id, seat_no)
SELECT $1, unnest($2::uuid[]), 0
ON CONFLICT (room_id, student_id) DO NOTHING;

-- name: RemoveRoomMembers :exec
DELETE FROM event_room_members
WHERE room_id = $1 AND student_id = ANY($2::uuid[]);

-- name: ListEventSessions :many
SELECT id, event_id, name, starts_at, ends_at, is_default, created_at, updated_at
FROM event_sessions
WHERE event_id = $1
ORDER BY starts_at;

-- name: GetEventSession :one
SELECT id, event_id, name, starts_at, ends_at, is_default, created_at, updated_at
FROM event_sessions
WHERE id = $1;

-- name: CreateEventSession :one
INSERT INTO event_sessions (event_id, name, starts_at, ends_at, is_default)
VALUES ($1, $2, $3, $4, $5)
RETURNING *;

-- name: UpdateEventSession :exec
UPDATE event_sessions
SET name = $2, starts_at = $3, ends_at = $4, is_default = $5, updated_at = now()
WHERE id = $1;

-- name: DeleteEventSessions :exec
DELETE FROM event_sessions WHERE id = ANY($1::uuid[]);

-- name: ClearDefaultSession :exec
UPDATE event_sessions SET is_default = false WHERE event_id = $1;

-- name: ListExamSchedules :many
SELECT sc.id, sc.event_id, sc.session_id, sc.room_id, sc.name, sc.duration_min,
       sc.min_submit_min, sc.shuffle_questions, sc.shuffle_options, sc.show_result,
       sc.target_group_id, sc.is_active,
       sc.transition_sec, sc.allow_void, sc.use_token,
       sc.created_at, sc.updated_at,
       e.name AS event_name,
       COALESCE(s.name, '') AS session_name,
       COALESCE(r.name, '') AS room_name,
       COALESCE(g.name, '') AS group_name,
       (SELECT count(*) FROM exam_schedule_parts p WHERE p.schedule_id = sc.id) AS part_count
FROM exam_schedules sc
JOIN events e ON e.id = sc.event_id
LEFT JOIN event_sessions s ON s.id = sc.session_id
LEFT JOIN event_rooms r ON r.id = sc.room_id
LEFT JOIN groups g ON g.id = sc.target_group_id
WHERE ($1::uuid = '00000000-0000-0000-0000-000000000000'::uuid OR sc.event_id = $1)
ORDER BY e.name, sc.name;

-- name: GetExamSchedule :one
SELECT sc.id, sc.event_id, sc.session_id, sc.room_id, sc.name, sc.duration_min,
       sc.min_submit_min, sc.shuffle_questions, sc.shuffle_options, sc.show_result,
       sc.target_group_id, sc.is_active,
       sc.transition_sec, sc.allow_void, sc.use_token,
       sc.created_at, sc.updated_at,
       e.name AS event_name,
       COALESCE(s.name, '') AS session_name,
       s.starts_at AS session_starts_at, s.ends_at AS session_ends_at,
       COALESCE(r.name, '') AS room_name,
       COALESCE(g.name, '') AS group_name,
       (SELECT count(*) FROM exam_schedule_parts p WHERE p.schedule_id = sc.id) AS part_count
FROM exam_schedules sc
JOIN events e ON e.id = sc.event_id
LEFT JOIN event_sessions s ON s.id = sc.session_id
LEFT JOIN event_rooms r ON r.id = sc.room_id
LEFT JOIN groups g ON g.id = sc.target_group_id
WHERE sc.id = $1;

-- name: CreateExamSchedule :one
INSERT INTO exam_schedules (
    event_id, session_id, room_id, name, duration_min, min_submit_min,
    shuffle_questions, shuffle_options, show_result, target_group_id, is_active,
    transition_sec, allow_void, use_token
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14)
RETURNING *;

-- name: UpdateExamSchedule :exec
UPDATE exam_schedules
SET session_id = $2, room_id = $3, name = $4, duration_min = $5, min_submit_min = $6,
    shuffle_questions = $7, shuffle_options = $8, show_result = $9,
    target_group_id = $10, is_active = $11, transition_sec = $12, allow_void = $13,
    use_token = $14, updated_at = now()
WHERE id = $1;

-- name: TransferExamSchedules :execrows
UPDATE exam_schedules
SET event_id = $2, session_id = $3, room_id = NULL, updated_at = now()
WHERE id = ANY($1::uuid[]);

-- name: ListSchedulesWithWork :many
SELECT DISTINCT s.name
FROM exam_schedules s
JOIN exam_attempts a ON a.schedule_id = s.id
WHERE s.id = ANY($1::uuid[]) AND a.status <> 'not_started'
ORDER BY s.name;

-- name: DeleteExamSchedules :exec
DELETE FROM exam_schedules WHERE id = ANY($1::uuid[]);

-- name: ListScheduleParts :many
SELECT p.schedule_id, p.bank_id, p.position, p.weight,
       b.code AS bank_code, b.name AS bank_name, b.is_locked,
       (SELECT count(*) FROM questions q WHERE q.bank_id = b.id) AS question_count
FROM exam_schedule_parts p
JOIN question_banks b ON b.id = p.bank_id
WHERE p.schedule_id = $1
ORDER BY p.position, b.code;

-- name: ReplaceScheduleParts :exec
DELETE FROM exam_schedule_parts WHERE schedule_id = $1;

-- name: AddSchedulePart :exec
INSERT INTO exam_schedule_parts (schedule_id, bank_id, position, weight)
VALUES ($1, $2, $3, $4)
ON CONFLICT (schedule_id, bank_id) DO UPDATE SET position = $3, weight = $4;

-- name: ListScheduleStudents :many
SELECT ss.schedule_id, ss.student_id, s.exam_no, s.name AS student_name
FROM exam_schedule_students ss
JOIN students s ON s.id = ss.student_id
WHERE ss.schedule_id = $1
ORDER BY s.name;

-- name: ReplaceScheduleStudents :exec
DELETE FROM exam_schedule_students WHERE schedule_id = $1;

-- name: AddScheduleStudent :exec
INSERT INTO exam_schedule_students (schedule_id, student_id)
VALUES ($1, $2)
ON CONFLICT (schedule_id, student_id) DO NOTHING;

-- name: AddScheduleStudents :exec
INSERT INTO exam_schedule_students (schedule_id, student_id)
SELECT $1, unnest($2::uuid[])
ON CONFLICT (schedule_id, student_id) DO NOTHING;

-- name: ListEventParticipants :many
SELECT s.id AS student_id, s.exam_no, s.name AS student_name,
       COALESCE(mj.name, '') AS major_name,
       COALESCE(r.name, '') AS room_name,
       COALESCE(ss.name, '') AS session_name,
       COALESCE(m.seat_no, 0)::int AS seat_no
FROM event_room_members m
JOIN event_rooms r ON r.id = m.room_id
JOIN students s ON s.id = m.student_id
LEFT JOIN majors mj ON mj.id = s.major_id
LEFT JOIN event_sessions ss ON ss.event_id = r.event_id AND ss.is_default
WHERE r.event_id = $1
  AND ($2::uuid = '00000000-0000-0000-0000-000000000000'::uuid OR r.id = $2)
ORDER BY r.name, m.seat_no, s.name;


-- name: ListRunningScheduleIDs :many
-- Jadwal yang sedang berlangsung: aktif, event mencakup hari ini, jam sesi
-- sedang berjalan (atau tanpa sesi), ditambah jadwal yang masih punya
-- peserta mengerjakan.
SELECT sc.id, sc.name, e.name AS event_name, COALESCE(s.name, '')::text AS session_name
FROM exam_schedules sc
JOIN events e ON e.id = sc.event_id
LEFT JOIN event_sessions s ON s.id = sc.session_id
WHERE (sc.is_active
       AND (e.starts_on IS NULL OR e.starts_on <= CURRENT_DATE)
       AND (e.ends_on IS NULL OR e.ends_on >= CURRENT_DATE)
       AND (sc.session_id IS NULL OR now() BETWEEN s.starts_at AND s.ends_at))
   OR EXISTS (SELECT 1 FROM exam_attempts a
              WHERE a.schedule_id = sc.id AND a.status IN ('in_progress', 'paused', 'transition', 'blocked'))
ORDER BY sc.name, e.name;
