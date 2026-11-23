-- +goose Up
-- +goose StatementBegin
CREATE TABLE essay_reviews (
    id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    attempt_id  uuid NOT NULL REFERENCES exam_attempts (id) ON DELETE CASCADE,
    question_id uuid NOT NULL REFERENCES questions (id) ON DELETE CASCADE,
    reviewer_id uuid REFERENCES users (id) ON DELETE SET NULL,
    score       numeric(8,2) NOT NULL DEFAULT 0,
    note        text NOT NULL DEFAULT '',
    agreed      boolean NOT NULL DEFAULT true,
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now(),
    UNIQUE (attempt_id, question_id, reviewer_id)
);

CREATE INDEX essay_reviews_attempt_idx ON essay_reviews (attempt_id);
CREATE INDEX essay_reviews_question_idx ON essay_reviews (question_id);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS essay_reviews;
-- +goose StatementEnd
