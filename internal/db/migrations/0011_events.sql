-- +goose Up
-- +goose StatementBegin
-- Event ujian: wadah untuk ruang, sesi, dan jadwal.
CREATE TABLE events (
    id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    code        text NOT NULL UNIQUE,
    name        text NOT NULL,
    description text NOT NULL DEFAULT '',
    starts_on   date,
    ends_on     date,
    is_active   boolean NOT NULL DEFAULT true,
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX events_active_idx ON events (is_active, starts_on DESC);

-- Ruang ujian milik event.
CREATE TABLE event_rooms (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    event_id   uuid NOT NULL REFERENCES events (id) ON DELETE CASCADE,
    name       text NOT NULL,
    capacity   integer NOT NULL DEFAULT 0,
    location   text NOT NULL DEFAULT '',
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (event_id, name)
);

-- Anggota ruang: peserta yang ditempatkan di ruang.
CREATE TABLE event_room_members (
    room_id     uuid NOT NULL REFERENCES event_rooms (id) ON DELETE CASCADE,
    student_id  uuid NOT NULL REFERENCES students (id) ON DELETE CASCADE,
    seat_no     integer NOT NULL DEFAULT 0,
    created_at  timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (room_id, student_id)
);

CREATE INDEX event_room_members_student_idx ON event_room_members (student_id);

-- Sesi ujian: rentang waktu per sesi dalam satu event.
CREATE TABLE event_sessions (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    event_id   uuid NOT NULL REFERENCES events (id) ON DELETE CASCADE,
    name       text NOT NULL,
    starts_at  timestamptz NOT NULL,
    ends_at    timestamptz NOT NULL,
    is_default boolean NOT NULL DEFAULT false,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (event_id, name),
    CHECK (ends_at > starts_at)
);

CREATE INDEX event_sessions_event_idx ON event_sessions (event_id, starts_at);

-- Jadwal ujian: satu jadwal memakai satu atau lebih bank soal sebagai part.
CREATE TABLE exam_schedules (
    id             uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    event_id       uuid NOT NULL REFERENCES events (id) ON DELETE CASCADE,
    session_id     uuid REFERENCES event_sessions (id) ON DELETE SET NULL,
    room_id        uuid REFERENCES event_rooms (id) ON DELETE SET NULL,
    name           text NOT NULL,
    duration_min   integer NOT NULL DEFAULT 60 CHECK (duration_min > 0),
    min_submit_min integer NOT NULL DEFAULT 0 CHECK (min_submit_min >= 0),
    shuffle_questions boolean NOT NULL DEFAULT false,
    shuffle_options   boolean NOT NULL DEFAULT false,
    show_result    boolean NOT NULL DEFAULT false,
    token          text NOT NULL DEFAULT '',
    token_expires_at timestamptz,
    target_group_id  uuid REFERENCES groups (id) ON DELETE SET NULL,
    is_active      boolean NOT NULL DEFAULT true,
    created_at     timestamptz NOT NULL DEFAULT now(),
    updated_at     timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX exam_schedules_event_idx ON exam_schedules (event_id, name);

-- Part jadwal: bank soal beserta bobot dan urutan.
CREATE TABLE exam_schedule_parts (
    schedule_id uuid NOT NULL REFERENCES exam_schedules (id) ON DELETE CASCADE,
    bank_id     uuid NOT NULL REFERENCES question_banks (id) ON DELETE CASCADE,
    position    integer NOT NULL DEFAULT 0,
    weight      numeric(6, 2) NOT NULL DEFAULT 1,
    PRIMARY KEY (schedule_id, bank_id)
);

-- Target peserta jadwal (selain target group).
CREATE TABLE exam_schedule_students (
    schedule_id uuid NOT NULL REFERENCES exam_schedules (id) ON DELETE CASCADE,
    student_id  uuid NOT NULL REFERENCES students (id) ON DELETE CASCADE,
    PRIMARY KEY (schedule_id, student_id)
);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS exam_schedule_students;
DROP TABLE IF EXISTS exam_schedule_parts;
DROP TABLE IF EXISTS exam_schedules;
DROP TABLE IF EXISTS event_sessions;
DROP TABLE IF EXISTS event_room_members;
DROP TABLE IF EXISTS event_rooms;
DROP TABLE IF EXISTS events;
-- +goose StatementEnd
