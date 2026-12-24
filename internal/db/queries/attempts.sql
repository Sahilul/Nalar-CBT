-- name: GetAttempt :one
SELECT id, schedule_id, student_id, room_id, session_id, status, seed, current_part,
       started_at, deadline_at, paused_total_ms, paused_at, submitted_at, graded_at,
       blur_count, blocked, score, version, created_at, updated_at, try_no, retake_stopped
FROM exam_attempts
WHERE id = $1;

-- name: GetAttemptByScheduleStudent :one
SELECT id, schedule_id, student_id, room_id, session_id, status, seed, current_part,
       started_at, deadline_at, paused_total_ms, paused_at, submitted_at, graded_at,
       blur_count, blocked, score, version, created_at, updated_at, try_no, retake_stopped
FROM exam_attempts
WHERE schedule_id = $1 AND student_id = $2;

-- name: CreateAttempt :one
INSERT INTO exam_attempts (schedule_id, student_id, room_id, session_id, status, seed)
VALUES ($1, $2, $3, $4, 'not_started', $5)
ON CONFLICT (schedule_id, student_id) DO UPDATE SET updated_at = now()
RETURNING id, schedule_id, student_id, room_id, session_id, status, seed, current_part,
          started_at, deadline_at, paused_total_ms, paused_at, submitted_at, graded_at,
          blur_count, blocked, score, version, created_at, updated_at, try_no, retake_stopped;

-- name: UpdateAttemptState :execrows
-- Hanya menimpa bila versi belum berubah sejak dibaca (expected_version);
-- 0 baris berarti ada perubahan lain di antaranya dan pemanggil mengulang.
UPDATE exam_attempts
SET status = $2,
    current_part = $3,
    started_at = $4,
    deadline_at = $5,
    paused_total_ms = $6,
    paused_at = $7,
    submitted_at = $8,
    blur_count = $9,
    blocked = $10,
    version = version + 1,
    updated_at = now()
WHERE id = $1 AND version = sqlc.arg(expected_version);

-- name: ListExpiredAttempts :many
-- Attempt 'paused' sengaja tidak ikut: waktunya berhenti selama dijeda.
SELECT id, schedule_id, student_id, status, deadline_at
FROM exam_attempts
WHERE status IN ('in_progress','transition','blocked')
  AND deadline_at IS NOT NULL
  AND deadline_at <= now()
ORDER BY deadline_at
LIMIT $1;

-- name: ListUngradedSubmitted :many
-- Attempt yang sudah dikumpulkan tapi belum bernilai (penilaian gagal atau
-- terputus). Yang sudah ditandai menunggu koreksi esai dilewati.
SELECT a.id
FROM exam_attempts a
WHERE a.status = 'submitted'
  AND a.score IS NULL
  AND a.submitted_at <= now() - interval '30 seconds'
  AND NOT EXISTS (SELECT 1 FROM attempt_events e
                  WHERE e.attempt_id = a.id AND e.kind = 'grade_manual'
                    AND e.created_at >= a.submitted_at)
ORDER BY a.submitted_at
LIMIT $1;

-- name: UpsertAnswer :exec
-- Hanya bila attempt sudah dimulai sebelum jawaban dibuat (at), supaya sisa
-- antrean dari sebelum reset atau percobaan ulang tidak masuk. FOR SHARE
-- menunggu transaksi yang sedang mengubah attempt (reset, ulang) selesai,
-- lalu memeriksa ulang dengan started_at terbaru.
INSERT INTO attempt_answers (attempt_id, question_id, part_index, answer, is_doubtful, version)
SELECT a.id, sqlc.arg(question_id)::uuid, sqlc.arg(part_index)::int, sqlc.arg(answer)::jsonb,
       sqlc.arg(is_doubtful)::boolean, sqlc.arg(version)::bigint
FROM exam_attempts a
WHERE a.id = sqlc.arg(attempt_id)::uuid
  AND a.started_at IS NOT NULL
  AND a.started_at <= sqlc.arg(at)::timestamptz
FOR SHARE OF a
ON CONFLICT (attempt_id, question_id, created_at) DO NOTHING;

