-- +goose Up
-- +goose StatementBegin
-- Referensi/supports: bahan bacaan, gambar, atau audio yang dipakai bersama
-- oleh banyak soal dalam satu bank soal.
CREATE TABLE supports (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    bank_id    uuid NOT NULL REFERENCES question_banks (id) ON DELETE CASCADE,
    code       text NOT NULL,
    kind       text NOT NULL CHECK (kind IN ('text', 'image', 'audio')),
    name       text NOT NULL,
    content    text NOT NULL DEFAULT '',
    media_id   uuid REFERENCES medias (id) ON DELETE SET NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (bank_id, code)
);

CREATE INDEX supports_bank_idx ON supports (bank_id, code);
CREATE INDEX supports_media_idx ON supports (media_id);

-- Relasi soal ke support yang dirujuk.
CREATE TABLE question_supports (
    question_id uuid NOT NULL REFERENCES questions (id) ON DELETE CASCADE,
    support_id  uuid NOT NULL REFERENCES supports (id) ON DELETE CASCADE,
    PRIMARY KEY (question_id, support_id)
);

CREATE INDEX question_supports_support_idx ON question_supports (support_id);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS question_supports;
DROP TABLE IF EXISTS supports;
-- +goose StatementEnd
