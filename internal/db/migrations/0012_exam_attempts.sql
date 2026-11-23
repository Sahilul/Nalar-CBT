-- +goose Up
-- +goose StatementBegin

-- exam_attempts: satu baris per peserta per jadwal.
CREATE TABLE exam_attempts (
    id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    schedule_id     uuid NOT NULL REFERENCES exam_schedules(id) ON DELETE CASCADE,
    student_id      uuid NOT NULL REFERENCES students(id) ON DELETE CASCADE,
    room_id         uuid REFERENCES event_rooms(id) ON DELETE SET NULL,
    session_id      uuid REFERENCES event_sessions(id) ON DELETE SET NULL,
    status          text NOT NULL DEFAULT 'not_started',
    seed            bigint NOT NULL DEFAULT 0,
    current_part    int NOT NULL DEFAULT 0,
    started_at      timestamptz,
    deadline_at     timestamptz,
    paused_total_ms bigint NOT NULL DEFAULT 0,
    paused_at       timestamptz,
    submitted_at    timestamptz,
    graded_at       timestamptz,
    blur_count      int NOT NULL DEFAULT 0,
    blocked         boolean NOT NULL DEFAULT false,
    score           numeric(6,2),
    version         bigint NOT NULL DEFAULT 0,
    created_at      timestamptz NOT NULL DEFAULT now(),
    updated_at      timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT exam_attempts_status_chk CHECK (status IN (
        'not_started','in_progress','paused','transition','blocked','submitted','graded'
    ))
);

CREATE UNIQUE INDEX exam_attempts_schedule_student_uidx
    ON exam_attempts (schedule_id, student_id);
CREATE INDEX exam_attempts_schedule_status_idx
    ON exam_attempts (schedule_id, status);
CREATE INDEX exam_attempts_deadline_idx
    ON exam_attempts (deadline_at)
    WHERE status IN ('in_progress','transition');

-- attempt_answers: dipartisi per bulan berdasarkan created_at.
CREATE TABLE attempt_answers (
    attempt_id   uuid NOT NULL,
    question_id  uuid NOT NULL,
    part_index   int NOT NULL DEFAULT 0,
    answer       jsonb,
    is_doubtful  boolean NOT NULL DEFAULT false,
    version      bigint NOT NULL DEFAULT 0,
    updated_at   timestamptz NOT NULL DEFAULT now(),
    created_at   timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (attempt_id, question_id, created_at)
) PARTITION BY RANGE (created_at);

CREATE INDEX attempt_answers_attempt_idx ON attempt_answers (attempt_id);

-- attempt_events: audit transisi, dipartisi per bulan.
CREATE TABLE attempt_events (
    id          bigserial,
    attempt_id  uuid NOT NULL,
    kind        text NOT NULL,
    payload     jsonb NOT NULL DEFAULT '{}'::jsonb,
    created_at  timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (id, created_at)
) PARTITION BY RANGE (created_at);

CREATE INDEX attempt_events_attempt_idx ON attempt_events (attempt_id, created_at);

-- Partisi awal: bulan berjalan dan bulan berikutnya.
DO $$
DECLARE
    start_month date := date_trunc('month', now())::date;
    i int;
    part_start date;
    part_end date;
    suffix text;
BEGIN
    FOR i IN 0..2 LOOP
        part_start := (start_month + (i || ' month')::interval)::date;
        part_end := (part_start + interval '1 month')::date;
        suffix := to_char(part_start, 'YYYYMM');
        EXECUTE format(
            'CREATE TABLE IF NOT EXISTS attempt_answers_%s PARTITION OF attempt_answers FOR VALUES FROM (%L) TO (%L)',
            suffix, part_start, part_end);
        EXECUTE format(
            'CREATE TABLE IF NOT EXISTS attempt_events_%s PARTITION OF attempt_events FOR VALUES FROM (%L) TO (%L)',
            suffix, part_start, part_end);
    END LOOP;
END $$;

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS attempt_events;
DROP TABLE IF EXISTS attempt_answers;
DROP TABLE IF EXISTS exam_attempts;
-- +goose StatementEnd
