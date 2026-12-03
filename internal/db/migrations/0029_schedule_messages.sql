-- Riwayat pesan pengawas ke peserta per jadwal (modal Kirim pesan di
-- Monitor). Pesan terakhir tetap disimpan di Redis untuk peserta.

-- +goose Up
-- +goose StatementBegin
CREATE TABLE schedule_messages (
    id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    schedule_id uuid NOT NULL REFERENCES exam_schedules (id) ON DELETE CASCADE,
    message     text NOT NULL,
    sent_by     uuid REFERENCES users (id) ON DELETE SET NULL,
    sent_at     timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX schedule_messages_idx ON schedule_messages (schedule_id, sent_at DESC);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS schedule_messages;
-- +goose StatementEnd
