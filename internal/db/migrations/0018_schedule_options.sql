-- +goose Up
-- +goose StatementBegin
-- Opsi jadwal tambahan: jeda transisi antar part, izin submit dengan soal
-- kosong, dan saklar wajib token.
ALTER TABLE exam_schedules
    ADD COLUMN transition_sec int NOT NULL DEFAULT 0 CHECK (transition_sec >= 0),
    ADD COLUMN allow_void boolean NOT NULL DEFAULT true,
    ADD COLUMN use_token boolean NOT NULL DEFAULT true;
-- Jadwal lama tanpa token tetap bisa dimulai tanpa token.
UPDATE exam_schedules sc SET use_token = false
WHERE sc.token = ''
  AND NOT EXISTS (SELECT 1 FROM schedule_tokens t WHERE t.schedule_id = sc.id);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE exam_schedules
    DROP COLUMN transition_sec,
    DROP COLUMN allow_void,
    DROP COLUMN use_token;
-- +goose StatementEnd
