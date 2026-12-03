-- Jumlah pilihan jawaban bawaan per tipe di komposisi bank soal. Dipakai
-- untuk PG (1) dan PGX (4): jumlah opsi awal di editor dan templat Word.
-- Guru tetap bisa menambah atau mengurangi opsi per soal.

-- +goose Up
-- +goose StatementBegin
ALTER TABLE question_bank_blueprint_limits
    ADD COLUMN option_count smallint NOT NULL DEFAULT 5
    CHECK (option_count BETWEEN 2 AND 6);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE question_bank_blueprint_limits DROP COLUMN IF EXISTS option_count;
-- +goose StatementEnd