-- name: ListAnswers :many
SELECT DISTINCT ON (question_id) question_id, part_index, answer, is_doubtful, version, updated_at
FROM attempt_answers
WHERE attempt_id = $1
ORDER BY question_id, version DESC, created_at DESC;

-- name: InsertAttemptEvent :exec
INSERT INTO attempt_events (attempt_id, kind, payload)
VALUES ($1, $2, $3);

-- name: ListQuestionsForPaket :many
-- Item mengurutkan (tipe 7) disalin dari kuncinya: sanitizePayload mengacak
-- item dan memakai urutan ini untuk memastikan hasilnya tidak sama dengan kunci.
SELECT id, question_type, sequence,
       (CASE WHEN question_type = 7 AND jsonb_typeof(answer_key->'order') = 'array'
             THEN jsonb_set(payload, '{items}', answer_key->'order')
             ELSE payload END)::jsonb AS payload
FROM questions
WHERE bank_id = $1
ORDER BY sequence, id;

-- name: ListStudentSchedulesToday :many
-- Jadwal peserta dengan tanggal ujian hari ini (tanggal lokal dari aplikasi),
-- ditambah ujian yang masih berjalan walau peserta sudah dikeluarkan dari
-- group targetnya. my_session adalah sesi peserta (master); room_name ruang
-- peserta di event, atau ruang jadwal.
SELECT sc.id, sc.name, sc.duration_min, sc.min_submit_min,
       sc.show_result, sc.use_token, sc.exam_date, sc.start_time,
       sc.open_session_id, sc.retake_enabled, sc.kkm, sc.max_retakes, sc.ai_grading,
       COALESCE(os.name, '')::text AS open_session_name,
       my.id AS my_session_id,
       COALESCE(my.name, '')::text AS my_session_name,
       e.name AS event_name,
       COALESCE((SELECT er.name FROM event_room_members rm
                 JOIN event_rooms er ON er.id = rm.room_id
                 WHERE rm.student_id = sqlc.arg(student_id)::uuid AND er.event_id = sc.event_id
                 ORDER BY er.name LIMIT 1), r.name, '')::text AS room_name,
       (SELECT count(*) FROM exam_schedule_parts p WHERE p.schedule_id = sc.id) AS part_count
FROM exam_schedules sc
JOIN events e ON e.id = sc.event_id
LEFT JOIN exam_sessions os ON os.id = sc.open_session_id
LEFT JOIN exam_sessions my ON my.id = (SELECT st.session_id FROM students st WHERE st.id = sqlc.arg(student_id)::uuid)
LEFT JOIN event_rooms r ON r.id = sc.room_id
WHERE (sc.exam_date = sqlc.arg(today)::date
       AND EXISTS (SELECT 1 FROM exam_schedule_groups sg
                   JOIN group_members gm ON gm.group_id = sg.group_id
                   WHERE sg.schedule_id = sc.id AND gm.student_id = sqlc.arg(student_id)::uuid))
   OR EXISTS (SELECT 1 FROM exam_attempts a WHERE a.schedule_id = sc.id AND a.student_id = sqlc.arg(student_id)::uuid
              AND a.status IN ('in_progress', 'paused', 'transition', 'blocked'))
ORDER BY sc.start_time, sc.name;

-- name: GetStudentPlacement :one
-- Sesi peserta (master) dan ruangnya untuk satu jadwal: ruang anggota di
-- event jadwal, atau ruang jadwal.
SELECT sc.open_session_id,
       COALESCE(os.name, '')::text AS open_session_name,
       my.id AS session_id,
       COALESCE(my.name, '')::text AS session_name,
       COALESCE(COALESCE(mr.room_id, sc.room_id)::text, '')::text AS room_id
FROM exam_schedules sc
LEFT JOIN LATERAL (
    SELECT rm.room_id FROM event_room_members rm
    JOIN event_rooms er ON er.id = rm.room_id
    WHERE rm.student_id = sqlc.arg(student_id)::uuid AND er.event_id = sc.event_id
    ORDER BY er.name LIMIT 1) mr ON true
