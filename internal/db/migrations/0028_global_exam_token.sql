-- Token ujian global yang berganti otomatis menggantikan token per jadwal.
-- Lihat docs/spec/token-global.md. Token per jadwal lama berumur pendek,
-- jadi tidak dipindahkan; riwayatnya ikut dihapus.

-- +goose Up
-- +goose StatementBegin
CREATE TABLE exam_tokens (
    id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    token       text NOT NULL,
    kind        text NOT NULL CHECK (kind IN ('auto', 'manual')),
    created_by  uuid REFERENCES users (id) ON DELETE SET NULL,
    starts_at   timestamptz NOT NULL,
    ends_at     timestamptz,
    replaced_at timestamptz,
    revoked_at  timestamptz,
    used_count  integer NOT NULL DEFAULT 0
);
CREATE INDEX exam_tokens_recent_idx ON exam_tokens (starts_at DESC);

DROP TABLE IF EXISTS schedule_tokens;
ALTER TABLE exam_schedules DROP COLUMN IF EXISTS token, DROP COLUMN IF EXISTS token_expires_at;
DELETE FROM settings WHERE key = 'security.token_ttl';
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE exam_schedules
    ADD COLUMN token text NOT NULL DEFAULT '',
    ADD COLUMN token_expires_at timestamptz;
CREATE TABLE schedule_tokens (
    id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    schedule_id uuid NOT NULL REFERENCES exam_schedules (id) ON DELETE CASCADE,
    token       text NOT NULL,
    created_by  uuid REFERENCES users (id) ON DELETE SET NULL,
    created_at  timestamptz NOT NULL DEFAULT now(),
    expires_at  timestamptz NOT NULL,
    revoked_at  timestamptz,
    used_count  integer NOT NULL DEFAULT 0
);
CREATE INDEX schedule_tokens_schedule_idx ON schedule_tokens (schedule_id, created_at DESC);
DROP TABLE IF EXISTS exam_tokens;
-- +goose StatementEnd
