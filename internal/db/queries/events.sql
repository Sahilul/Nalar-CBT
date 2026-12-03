-- name: ListEvents :many
SELECT e.id, e.code, e.name, e.description, e.starts_on, e.ends_on, e.is_active,
       e.created_at, e.updated_at,
       (SELECT count(*) FROM event_rooms r WHERE r.event_id = e.id) AS room_count,
       (SELECT count(*) FROM exam_schedules sc WHERE sc.event_id = e.id) AS schedule_count
FROM events e
WHERE ($1::text = '' OR e.code ILIKE '%' || $1 || '%' OR e.name ILIKE '%' || $1 || '%')
ORDER BY e.starts_on DESC NULLS LAST, e.code;

-- name: GetEvent :one
SELECT e.id, e.code, e.name, e.description, e.starts_on, e.ends_on, e.is_active,
       e.created_at, e.updated_at,
       (SELECT count(*) FROM event_rooms r WHERE r.event_id = e.id) AS room_count,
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

-- name: OpenScheduleSession :execrows
-- open_session_id NULL berarti jadwal ditutup.
UPDATE exam_schedules SET open_session_id = $2, updated_at = now()
WHERE id = $1;

-- name: ListExamSchedules :many
-- is_active berarti jadwal sedang membuka satu sesi.
SELECT sc.id, sc.event_id, sc.open_session_id, sc.exam_date, sc.room_id, sc.name, sc.duration_min,
       sc.min_submit_min, sc.shuffle_questions, sc.shuffle_options, sc.show_result,
       sc.start_time, (sc.open_session_id IS NOT NULL)::boolean AS is_active,
       sc.transition_sec, sc.allow_void, sc.use_token,
       sc.created_at, sc.updated_at,
       e.name AS event_name,
       COALESCE(s.name, '') AS session_name,
       COALESCE(r.name, '') AS room_name,
       COALESCE((SELECT string_agg(g.name, ', ' ORDER BY g.name) FROM exam_schedule_groups sg
                 JOIN groups g ON g.id = sg.group_id WHERE sg.schedule_id = sc.id), '')::text AS group_name,
       (SELECT count(*) FROM exam_schedule_parts p WHERE p.schedule_id = sc.id) AS part_count,
       COALESCE((SELECT b.code FROM exam_schedule_parts p JOIN question_banks b ON b.id = p.bank_id
                 WHERE p.schedule_id = sc.id ORDER BY p.position LIMIT 1), '')::text AS bank_code
FROM exam_schedules sc
JOIN events e ON e.id = sc.event_id
LEFT JOIN exam_sessions s ON s.id = sc.open_session_id
LEFT JOIN event_rooms r ON r.id = sc.room_id
WHERE ($1::uuid = '00000000-0000-0000-0000-000000000000'::uuid OR sc.event_id = $1)
ORDER BY sc.exam_date NULLS LAST, sc.start_time, e.name, sc.name;

-- name: GetExamSchedule :one
SELECT sc.id, sc.event_id, sc.open_session_id, sc.exam_date, sc.room_id, sc.name, sc.duration_min,
       sc.min_submit_min, sc.shuffle_questions, sc.shuffle_options, sc.show_result,
       sc.start_time, (sc.open_session_id IS NOT NULL)::boolean AS is_active,
       sc.transition_sec, sc.allow_void, sc.use_token,
       sc.created_at, sc.updated_at,
       e.name AS event_name, e.starts_on AS event_starts_on, e.ends_on AS event_ends_on,
       COALESCE(s.name, '') AS session_name,
       COALESCE(r.name, '') AS room_name,
       COALESCE((SELECT string_agg(g.name, ', ' ORDER BY g.name) FROM exam_schedule_groups sg
                 JOIN groups g ON g.id = sg.group_id WHERE sg.schedule_id = sc.id), '')::text AS group_name,
       (SELECT count(*) FROM exam_schedule_parts p WHERE p.schedule_id = sc.id) AS part_count
FROM exam_schedules sc
JOIN events e ON e.id = sc.event_id
LEFT JOIN exam_sessions s ON s.id = sc.open_session_id
LEFT JOIN event_rooms r ON r.id = sc.room_id
WHERE sc.id = $1;

-- name: CreateExamSchedule :one
INSERT INTO exam_schedules (
    event_id, exam_date, room_id, name, duration_min, min_submit_min,
    shuffle_questions, shuffle_options, show_result, start_time,
    transition_sec, allow_void, use_token
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13)
RETURNING id;

-- name: UpdateExamSchedule :exec
UPDATE exam_schedules
SET exam_date = $2, room_id = $3, name = $4, duration_min = $5, min_submit_min = $6,
    shuffle_questions = $7, shuffle_options = $8, show_result = $9,
    start_time = $10, transition_sec = $11, allow_void = $12,
    use_token = $13, updated_at = now()
WHERE id = $1;

-- name: TransferExamSchedules :execrows
-- Ruang milik event asal, jadi dikosongkan. Sesi berlaku untuk semua event.
UPDATE exam_schedules
SET event_id = $2, room_id = NULL, updated_at = now()
WHERE id = ANY($1::uuid[]);

-- name: ListSchedulesWithWork :many
SELECT DISTINCT s.name
FROM exam_schedules s
JOIN exam_attempts a ON a.schedule_id = s.id
WHERE s.id = ANY($1::uuid[]) AND a.status <> 'not_started'
ORDER BY s.name;

