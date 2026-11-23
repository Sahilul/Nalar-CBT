-- +goose Up
-- +goose StatementBegin
CREATE TABLE devices (
    id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    student_id      uuid NOT NULL REFERENCES students(id) ON DELETE CASCADE,
    device_id       text NOT NULL,
    os              text NOT NULL DEFAULT '',
    name            text NOT NULL DEFAULT '',
    ip              text NOT NULL DEFAULT '',
    blur_count      integer NOT NULL DEFAULT 0,
    verified        boolean NOT NULL DEFAULT false,
    verified_at     timestamptz,
    verified_by     uuid REFERENCES users(id) ON DELETE SET NULL,
    last_seen_at    timestamptz NOT NULL DEFAULT now(),
    created_at      timestamptz NOT NULL DEFAULT now(),
    updated_at      timestamptz NOT NULL DEFAULT now(),
    UNIQUE (student_id, device_id)
);

CREATE INDEX devices_student_idx ON devices (student_id);
CREATE INDEX devices_verified_idx ON devices (verified);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS devices;
-- +goose StatementEnd