LEFT JOIN exam_sessions os ON os.id = sc.open_session_id
LEFT JOIN exam_sessions my ON my.id = (SELECT st.session_id FROM students st WHERE st.id = sqlc.arg(student_id)::uuid)
WHERE sc.id = sqlc.arg(schedule_id)::uuid;

-- name: ListStudentResults :many
-- Riwayat ujian yang sudah selesai milik satu peserta (semua tanggal).
SELECT a.id AS attempt_id, sc.id AS schedule_id, sc.name AS schedule_name,
       e.name AS event_name, sc.show_result, sc.duration_min,
       a.status, a.score, a.started_at, a.submitted_at
FROM exam_attempts a
JOIN exam_schedules sc ON sc.id = a.schedule_id
JOIN events e ON e.id = sc.event_id
WHERE a.student_id = $1
  AND a.status IN ('submitted', 'graded')
ORDER BY a.submitted_at DESC NULLS LAST, a.created_at DESC
LIMIT 100;

-- name: IsStudentEnrolled :one
-- Peserta terdaftar di jadwal bila anggota salah satu group target, atau
-- ujiannya masih berjalan.
SELECT (EXISTS (SELECT 1 FROM exam_schedule_groups sg
                JOIN group_members gm ON gm.group_id = sg.group_id
                WHERE sg.schedule_id = sqlc.arg('schedule_id')::uuid AND gm.student_id = sqlc.arg('student_id')::uuid)
     OR EXISTS (SELECT 1 FROM exam_attempts a
                WHERE a.schedule_id = sqlc.arg('schedule_id')::uuid AND a.student_id = sqlc.arg('student_id')::uuid
                  AND a.status IN ('in_progress', 'paused', 'transition', 'blocked')))::boolean;

-- name: GetStudentByExamNo :one
SELECT id, exam_no, name, password_hash, is_active
FROM students
WHERE exam_no = $1;

-- name: ListScheduleIDsByBank :many
SELECT DISTINCT schedule_id
FROM exam_schedule_parts
WHERE bank_id = $1;

-- name: ListQuestionsForGrading :many
SELECT id, question_type, answer_key, absolute_eval, case_sensitive
FROM questions
WHERE id = ANY($1::uuid[]);

-- name: SetAttemptScore :execrows
-- Hanya attempt yang sudah dikumpulkan; attempt yang baru di-reset tidak
-- boleh menjadi 'graded'. Nilai ulang (koreksi esai) tetap boleh.
-- Nilai akhir adalah yang tertinggi dari percobaan sekarang dan riwayatnya
-- (ulang otomatis, docs/spec/ulang-otomatis.md keputusan A).
UPDATE exam_attempts
SET score = GREATEST(sqlc.arg(score)::numeric,
                     (SELECT max(t.score) FROM attempt_tries t WHERE t.attempt_id = sqlc.arg(id)::uuid)),
    status = 'graded', graded_at = now(), updated_at = now(), version = version + 1
WHERE id = sqlc.arg(id)::uuid AND status IN ('submitted', 'graded');

-- name: ListAttemptsBySchedule :many
SELECT a.id, a.student_id, s.exam_no, s.name AS student_name,
       a.status, a.current_part, a.blur_count, a.blocked, a.score,
       a.started_at, a.deadline_at, a.submitted_at, a.updated_at
FROM exam_attempts a
JOIN students s ON s.id = a.student_id
WHERE a.schedule_id = $1
ORDER BY s.exam_no;

-- name: CountAttemptsByStatus :many
SELECT status, count(*)::bigint AS total
FROM exam_attempts
WHERE schedule_id = $1
GROUP BY status;

-- name: ResetAttempt :exec
WITH del_answers AS (
    DELETE FROM attempt_answers aa WHERE aa.attempt_id = sqlc.arg(id)::uuid
), del_reviews AS (
    DELETE FROM essay_reviews er WHERE er.attempt_id = sqlc.arg(id)::uuid
), del_tries AS (
    DELETE FROM attempt_tries t WHERE t.attempt_id = sqlc.arg(id)::uuid
), del_ai_jobs AS (
    -- Percobaan baru setelah reset kembali ke try_no 1 dan butuh pekerjaan AI baru.
    DELETE FROM ai_grading_jobs j WHERE j.attempt_id = sqlc.arg(id)::uuid
)
UPDATE exam_attempts
SET status = 'not_started', current_part = 0, blur_count = 0, blocked = false,
    score = NULL, started_at = NULL, deadline_at = NULL, submitted_at = NULL,
    graded_at = NULL, paused_at = NULL, paused_total_ms = 0,
    try_no = 1, retake_stopped = false,
    updated_at = now(), version = version + 1
