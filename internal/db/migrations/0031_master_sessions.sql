-- Sesi menjadi data master (Master > Sesi): kode dan nama, berlaku untuk
-- semua event. Setiap peserta punya satu sesi; jadwal membuka satu sesi
-- master. Sesi per event dan penempatannya (0030) dihapus. Sesi lama
-- digabung menurut nama.

-- +goose Up
-- +goose StatementBegin
CREATE TABLE exam_sessions (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    code       text NOT NULL UNIQUE,
    name       text NOT NULL,
    position   integer NOT NULL DEFAULT 0,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);

INSERT INTO exam_sessions (code, name, position)
SELECT x.rn::text, x.name, x.rn
FROM (SELECT name, row_number() OVER (ORDER BY min(position), name) AS rn
      FROM event_sessions GROUP BY name) x;

INSERT INTO exam_sessions (code, name, position)
SELECT '1', 'Sesi 1', 1
WHERE NOT EXISTS (SELECT 1 FROM exam_sessions);

ALTER TABLE students ADD COLUMN session_id uuid REFERENCES exam_sessions (id) ON DELETE RESTRICT;
CREATE INDEX students_session_idx ON students (session_id);

-- Penempatan lama (bila ada), selebihnya sesi master pertama.
UPDATE students st SET session_id = m.sid
FROM (SELECT DISTINCT ON (sm.student_id) sm.student_id, xs.id AS sid
      FROM event_session_members sm
      JOIN event_sessions es ON es.id = sm.session_id
      JOIN exam_sessions xs ON xs.name = es.name
      ORDER BY sm.student_id, es.position) m
WHERE m.student_id = st.id;
UPDATE students SET session_id = (SELECT id FROM exam_sessions ORDER BY position, code LIMIT 1)
WHERE session_id IS NULL;

ALTER TABLE exam_schedules DROP CONSTRAINT exam_schedules_open_session_id_fkey;
UPDATE exam_schedules sc SET open_session_id = xs.id
FROM event_sessions es JOIN exam_sessions xs ON xs.name = es.name
WHERE es.id = sc.open_session_id;
ALTER TABLE exam_schedules ADD CONSTRAINT exam_schedules_open_session_id_fkey
    FOREIGN KEY (open_session_id) REFERENCES exam_sessions (id) ON DELETE RESTRICT;

ALTER TABLE exam_attempts DROP CONSTRAINT exam_attempts_session_id_fkey;
UPDATE exam_attempts a SET session_id = xs.id
FROM event_sessions es JOIN exam_sessions xs ON xs.name = es.name
WHERE es.id = a.session_id;
UPDATE exam_attempts SET session_id = NULL
WHERE session_id IS NOT NULL AND session_id NOT IN (SELECT id FROM exam_sessions);
ALTER TABLE exam_attempts ADD CONSTRAINT exam_attempts_session_id_fkey
    FOREIGN KEY (session_id) REFERENCES exam_sessions (id) ON DELETE SET NULL;

DROP TABLE event_session_members;
DROP TABLE event_sessions;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
CREATE TABLE event_sessions (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    event_id   uuid NOT NULL REFERENCES events (id) ON DELETE CASCADE,
    name       text NOT NULL,
    position   integer NOT NULL DEFAULT 0,
    start_time time,
    end_time   time,
    is_default boolean NOT NULL DEFAULT false,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (event_id, name)
);
CREATE INDEX event_sessions_event_idx ON event_sessions (event_id, position);
CREATE UNIQUE INDEX event_sessions_one_default ON event_sessions (event_id) WHERE is_default;

-- Setiap event mendapat salinan semua sesi master; sesi pertama menjadi utama.
-- Nama sesi master boleh kembar (kode yang unik), sedangkan nama sesi event
-- unik per event, jadi sesi bernama sama digabung menjadi satu.
INSERT INTO event_sessions (event_id, name, position, is_default)
SELECT e.id, xs.name, xs.position,
       xs.name = (SELECT name FROM exam_sessions ORDER BY position, code LIMIT 1)
FROM events e
CROSS JOIN (SELECT name, min(position) AS position FROM exam_sessions GROUP BY name) xs;

CREATE TABLE event_session_members (
    event_id   uuid NOT NULL REFERENCES events (id) ON DELETE CASCADE,
    student_id uuid NOT NULL REFERENCES students (id) ON DELETE CASCADE,
    session_id uuid NOT NULL REFERENCES event_sessions (id) ON DELETE CASCADE,
    PRIMARY KEY (event_id, student_id)
);
CREATE INDEX event_session_members_session_idx ON event_session_members (session_id);

ALTER TABLE exam_schedules DROP CONSTRAINT exam_schedules_open_session_id_fkey;
UPDATE exam_schedules sc SET open_session_id = es.id
FROM exam_sessions xs JOIN event_sessions es ON es.name = xs.name
WHERE xs.id = sc.open_session_id AND es.event_id = sc.event_id;
ALTER TABLE exam_schedules ADD CONSTRAINT exam_schedules_open_session_id_fkey
    FOREIGN KEY (open_session_id) REFERENCES event_sessions (id) ON DELETE RESTRICT;

ALTER TABLE exam_attempts DROP CONSTRAINT exam_attempts_session_id_fkey;
UPDATE exam_attempts a SET session_id = es.id
FROM exam_schedules sc, exam_sessions xs, event_sessions es
WHERE sc.id = a.schedule_id AND xs.id = a.session_id AND es.name = xs.name AND es.event_id = sc.event_id;
UPDATE exam_attempts SET session_id = NULL
WHERE session_id IS NOT NULL AND session_id NOT IN (SELECT id FROM event_sessions);
ALTER TABLE exam_attempts ADD CONSTRAINT exam_attempts_session_id_fkey
    FOREIGN KEY (session_id) REFERENCES event_sessions (id) ON DELETE SET NULL;

ALTER TABLE students DROP COLUMN session_id;
DROP TABLE exam_sessions;
-- +goose StatementEnd
