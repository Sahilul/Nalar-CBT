-- +goose Up
-- +goose StatementBegin
CREATE TABLE blueprints (
    id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    code        text NOT NULL UNIQUE,
    name        text NOT NULL,
    subject_id  uuid REFERENCES subjects (id) ON DELETE SET NULL,
    description text NOT NULL DEFAULT '',
    is_active   boolean NOT NULL DEFAULT true,
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE blueprint_items (
    id             uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    blueprint_id   uuid NOT NULL REFERENCES blueprints (id) ON DELETE CASCADE,
    code           text NOT NULL,
    name           text NOT NULL,
    question_type  smallint NOT NULL CHECK (question_type BETWEEN 1 AND 16),
    question_count integer NOT NULL DEFAULT 1 CHECK (question_count >= 0),
    point          numeric(6, 2) NOT NULL DEFAULT 1,
    wrong_point    numeric(6, 2) NOT NULL DEFAULT 0,
    part           smallint NOT NULL DEFAULT 1 CHECK (part >= 1),
    sequence       integer NOT NULL DEFAULT 0,
    created_at     timestamptz NOT NULL DEFAULT now(),
    updated_at     timestamptz NOT NULL DEFAULT now(),
    UNIQUE (blueprint_id, code)
);

CREATE INDEX blueprint_items_blueprint_idx ON blueprint_items (blueprint_id, sequence);
CREATE INDEX blueprints_subject_idx ON blueprints (subject_id);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS blueprint_items;
DROP TABLE IF EXISTS blueprints;
-- +goose StatementEnd