WHERE exam_attempts.id = sqlc.arg(id)::uuid;

-- name: UnblockAttempt :exec
UPDATE exam_attempts
SET blocked = false, blur_count = 0,
    status = CASE WHEN status = 'blocked' THEN 'in_progress' ELSE status END,
    updated_at = now(), version = version + 1
WHERE id = $1;

-- name: ExtendAttemptDeadline :exec
UPDATE exam_attempts
SET deadline_at = deadline_at + $2::interval, updated_at = now(), version = version + 1
WHERE id = $1 AND deadline_at IS NOT NULL;

-- name: ListMonitorRows :many
-- Semua peserta jadwal (anggota group target atau sudah punya attempt) beserta attempt-nya bila ada dan ruangnya: ruang attempt,
-- lalu ruang peserta di event jadwal, lalu ruang jadwal.
WITH sch AS (
    SELECT id, event_id, room_id, retake_enabled, kkm, max_retakes FROM exam_schedules WHERE id = sqlc.arg(schedule_id)::uuid
), members AS (
    SELECT gm.student_id FROM exam_schedule_groups sg
    JOIN group_members gm ON gm.group_id = sg.group_id
    WHERE sg.schedule_id = sqlc.arg(schedule_id)::uuid
    UNION
    SELECT ea.student_id FROM exam_attempts ea WHERE ea.schedule_id = sqlc.arg(schedule_id)::uuid
)
SELECT s.id AS student_id, s.exam_no, s.name AS student_name,
       a.id AS attempt_id,
       COALESCE(a.status, 'not_started')::text AS status,
       COALESCE(a.current_part, 0)::int AS current_part,
       COALESCE(a.blur_count, 0)::int AS blur_count,
       COALESCE(a.blocked, false)::boolean AS blocked,
       a.score, a.started_at, a.deadline_at, a.submitted_at, a.updated_at,
       COALESCE(r.name, '')::text AS room_name,
       ses.id AS session_id,
       COALESCE(ses.name, '')::text AS session_name,
       COALESCE(a.try_no, 1)::int AS try_no,
       COALESCE(a.retake_stopped, false)::boolean AS retake_stopped,
       sch.retake_enabled, sch.kkm, sch.max_retakes,
       EXISTS (SELECT 1 FROM ai_grading_jobs j WHERE j.attempt_id = a.id
               AND j.status IN ('queued', 'running'))::boolean AS ai_pending
FROM members m
JOIN students s ON s.id = m.student_id
CROSS JOIN sch
LEFT JOIN exam_attempts a ON a.schedule_id = sch.id AND a.student_id = s.id
LEFT JOIN event_rooms r ON r.id = COALESCE(
    a.room_id,
    (SELECT rm.room_id FROM event_room_members rm
     JOIN event_rooms er ON er.id = rm.room_id
     WHERE rm.student_id = s.id AND er.event_id = sch.event_id
     ORDER BY er.name LIMIT 1),
    sch.room_id)
LEFT JOIN exam_sessions ses ON ses.id = COALESCE(a.session_id, s.session_id)
ORDER BY s.exam_no;

-- name: CountScheduleParts :one
SELECT count(*)::int FROM exam_schedule_parts WHERE schedule_id = $1;

-- name: ListMonitorRowsByAttempts :many
-- Baris Monitor untuk attempt yang baru berubah (dikirim lewat WebSocket).
SELECT a.schedule_id, s.id AS student_id, s.exam_no, s.name AS student_name,
       a.id AS attempt_id, a.status, a.current_part, a.blur_count, a.blocked, a.score,
       a.started_at, a.deadline_at, a.submitted_at, a.updated_at,
       COALESCE(r.name, '')::text AS room_name,
       (SELECT count(*) FROM exam_schedule_parts p WHERE p.schedule_id = a.schedule_id)::int AS part_total,
       ses.id AS session_id,
       COALESCE(ses.name, '')::text AS session_name,
       a.try_no, a.retake_stopped, sc.retake_enabled, sc.kkm, sc.max_retakes,
       EXISTS (SELECT 1 FROM ai_grading_jobs j WHERE j.attempt_id = a.id
               AND j.status IN ('queued', 'running'))::boolean AS ai_pending
