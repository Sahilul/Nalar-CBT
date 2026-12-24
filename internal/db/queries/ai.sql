-- name: InsertAIJob :execrows
-- Pekerjaan baru; jawaban yang sudah punya pekerjaan untuk percobaan yang
-- sama tidak dimasukkan lagi.
INSERT INTO ai_grading_jobs (attempt_id, question_id, try_no, priority)
VALUES (sqlc.arg(attempt_id), sqlc.arg(question_id), sqlc.arg(try_no), sqlc.arg(priority))
ON CONFLICT (attempt_id, question_id, try_no) DO NOTHING;

-- name: RequeueAIJob :execrows
-- Memasukkan lagi pekerjaan yang gagal atau dilewati (menu Koreksi dengan AI).
UPDATE ai_grading_jobs
SET status = 'queued', tries = 0, next_run_at = now(), locked_at = NULL, last_error = '', updated_at = now()
WHERE attempt_id = sqlc.arg(attempt_id) AND question_id = sqlc.arg(question_id) AND try_no = sqlc.arg(try_no)
  AND status IN ('failed', 'skipped');

-- name: RequeueFailedAIJobs :execrows
-- Ulangi yang gagal untuk satu jadwal.
UPDATE ai_grading_jobs j
SET status = 'queued', tries = 0, next_run_at = now(), locked_at = NULL, last_error = '', updated_at = now()
FROM exam_attempts a
WHERE a.id = j.attempt_id AND a.schedule_id = sqlc.arg(schedule_id) AND j.try_no = a.try_no
  AND j.status = 'failed';

-- name: ClaimAIJobs :many
-- Mengambil pekerjaan siap jalan. SKIP LOCKED membuat beberapa worker aman
-- berjalan bersamaan. Urutan per soal supaya awalan prompt bisa di-cache.
WITH picked AS (
    SELECT j.id FROM ai_grading_jobs j
    WHERE j.status = 'queued' AND j.next_run_at <= now()
    ORDER BY j.priority DESC, j.question_id, j.created_at
    LIMIT sqlc.arg(lim)
    FOR UPDATE SKIP LOCKED
)
UPDATE ai_grading_jobs j
SET status = 'running', locked_at = now(), tries = j.tries + 1, updated_at = now()
FROM picked
WHERE j.id = picked.id
RETURNING j.id, j.attempt_id, j.question_id, j.try_no, j.tries;

-- name: RequeueStaleAIJobs :execrows
-- Pekerjaan yang tertahan di running (worker mati di tengah jalan).
UPDATE ai_grading_jobs
SET status = 'queued', locked_at = NULL, updated_at = now()
WHERE status = 'running' AND locked_at < now() - interval '5 minutes';

-- name: FinishAIJob :exec
UPDATE ai_grading_jobs
SET status = sqlc.arg(status), locked_at = NULL, last_error = sqlc.arg(last_error),
    model = sqlc.arg(model), input_tokens = input_tokens + sqlc.arg(input_tokens),
    output_tokens = output_tokens + sqlc.arg(output_tokens), updated_at = now()
WHERE id = sqlc.arg(id);

-- name: RetryAIJob :exec
-- Kesalahan sementara: dicoba lagi pada next_run_at.
UPDATE ai_grading_jobs
SET status = 'queued', locked_at = NULL, next_run_at = sqlc.arg(next_run_at),
    last_error = sqlc.arg(last_error), updated_at = now()
WHERE id = sqlc.arg(id);

-- name: ReleaseAIJob :exec
-- Antrean berhenti sebelum pekerjaan ini dijalankan: dikembalikan tanpa
-- dihitung sebagai percobaan.
UPDATE ai_grading_jobs
SET status = 'queued', locked_at = NULL, tries = GREATEST(tries - 1, 0), updated_at = now()
WHERE id = sqlc.arg(id);

-- name: UpsertAIReview :execrows
-- Nilai AI. Tidak ditulis bila guru sudah menilai jawaban ini.
INSERT INTO essay_reviews (attempt_id, question_id, reviewer_id, score, note, agreed, source, ai_flag, ai_model)
SELECT sqlc.arg(attempt_id)::uuid, sqlc.arg(question_id)::uuid, NULL, sqlc.arg(score)::numeric, sqlc.arg(note)::text,
       true, 'ai', sqlc.arg(ai_flag)::text, sqlc.arg(ai_model)::text
WHERE NOT EXISTS (SELECT 1 FROM essay_reviews er
                  WHERE er.attempt_id = sqlc.arg(attempt_id)::uuid AND er.question_id = sqlc.arg(question_id)::uuid
                    AND er.source = 'guru')
ON CONFLICT (attempt_id, question_id) WHERE source = 'ai' DO UPDATE
SET score = EXCLUDED.score, note = EXCLUDED.note, ai_flag = EXCLUDED.ai_flag,
    ai_model = EXCLUDED.ai_model, updated_at = now();

