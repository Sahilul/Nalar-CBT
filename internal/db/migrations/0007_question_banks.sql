-- +goose Up
-- +goose StatementBegin
CREATE TABLE question_banks (
    id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    code        text NOT NULL UNIQUE,
    name        text NOT NULL,
    subject_id  uuid NOT NULL REFERENCES subjects (id) ON DELETE RESTRICT,
    author_id   uuid NOT NULL REFERENCES users (id) ON DELETE RESTRICT,
    sequence    integer NOT NULL DEFAULT 0,
    is_locked   boolean NOT NULL DEFAULT false,
    description text NOT NULL DEFAULT '',
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE question_bank_blueprint_limits (
    id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    bank_id       uuid NOT NULL REFERENCES question_banks (id) ON DELETE CASCADE,
    question_type smallint NOT NULL CHECK (question_type BETWEEN 1 AND 16),
    max_questions integer NOT NULL DEFAULT 0 CHECK (max_questions >= 0),
    weight        numeric(6, 2) NOT NULL DEFAULT 0 CHECK (weight >= 0),
    UNIQUE (bank_id, question_type)
);

CREATE INDEX question_banks_subject_idx ON question_banks (subject_id);
CREATE INDEX question_banks_author_idx ON question_banks (author_id);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS question_bank_blueprint_limits;
DROP TABLE IF EXISTS question_banks;
-- +goose StatementEnd
