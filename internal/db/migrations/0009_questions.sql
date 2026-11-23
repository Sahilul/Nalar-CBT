-- +goose Up
-- +goose StatementBegin
-- Soal milik sebuah bank soal. Payload dan kunci jawaban disimpan sebagai
-- JSONB bertipe (lihat internal/domain/question).
CREATE TABLE questions (
    id             uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    bank_id        uuid NOT NULL REFERENCES question_banks (id) ON DELETE CASCADE,
    question_type  smallint NOT NULL CHECK (question_type BETWEEN 1 AND 16),
    payload        jsonb NOT NULL DEFAULT '{}'::jsonb,
    answer_key     jsonb NOT NULL DEFAULT '{}'::jsonb,
    absolute_eval  boolean NOT NULL DEFAULT false,
    case_sensitive boolean NOT NULL DEFAULT false,
    sequence       integer NOT NULL DEFAULT 0,
    created_at     timestamptz NOT NULL DEFAULT now(),
    updated_at     timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX questions_bank_idx ON questions (bank_id, sequence, created_at);
CREATE INDEX questions_type_idx ON questions (question_type);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS questions;
-- +goose StatementEnd
