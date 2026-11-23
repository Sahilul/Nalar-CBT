-- +goose Up
-- +goose StatementBegin
CREATE TABLE item_statistics (
    id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    question_id   uuid NOT NULL REFERENCES questions (id) ON DELETE CASCADE,
    bank_id       uuid NOT NULL REFERENCES question_banks (id) ON DELETE CASCADE,
    sample_size   integer NOT NULL DEFAULT 0,
    correct_count integer NOT NULL DEFAULT 0,
    p_value       numeric(6,4) NOT NULL DEFAULT 0,
    discrimination numeric(6,4) NOT NULL DEFAULT 0,
    distractors   jsonb NOT NULL DEFAULT '{}'::jsonb,
    generated_at  timestamptz NOT NULL DEFAULT now(),
    UNIQUE (question_id)
);

CREATE INDEX item_statistics_bank_idx ON item_statistics (bank_id);

CREATE TABLE bank_statistics (
    id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    bank_id      uuid NOT NULL REFERENCES question_banks (id) ON DELETE CASCADE,
    sample_size  integer NOT NULL DEFAULT 0,
    mean         numeric(8,2) NOT NULL DEFAULT 0,
    std_dev      numeric(8,2) NOT NULL DEFAULT 0,
    min_score    numeric(8,2) NOT NULL DEFAULT 0,
    max_score    numeric(8,2) NOT NULL DEFAULT 0,
    reliability  numeric(6,4) NOT NULL DEFAULT 0,
    generated_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (bank_id)
);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS bank_statistics;
DROP TABLE IF EXISTS item_statistics;
-- +goose StatementEnd