-- name: HasTeacherReview :one
SELECT EXISTS (SELECT 1 FROM essay_reviews
               WHERE attempt_id = sqlc.arg(attempt_id) AND question_id = sqlc.arg(question_id) AND source = 'guru')::boolean;

-- name: GetGradingProgress :one
-- ai_open: masih ada pekerjaan AI untuk percobaan attempt saat ini.
-- waiting: sudah dikumpulkan, tetapi nilainya belum dihitung.
SELECT EXISTS (SELECT 1 FROM ai_grading_jobs j
               WHERE j.attempt_id = a.id AND j.try_no = a.try_no
                 AND j.status IN ('queued', 'running'))::boolean AS ai_open,
       (a.status = 'submitted' AND a.score IS NULL
        AND NOT EXISTS (SELECT 1 FROM attempt_events e
                        WHERE e.attempt_id = a.id AND e.kind = 'grade_manual'
                          AND e.created_at >= a.submitted_at))::boolean AS waiting
FROM exam_attempts a
WHERE a.id = sqlc.arg(id);

-- name: CountOpenAIJobsAll :one
SELECT count(*)::bigint FROM ai_grading_jobs WHERE status IN ('queued', 'running');

-- name: BoostAIJobs :exec
-- Siswa sedang menunggu nilai di layar Selesai: pekerjaannya didahulukan.
UPDATE ai_grading_jobs
SET priority = GREATEST(priority, sqlc.arg(priority)), updated_at = now()
WHERE attempt_id = sqlc.arg(attempt_id) AND status = 'queued';

-- name: AIUsageSince :one
SELECT count(*) FILTER (WHERE status = 'done')::bigint AS graded,
       count(*) FILTER (WHERE status = 'failed')::bigint AS failed,
       COALESCE(sum(input_tokens), 0)::bigint AS input_tokens,
       COALESCE(sum(output_tokens), 0)::bigint AS output_tokens
FROM ai_grading_jobs
WHERE updated_at >= sqlc.arg(since);

-- name: CountManualQuestionsWithoutGuide :one
-- Soal manual (Uraian, Setuju/Tidak) di bank jadwal, berapa yang belum
-- punya jawaban rujukan maupun pedoman (tetap dikoreksi guru), dan berapa
-- yang bergambar (butuh model yang bisa membaca gambar).
SELECT count(*)::bigint AS total,
       count(*) FILTER (WHERE COALESCE(btrim(q.answer_key->>'reference'), '') = ''
                          AND COALESCE(btrim(q.answer_key->>'rubric'), '') = '')::bigint AS without_guide,
       count(*) FILTER (WHERE COALESCE(q.payload->>'media_id', '') <> ''
                          OR COALESCE(q.payload->>'text', '') ILIKE '%<img%'
                          OR COALESCE(q.payload->'statements', '[]'::jsonb)::text ILIKE '%<img%')::bigint AS with_image
FROM questions q
WHERE q.bank_id = ANY(sqlc.arg(bank_ids)::uuid[])
  AND q.question_type = ANY(sqlc.arg(types)::smallint[]);

-- name: GetAttemptForAI :one
SELECT a.id, a.schedule_id, a.status, a.try_no, sc.ai_grading, sc.retake_enabled
FROM exam_attempts a
JOIN exam_schedules sc ON sc.id = a.schedule_id
WHERE a.id = sqlc.arg(id);

-- name: ListQuestionsForAI :many
SELECT id, question_type, payload, answer_key
FROM questions
WHERE id = ANY(sqlc.arg(ids)::uuid[]);

-- name: ListAIScheduleAttempts :many
-- Attempt jadwal yang sudah dikumpulkan, untuk menu Koreksi dengan AI.
SELECT id FROM exam_attempts
WHERE schedule_id = sqlc.arg(schedule_id) AND status IN ('submitted', 'graded')
ORDER BY submitted_at NULLS LAST, id;

-- name: RequeueAttemptAIJobs :execrows
-- Pekerjaan gagal atau dilewati untuk percobaan attempt saat ini.
UPDATE ai_grading_jobs j
SET status = 'queued', tries = 0, next_run_at = now(), locked_at = NULL, last_error = '', updated_at = now()
FROM exam_attempts a
WHERE a.id = j.attempt_id AND j.attempt_id = sqlc.arg(attempt_id) AND j.try_no = a.try_no
  AND j.status IN ('failed', 'skipped');

-- name: CountScheduleAIJobs :one
-- Ringkasan pekerjaan AI percobaan berjalan satu jadwal (halaman Koreksi).
SELECT count(*) FILTER (WHERE j.status IN ('queued', 'running'))::bigint AS open,
       count(*) FILTER (WHERE j.status = 'done')::bigint AS done,
       count(*) FILTER (WHERE j.status = 'failed')::bigint AS failed
FROM ai_grading_jobs j
JOIN exam_attempts a ON a.id = j.attempt_id AND j.try_no = a.try_no
WHERE a.schedule_id = sqlc.arg(schedule_id);
