-- Koreksi AI (docs/spec/koreksi-ai.md): centang per jadwal, sumber nilai
-- koreksi (guru atau AI), dan antrean pekerjaan penilaian.

-- +goose Up
-- +goose StatementBegin
ALTER TABLE exam_schedules
    ADD COLUMN ai_grading boolean NOT NULL DEFAULT false;

-- Nilai dari guru selalu menang atas nilai AI: query yang mengambil satu
-- koreksi per jawaban mengurutkan source = 'guru' lebih dulu.
ALTER TABLE essay_reviews
    ADD COLUMN source text NOT NULL DEFAULT 'guru' CHECK (source IN ('guru', 'ai')),
    ADD COLUMN ai_flag text NOT NULL DEFAULT '',
    ADD COLUMN ai_model text NOT NULL DEFAULT '';
-- Nilai AI tidak punya korektor, jadi kunci unik (attempt, soal, korektor)
-- tidak berlaku untuknya.
CREATE UNIQUE INDEX essay_reviews_ai_uniq ON essay_reviews (attempt_id, question_id) WHERE source = 'ai';

CREATE TABLE ai_grading_jobs (
    id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    attempt_id    uuid NOT NULL REFERENCES exam_attempts (id) ON DELETE CASCADE,
    question_id   uuid NOT NULL REFERENCES questions (id) ON DELETE CASCADE,
    try_no        int NOT NULL DEFAULT 1,
    status        text NOT NULL DEFAULT 'queued'
                  CHECK (status IN ('queued', 'running', 'done', 'failed', 'skipped')),
    priority      smallint NOT NULL DEFAULT 0,
    tries         int NOT NULL DEFAULT 0,
    next_run_at   timestamptz NOT NULL DEFAULT now(),
    locked_at     timestamptz,
    last_error    text NOT NULL DEFAULT '',
    model         text NOT NULL DEFAULT '',
    input_tokens  bigint NOT NULL DEFAULT 0,
    output_tokens bigint NOT NULL DEFAULT 0,
    created_at    timestamptz NOT NULL DEFAULT now(),
    updated_at    timestamptz NOT NULL DEFAULT now(),
    UNIQUE (attempt_id, question_id, try_no)
);

CREATE INDEX ai_grading_jobs_pick_idx ON ai_grading_jobs (status, priority DESC, next_run_at);
CREATE INDEX ai_grading_jobs_question_idx ON ai_grading_jobs (question_id);
CREATE INDEX ai_grading_jobs_updated_idx ON ai_grading_jobs (updated_at);

-- Penyedia AI dan kunci API hanya diatur admin.
INSERT INTO permissions (code, module, action, description)
VALUES ('setting.ai', 'setting', 'ai', 'Atur penyedia Koreksi AI')
ON CONFLICT (code) DO NOTHING;

INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM roles r JOIN permissions p ON p.code = 'setting.ai'
WHERE r.code = 'admin'
ON CONFLICT DO NOTHING;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DELETE FROM role_permissions
WHERE permission_id IN (SELECT id FROM permissions WHERE code = 'setting.ai');
DELETE FROM permissions WHERE code = 'setting.ai';
DROP TABLE IF EXISTS ai_grading_jobs;
DROP INDEX IF EXISTS essay_reviews_ai_uniq;
DELETE FROM essay_reviews WHERE source = 'ai';
ALTER TABLE essay_reviews
    DROP COLUMN IF EXISTS ai_model,
    DROP COLUMN IF EXISTS ai_flag,
    DROP COLUMN IF EXISTS source;
ALTER TABLE exam_schedules DROP COLUMN IF EXISTS ai_grading;
-- +goose StatementEnd
