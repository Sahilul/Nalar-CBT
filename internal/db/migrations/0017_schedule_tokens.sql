-- +goose Up
-- +goose StatementBegin
-- Riwayat token ujian per jadwal. Token aktif tetap disimpan di
-- exam_schedules.token; tabel ini untuk riwayat, revoke, dan hitung pemakaian.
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
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS schedule_tokens;
-- +goose StatementEnd
