-- +goose Up
-- +goose StatementBegin
-- Ulang otomatis di bawah KKM (docs/spec/ulang-otomatis.md). Attempt tetap
-- satu baris per peserta per jadwal; percobaan yang selesai disalin ke
-- attempt_tries lalu baris attempt dipakai untuk percobaan berikutnya.
ALTER TABLE exam_schedules
    ADD COLUMN retake_enabled boolean NOT NULL DEFAULT false,
    ADD COLUMN kkm numeric(5, 2) CHECK (kkm >= 0 AND kkm <= 100),
    ADD COLUMN max_retakes integer NOT NULL DEFAULT 0 CHECK (max_retakes >= 0),
    ADD CONSTRAINT exam_schedules_retake_kkm_chk CHECK (NOT retake_enabled OR kkm IS NOT NULL);

ALTER TABLE exam_attempts
    ADD COLUMN try_no integer NOT NULL DEFAULT 1 CHECK (try_no >= 1),
    ADD COLUMN retake_stopped boolean NOT NULL DEFAULT false;

-- Riwayat percobaan yang sudah lewat. answers berisi salinan jawaban terakhir
-- per soal: [{question_id, part_index, answer, is_doubtful}].
CREATE TABLE attempt_tries (
    attempt_id   uuid NOT NULL REFERENCES exam_attempts (id) ON DELETE CASCADE,
    try_no       integer NOT NULL CHECK (try_no >= 1),
    started_at   timestamptz,
    submitted_at timestamptz,
    score        numeric(6, 2),
    blur_count   integer NOT NULL DEFAULT 0,
    answers      jsonb NOT NULL DEFAULT '[]'::jsonb,
    created_at   timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (attempt_id, try_no)
);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS attempt_tries;
ALTER TABLE exam_attempts DROP COLUMN IF EXISTS retake_stopped, DROP COLUMN IF EXISTS try_no;
ALTER TABLE exam_schedules
    DROP CONSTRAINT IF EXISTS exam_schedules_retake_kkm_chk,
    DROP COLUMN IF EXISTS max_retakes,
    DROP COLUMN IF EXISTS kkm,
    DROP COLUMN IF EXISTS retake_enabled;
-- +goose StatementEnd
