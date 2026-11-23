-- +goose Up
-- +goose StatementBegin
-- Relasi soal ke item kompetensi (kisi-kisi), opsional.
ALTER TABLE questions
    ADD COLUMN blueprint_item_id uuid REFERENCES blueprint_items(id) ON DELETE SET NULL;
CREATE INDEX questions_blueprint_item_idx ON questions (blueprint_item_id);
CREATE INDEX attempt_answers_question_idx ON attempt_answers (question_id);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP INDEX IF EXISTS attempt_answers_question_idx;
ALTER TABLE questions DROP COLUMN blueprint_item_id;
-- +goose StatementEnd
