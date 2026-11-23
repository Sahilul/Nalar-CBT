-- +goose Up
CREATE TABLE religions (
    id         smallserial PRIMARY KEY,
    code       text NOT NULL UNIQUE,
    name       text NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE majors (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    code       text NOT NULL UNIQUE,
    name       text NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE subjects (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    code       text NOT NULL UNIQUE,
    name       text NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);

-- Matpel berlaku untuk agama tertentu (kosong = semua agama).
CREATE TABLE subject_religions (
    subject_id uuid NOT NULL REFERENCES subjects (id) ON DELETE CASCADE,
    religion_id smallint NOT NULL REFERENCES religions (id) ON DELETE CASCADE,
    PRIMARY KEY (subject_id, religion_id)
);

-- Matpel berlaku untuk jurusan tertentu (kosong = semua jurusan).
CREATE TABLE subject_majors (
    subject_id uuid NOT NULL REFERENCES subjects (id) ON DELETE CASCADE,
    major_id   uuid NOT NULL REFERENCES majors (id) ON DELETE CASCADE,
    PRIMARY KEY (subject_id, major_id)
);

-- Tim pengoreksi esai per matpel.
CREATE TABLE subject_correctors (
    subject_id uuid NOT NULL REFERENCES subjects (id) ON DELETE CASCADE,
    user_id    uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    PRIMARY KEY (subject_id, user_id)
);

CREATE TABLE groups (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    parent_id  uuid REFERENCES groups (id) ON DELETE CASCADE,
    name       text NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX groups_parent_idx ON groups (parent_id);

CREATE TABLE students (
    id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    exam_no       text NOT NULL UNIQUE,
    name          text NOT NULL,
    major_id      uuid REFERENCES majors (id) ON DELETE SET NULL,
    religion_id   smallint REFERENCES religions (id) ON DELETE SET NULL,
    password_hash text NOT NULL,
    is_active     boolean NOT NULL DEFAULT true,
    photo_path    text NOT NULL DEFAULT '',
    created_at    timestamptz NOT NULL DEFAULT now(),
    updated_at    timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX students_name_idx ON students (name);
CREATE INDEX students_major_idx ON students (major_id);

CREATE TABLE group_members (
    group_id   uuid NOT NULL REFERENCES groups (id) ON DELETE CASCADE,
    student_id uuid NOT NULL REFERENCES students (id) ON DELETE CASCADE,
    PRIMARY KEY (group_id, student_id)
);

CREATE INDEX group_members_student_idx ON group_members (student_id);

-- +goose Down
DROP TABLE IF EXISTS group_members;
DROP TABLE IF EXISTS students;
DROP TABLE IF EXISTS groups;
DROP TABLE IF EXISTS subject_correctors;
DROP TABLE IF EXISTS subject_majors;
DROP TABLE IF EXISTS subject_religions;
DROP TABLE IF EXISTS subjects;
DROP TABLE IF EXISTS majors;
DROP TABLE IF EXISTS religions;