-- name: DeleteExamSchedules :exec
DELETE FROM exam_schedules WHERE id = ANY($1::uuid[]);

-- name: LockSchedulesForChange :exec
-- Mengunci jadwal (menurut id atau event) selama cek "sudah dikerjakan"
-- lalu ubah/hapus: attempt baru menunggu kunci ini (foreign key).
SELECT id FROM exam_schedules
WHERE id = ANY(@ids::uuid[]) OR event_id = ANY(@event_ids::uuid[])
ORDER BY id
FOR UPDATE;

-- name: LockScheduleAttemptsForChange :exec
-- Pasangan LockSchedulesForChange: attempt yang sudah ada tidak bisa
-- berganti status (mis. mulai) sampai transaksi selesai.
SELECT a.id FROM exam_attempts a
JOIN exam_schedules s ON s.id = a.schedule_id
WHERE s.id = ANY(@ids::uuid[]) OR s.event_id = ANY(@event_ids::uuid[])
ORDER BY a.id
FOR UPDATE OF a;

-- name: DeleteIdleSchedules :execrows
-- Menghapus jadwal hanya bila tidak satu pun sudah dikerjakan peserta.
DELETE FROM exam_schedules
WHERE id = ANY($1::uuid[])
  AND NOT EXISTS (
    SELECT 1 FROM exam_attempts a
    WHERE a.schedule_id = ANY($1::uuid[]) AND a.status <> 'not_started'
  );

-- name: ListEventSchedulesWithWork :many
SELECT DISTINCT s.name
FROM exam_schedules s
JOIN exam_attempts a ON a.schedule_id = s.id
WHERE s.event_id = ANY($1::uuid[]) AND a.status <> 'not_started'
ORDER BY s.name;

-- name: DeleteIdleEvents :execrows
-- Menghapus event hanya bila tidak ada jadwalnya yang sudah dikerjakan.
DELETE FROM events
WHERE id = ANY($1::uuid[])
  AND NOT EXISTS (
    SELECT 1 FROM exam_schedules s
    JOIN exam_attempts a ON a.schedule_id = s.id
    WHERE s.event_id = ANY($1::uuid[]) AND a.status <> 'not_started'
  );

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

-- name: ListScheduleGroups :many
SELECT sg.group_id, g.name
FROM exam_schedule_groups sg
JOIN groups g ON g.id = sg.group_id
WHERE sg.schedule_id = $1
ORDER BY g.name;

-- name: ReplaceScheduleGroups :exec
DELETE FROM exam_schedule_groups WHERE schedule_id = $1;

-- name: AddScheduleGroups :exec
INSERT INTO exam_schedule_groups (schedule_id, group_id)
SELECT $1, unnest($2::uuid[])
ON CONFLICT (schedule_id, group_id) DO NOTHING;

-- name: ListEventParticipants :many
-- Anggota ruang event beserta sesi peserta. session_id kosong (uuid nol)
-- berarti semua sesi.
SELECT s.id AS student_id, s.exam_no, s.name AS student_name,
       COALESCE(mj.name, '') AS major_name,
       COALESCE(r.name, '') AS room_name,
       COALESCE(ss.name, '') AS session_name,
       COALESCE(m.seat_no, 0)::int AS seat_no
FROM event_room_members m
JOIN event_rooms r ON r.id = m.room_id
JOIN students s ON s.id = m.student_id
LEFT JOIN majors mj ON mj.id = s.major_id
LEFT JOIN exam_sessions ss ON ss.id = s.session_id
WHERE r.event_id = sqlc.arg(event_id)::uuid
  AND (sqlc.arg(room_id)::uuid = '00000000-0000-0000-0000-000000000000'::uuid OR r.id = sqlc.arg(room_id)::uuid)
  AND (sqlc.arg(session_id)::uuid = '00000000-0000-0000-0000-000000000000'::uuid OR ss.id = sqlc.arg(session_id)::uuid)
ORDER BY r.name, m.seat_no, s.name;


-- name: ListRunningScheduleIDs :many
-- Jadwal yang sedang berlangsung: membuka satu sesi dan tanggal ujiannya
-- hari ini (tanggal lokal dari aplikasi), ditambah jadwal yang masih punya
-- peserta mengerjakan.
SELECT sc.id, sc.name, e.name AS event_name, COALESCE(s.name, '')::text AS session_name
FROM exam_schedules sc
JOIN events e ON e.id = sc.event_id
LEFT JOIN exam_sessions s ON s.id = sc.open_session_id
WHERE (sc.open_session_id IS NOT NULL AND (sc.exam_date IS NULL OR sc.exam_date = sqlc.arg(today)::date))
   OR EXISTS (SELECT 1 FROM exam_attempts a
              WHERE a.schedule_id = sc.id AND a.status IN ('in_progress', 'paused', 'transition', 'blocked'))
ORDER BY sc.name, e.name;

-- name: ListTodaySchedulesForOpen :many
-- Jadwal dengan tanggal ujian hari ini, untuk aksi "Buka sesi untuk semua
-- jadwal hari ini" di Monitor.
SELECT sc.id, sc.name, sc.event_id FROM exam_schedules sc
WHERE sc.exam_date = sqlc.arg(today)::date
ORDER BY sc.name;
