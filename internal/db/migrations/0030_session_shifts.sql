-- Sesi menjadi sif peserta di dalam event (docs/spec/sesi-ulang.md).
-- Sesi tidak lagi punya tanggal; jadwal punya tanggal ujian dan sesi yang
-- sedang dibuka (menggantikan is_active). Jam lama dibaca di zona
-- Asia/Jakarta, zona bawaan aplikasi.

-- +goose Up
-- +goose StatementBegin
ALTER TABLE event_sessions
    ADD COLUMN position   integer NOT NULL DEFAULT 0,
    ADD COLUMN start_time time,
    ADD COLUMN end_time   time;

UPDATE event_sessions SET
    start_time = date_trunc('minute', starts_at AT TIME ZONE 'Asia/Jakarta')::time,
    end_time   = date_trunc('minute', ends_at AT TIME ZONE 'Asia/Jakarta')::time;

UPDATE event_sessions s SET position = x.rn
FROM (SELECT id, row_number() OVER (PARTITION BY event_id ORDER BY starts_at, name) AS rn
      FROM event_sessions) x
WHERE x.id = s.id;

ALTER TABLE exam_schedules
    ADD COLUMN exam_date       date,
    ADD COLUMN open_session_id uuid REFERENCES event_sessions (id) ON DELETE RESTRICT;

UPDATE exam_schedules sc SET exam_date = COALESCE(
    (SELECT (s.starts_at AT TIME ZONE 'Asia/Jakarta')::date FROM event_sessions s WHERE s.id = sc.session_id),
    (SELECT e.starts_on FROM events e WHERE e.id = sc.event_id));

UPDATE exam_schedules SET open_session_id = session_id
WHERE is_active AND session_id IS NOT NULL;

ALTER TABLE event_sessions DROP COLUMN starts_at, DROP COLUMN ends_at;
CREATE INDEX event_sessions_event_idx ON event_sessions (event_id, position);

-- Setiap event punya minimal satu sesi.
INSERT INTO event_sessions (event_id, name, position, is_default)
SELECT e.id, 'Sesi 1', 1, true
FROM events e
WHERE NOT EXISTS (SELECT 1 FROM event_sessions s WHERE s.event_id = e.id);

-- Tepat satu sesi utama per event: sisakan yang paling awal.
UPDATE event_sessions SET is_default = false
WHERE is_default AND id NOT IN (
    SELECT DISTINCT ON (event_id) id FROM event_sessions WHERE is_default ORDER BY event_id, position);
UPDATE event_sessions s SET is_default = true
WHERE s.id IN (SELECT DISTINCT ON (event_id) id FROM event_sessions ORDER BY event_id, position)
  AND NOT EXISTS (SELECT 1 FROM event_sessions d WHERE d.event_id = s.event_id AND d.is_default);
CREATE UNIQUE INDEX event_sessions_one_default ON event_sessions (event_id) WHERE is_default;

-- Jadwal aktif tanpa sesi dulu bisa dimulai kapan saja; padanannya
-- sekarang adalah sesi utama yang dibuka.
UPDATE exam_schedules sc SET open_session_id = s.id
FROM event_sessions s
WHERE sc.is_active AND sc.session_id IS NULL AND s.event_id = sc.event_id AND s.is_default;

ALTER TABLE exam_schedules DROP COLUMN session_id, DROP COLUMN is_active;
CREATE INDEX exam_schedules_open_idx ON exam_schedules (exam_date) WHERE open_session_id IS NOT NULL;

-- Penempatan peserta: satu sesi per peserta per event. Peserta tanpa
-- penempatan mengikuti sesi utama event.
CREATE TABLE event_session_members (
    event_id   uuid NOT NULL REFERENCES events (id) ON DELETE CASCADE,
    student_id uuid NOT NULL REFERENCES students (id) ON DELETE CASCADE,
    session_id uuid NOT NULL REFERENCES event_sessions (id) ON DELETE CASCADE,
    PRIMARY KEY (event_id, student_id)
);
CREATE INDEX event_session_members_session_idx ON event_session_members (session_id);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS event_session_members;
DROP INDEX IF EXISTS exam_schedules_open_idx;
DROP INDEX IF EXISTS event_sessions_one_default;
DROP INDEX IF EXISTS event_sessions_event_idx;

ALTER TABLE event_sessions
    ADD COLUMN starts_at timestamptz,
    ADD COLUMN ends_at   timestamptz;
UPDATE event_sessions s SET
    starts_at = ((COALESCE(e.starts_on, CURRENT_DATE) + COALESCE(s.start_time, '07:00')) AT TIME ZONE 'Asia/Jakarta'),
    ends_at   = ((COALESCE(e.starts_on, CURRENT_DATE) + COALESCE(s.end_time, '23:59')) AT TIME ZONE 'Asia/Jakarta')
FROM events e WHERE e.id = s.event_id;
UPDATE event_sessions SET ends_at = starts_at + interval '1 hour' WHERE ends_at <= starts_at;
ALTER TABLE event_sessions
    ALTER COLUMN starts_at SET NOT NULL,
    ALTER COLUMN ends_at SET NOT NULL,
    ADD CONSTRAINT event_sessions_check CHECK (ends_at > starts_at),
    DROP COLUMN position, DROP COLUMN start_time, DROP COLUMN end_time;
CREATE INDEX event_sessions_event_idx ON event_sessions (event_id, starts_at);

ALTER TABLE exam_schedules
    ADD COLUMN session_id uuid REFERENCES event_sessions (id) ON DELETE SET NULL,
    ADD COLUMN is_active  boolean NOT NULL DEFAULT false;
UPDATE exam_schedules SET session_id = open_session_id, is_active = open_session_id IS NOT NULL;
ALTER TABLE exam_schedules DROP COLUMN open_session_id, DROP COLUMN exam_date;
-- +goose StatementEnd
