-- Partisi attempt_answers dan attempt_events tidak lagi habis setelah 3 bulan.
--
-- 1. Fungsi ensure_attempt_partitions membuat partisi bulanan dari from_month
--    sampai bulan berjalan + months_ahead. Dipanggil di sini dan berkala oleh
--    worker. Partisi yang gagal dibuat (misalnya partisi DEFAULT sudah berisi
--    baris bulan itu) dilewati dan namanya dikembalikan, tanpa error.
-- 2. Partisi DEFAULT menampung baris yang belum punya partisi bulanan, supaya
--    INSERT tidak pernah gagal.
-- 3. Indeks deadline ikut mencakup attempt 'blocked' (pemindaian auto-submit).

-- +goose Up
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION ensure_attempt_partitions(from_month date, months_ahead int)
RETURNS text[]
LANGUAGE plpgsql AS $$
DECLARE
    m date := date_trunc('month', from_month)::date;
    last_month date := (date_trunc('month', now()) + make_interval(months => months_ahead))::date;
    tbl text;
    part text;
    failed text[] := '{}';
BEGIN
    WHILE m <= last_month LOOP
        FOREACH tbl IN ARRAY ARRAY['attempt_answers', 'attempt_events'] LOOP
            part := tbl || '_' || to_char(m, 'YYYYMM');
            IF to_regclass(part) IS NULL THEN
                BEGIN
                    EXECUTE format(
                        'CREATE TABLE %I PARTITION OF %I FOR VALUES FROM (%L) TO (%L)',
                        part, tbl, m, (m + interval '1 month')::date);
                EXCEPTION WHEN others THEN
                    failed := failed || (part || ': ' || SQLERRM);
                END;
            END IF;
        END LOOP;
        m := (m + interval '1 month')::date;
    END LOOP;
    RETURN failed;
END $$;
-- +goose StatementEnd

-- Mulai dari bulan data tertua (bila lebih lama dari bulan ini) agar tidak
-- ada bulan bolong, lalu sampai 3 bulan ke depan.
SELECT ensure_attempt_partitions(
    least(
        date_trunc('month', now())::date,
        COALESCE((SELECT date_trunc('month', min(created_at))::date FROM attempt_answers), date_trunc('month', now())::date),
        COALESCE((SELECT date_trunc('month', min(created_at))::date FROM attempt_events), date_trunc('month', now())::date)
    ),
    3);

-- Lewat DO agar sqlc tidak membuat model untuk partisi.
-- +goose StatementBegin
DO $$
BEGIN
    CREATE TABLE IF NOT EXISTS attempt_answers_default PARTITION OF attempt_answers DEFAULT;
    CREATE TABLE IF NOT EXISTS attempt_events_default PARTITION OF attempt_events DEFAULT;
END $$;
-- +goose StatementEnd

DROP INDEX IF EXISTS exam_attempts_deadline_idx;
CREATE INDEX exam_attempts_deadline_idx
    ON exam_attempts (deadline_at)
    WHERE status IN ('in_progress', 'transition', 'blocked');

-- +goose Down
DROP INDEX IF EXISTS exam_attempts_deadline_idx;
CREATE INDEX exam_attempts_deadline_idx
    ON exam_attempts (deadline_at)
    WHERE status IN ('in_progress', 'transition');
-- Baris di partisi DEFAULT ikut terhapus.
DROP TABLE IF EXISTS attempt_events_default;
DROP TABLE IF EXISTS attempt_answers_default;
DROP FUNCTION IF EXISTS ensure_attempt_partitions(date, int);