FROM exam_attempts a
JOIN students s ON s.id = a.student_id
JOIN exam_schedules sc ON sc.id = a.schedule_id
LEFT JOIN event_rooms r ON r.id = COALESCE(
    a.room_id,
    (SELECT rm.room_id FROM event_room_members rm
     JOIN event_rooms er ON er.id = rm.room_id
     WHERE rm.student_id = s.id AND er.event_id = sc.event_id
     ORDER BY er.name LIMIT 1),
    sc.room_id)
LEFT JOIN exam_sessions ses ON ses.id = COALESCE(a.session_id, s.session_id)
WHERE a.id = ANY(sqlc.arg(ids)::uuid[]);

-- name: ArchiveAttemptTry :exec
-- Salin percobaan yang selesai ke riwayat sebelum attempt dipakai ulang.
INSERT INTO attempt_tries (attempt_id, try_no, started_at, submitted_at, score, blur_count, answers)
VALUES ($1, $2, $3, $4, $5, $6, $7);

-- name: PrepareRetake :execrows
-- Kosongkan percobaan berjalan untuk percobaan berikutnya: jawaban dan
-- koreksi dihapus, status kembali not_started dengan try_no naik. blur_count
-- dan blocked tidak direset (keputusan D). Hanya attempt yang sudah dinilai
-- dan versinya belum berubah sejak dibaca.
WITH del_answers AS (
    DELETE FROM attempt_answers aa WHERE aa.attempt_id = sqlc.arg(id)::uuid
), del_reviews AS (
    DELETE FROM essay_reviews er WHERE er.attempt_id = sqlc.arg(id)::uuid
)
UPDATE exam_attempts
SET status = 'not_started', current_part = 0, try_no = try_no + 1,
    score = NULL, started_at = NULL, deadline_at = NULL, submitted_at = NULL,
    paused_total_ms = 0, paused_at = NULL, graded_at = NULL,
    updated_at = now(), version = version + 1
WHERE exam_attempts.id = sqlc.arg(id)::uuid
  AND exam_attempts.status = 'graded'
  AND exam_attempts.version = sqlc.arg(expected_version);

-- name: StopRetake :execrows
-- Hentikan ulang (Monitor): peserta tidak diminta mengulang lagi.
UPDATE exam_attempts
SET retake_stopped = true, updated_at = now(), version = version + 1
WHERE id = $1;

-- name: ListAttemptTries :many
SELECT attempt_id, try_no, started_at, submitted_at, score, blur_count, created_at
FROM attempt_tries
WHERE attempt_id = $1
ORDER BY try_no;

-- name: ListAttemptTryAnswers :many
SELECT try_no, submitted_at, answers
FROM attempt_tries
WHERE attempt_id = $1
ORDER BY try_no;

-- name: SetAttemptTryScore :exec
UPDATE attempt_tries SET score = $3 WHERE attempt_id = $1 AND try_no = $2;

-- name: ListStudentRetakeCandidates :many
-- Attempt peserta yang mungkin masih harus diulang: jadwal ulang otomatis,
-- sudah dinilai, belum dihentikan. Sisanya (KKM, kesempatan, jadwal masih
-- bisa dikerjakan) diperiksa di layanan.
SELECT a.id AS attempt_id, a.schedule_id, a.try_no, a.score, a.blocked,
       sc.name AS schedule_name, sc.kkm, sc.max_retakes, sc.exam_date,
       sc.open_session_id, sc.ai_grading
FROM exam_attempts a
JOIN exam_schedules sc ON sc.id = a.schedule_id
WHERE a.student_id = $1
  AND sc.retake_enabled
  AND a.status = 'graded'
  AND NOT a.retake_stopped
ORDER BY a.submitted_at DESC;
