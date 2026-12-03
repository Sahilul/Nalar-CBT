-- B2: batas jumlah soal per tipe pada komposisi bank (total per bank
-- dibatasi di aplikasi). B3: bank yang dipakai jadwal dan soal yang sudah
-- dikoreksi tidak ikut terhapus diam-diam.

-- +goose Up
-- +goose StatementBegin
UPDATE question_bank_blueprint_limits SET max_questions = 500 WHERE max_questions > 500;
ALTER TABLE question_bank_blueprint_limits
    ADD CONSTRAINT question_bank_blueprint_limits_max_questions_cap CHECK (max_questions <= 500);

ALTER TABLE exam_schedule_parts
    DROP CONSTRAINT exam_schedule_parts_bank_id_fkey,
    ADD CONSTRAINT exam_schedule_parts_bank_id_fkey
        FOREIGN KEY (bank_id) REFERENCES question_banks (id) ON DELETE RESTRICT;

ALTER TABLE essay_reviews
    DROP CONSTRAINT essay_reviews_question_id_fkey,
    ADD CONSTRAINT essay_reviews_question_id_fkey
        FOREIGN KEY (question_id) REFERENCES questions (id) ON DELETE RESTRICT;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE essay_reviews
    DROP CONSTRAINT essay_reviews_question_id_fkey,
    ADD CONSTRAINT essay_reviews_question_id_fkey
        FOREIGN KEY (question_id) REFERENCES questions (id) ON DELETE CASCADE;

ALTER TABLE exam_schedule_parts
    DROP CONSTRAINT exam_schedule_parts_bank_id_fkey,
    ADD CONSTRAINT exam_schedule_parts_bank_id_fkey
        FOREIGN KEY (bank_id) REFERENCES question_banks (id) ON DELETE CASCADE;

ALTER TABLE question_bank_blueprint_limits
    DROP CONSTRAINT IF EXISTS question_bank_blueprint_limits_max_questions_cap;
-- +goose StatementEnd
