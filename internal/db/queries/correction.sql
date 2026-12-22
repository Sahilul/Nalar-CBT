-- name: ListCorrectableBanks :many
SELECT DISTINCT qb.id, qb.code, qb.name, s.id AS subject_id, s.name AS subject_name
FROM question_banks qb
JOIN subjects s ON s.id = qb.subject_id
JOIN subject_correctors sc ON sc.subject_id = s.id
WHERE sc.user_id = $1
ORDER BY qb.name;

-- name: UpsertEssayReview :one
-- Koreksi dari guru (source bawaan 'guru').
INSERT INTO essay_reviews (attempt_id, question_id, reviewer_id, score, note, agreed)
VALUES ($1, $2, $3, $4, $5, $6)
ON CONFLICT (attempt_id, question_id, reviewer_id) DO UPDATE
SET score = EXCLUDED.score,
    note = EXCLUDED.note,
    agreed = EXCLUDED.agreed,
    updated_at = now()
RETURNING *;

-- name: ListEssayReviews :many
-- Koreksi guru lebih dulu, lalu yang terbaru: pemakai yang mengambil satu
-- koreksi per soal (baris pertama) mendapat nilai guru bila ada.
SELECT er.id, er.attempt_id, er.question_id, er.reviewer_id,
       u.name AS reviewer_name, er.score, er.note, er.agreed, er.updated_at,
       er.source, er.ai_flag, er.ai_model
FROM essay_reviews er
LEFT JOIN users u ON u.id = er.reviewer_id
WHERE er.attempt_id = $1
ORDER BY (er.source = 'guru') DESC, er.updated_at DESC;

-- name: ListCorrectionSchedules :many
-- Jadwal yang punya jawaban koreksi manual dari peserta yang sudah
-- mengumpulkan, dengan jumlah total dan yang sudah dikoreksi. user_id NULL =
-- semua jadwal; terisi = hanya jadwal yang memakai bank milik pengguna atau
-- bank mapel yang ia koreksi.
WITH ans AS (
    SELECT DISTINCT aa.attempt_id, aa.question_id, ea.schedule_id
    FROM attempt_answers aa
    JOIN questions q ON q.id = aa.question_id
    JOIN exam_attempts ea ON ea.id = aa.attempt_id
    WHERE q.question_type = ANY(sqlc.arg(types)::smallint[])
      AND ea.status IN ('submitted', 'graded')
      -- Jawaban kosong (teks hanya spasi, tanpa gambar) tidak perlu dikoreksi;
      -- sama dengan manualBlank di grading.go (daftar spasi = unicode.IsSpace).
      -- Hanya jawaban terbaru yang dilihat.
      AND aa.version = (SELECT max(v.version) FROM attempt_answers v
                        WHERE v.attempt_id = aa.attempt_id AND v.question_id = aa.question_id)
      AND (COALESCE(aa.answer->>'text', '') ~ '[^ \t\n\v\f\r\u0085\u00a0\u1680\u2000-\u200a\u2028\u2029\u202f\u205f\u3000]'
           OR (jsonb_typeof(aa.answer->'images') = 'array' AND jsonb_array_length(aa.answer->'images') > 0))
)
SELECT sc.id, sc.name, e.name AS event_name,
       count(*)::bigint AS total,
       count(*) FILTER (WHERE EXISTS (SELECT 1 FROM essay_reviews er
                                      WHERE er.attempt_id = ans.attempt_id AND er.question_id = ans.question_id))::bigint AS done
FROM ans
JOIN exam_schedules sc ON sc.id = ans.schedule_id
JOIN events e ON e.id = sc.event_id
WHERE sqlc.narg(user_id)::uuid IS NULL OR EXISTS (
    SELECT 1 FROM exam_schedule_parts p
    JOIN question_banks qb ON qb.id = p.bank_id
    WHERE p.schedule_id = sc.id
      AND (qb.author_id = sqlc.narg(user_id)::uuid
           OR qb.subject_id IN (SELECT c.subject_id FROM subject_correctors c WHERE c.user_id = sqlc.narg(user_id)::uuid)))
GROUP BY sc.id, sc.name, e.name
ORDER BY count(*) FILTER (WHERE NOT EXISTS (SELECT 1 FROM essay_reviews er
                                            WHERE er.attempt_id = ans.attempt_id AND er.question_id = ans.question_id)) = 0,
         sc.name;

-- name: CanCorrectSchedule :one
SELECT EXISTS (
    SELECT 1 FROM exam_schedule_parts p
    JOIN question_banks qb ON qb.id = p.bank_id
    WHERE p.schedule_id = sqlc.arg(schedule_id)::uuid
      AND (qb.author_id = sqlc.arg(user_id)::uuid
           OR qb.subject_id IN (SELECT c.subject_id FROM subject_correctors c WHERE c.user_id = sqlc.arg(user_id)::uuid)));

-- name: ListCorrectionItems :many
-- Jawaban koreksi manual satu jadwal (jawaban terbaru per attempt+soal)
-- beserta nilai koreksi terbaru. Saring per soal, per peserta, dan keadaan
-- (keadaan sudah/belum dan halaman disusun di service).
WITH ans AS (
    SELECT DISTINCT ON (a.attempt_id, a.question_id) a.attempt_id, a.question_id, a.answer, a.updated_at
    FROM attempt_answers a
    JOIN exam_attempts x ON x.id = a.attempt_id
    WHERE x.schedule_id = sqlc.arg(schedule_id)::uuid AND x.status IN ('submitted', 'graded')
    ORDER BY a.attempt_id, a.question_id, a.version DESC, a.created_at DESC
)
SELECT ans.attempt_id, ans.question_id, ans.answer, ans.updated_at,
       q.question_type, q.payload, q.answer_key, q.sequence, qb.code AS bank_code,
       ea.student_id, ea.submitted_at, st.exam_no, st.name AS student_name,
       rv.score AS review_score, COALESCE(rv.note, '')::text AS review_note,
       COALESCE(rv.reviewer_name, '')::text AS reviewer_name,
       (rv.updated_at IS NOT NULL)::boolean AS reviewed,
       COALESCE(rv.updated_at, ans.updated_at)::timestamptz AS reviewed_at,
       COALESCE(rv.source, '')::text AS review_source,
       ai.score AS ai_score,
       COALESCE(ai.ai_flag, '')::text AS ai_flag,
       COALESCE(ai.note, '')::text AS ai_note,
       COALESCE(aj.status, '')::text AS ai_status,
       COALESCE(aj.last_error, '')::text AS ai_error
FROM ans
JOIN questions q ON q.id = ans.question_id
JOIN question_banks qb ON qb.id = q.bank_id
JOIN exam_attempts ea ON ea.id = ans.attempt_id
JOIN students st ON st.id = ea.student_id
LEFT JOIN LATERAL (
    SELECT er.score, er.note, u.name AS reviewer_name, er.updated_at, er.source
    FROM essay_reviews er
    LEFT JOIN users u ON u.id = er.reviewer_id
    WHERE er.attempt_id = ans.attempt_id AND er.question_id = ans.question_id
    ORDER BY (er.source = 'guru') DESC, er.updated_at DESC
    LIMIT 1
) rv ON true
-- Nilai, alasan, dan tanda AI tetap tampil sebagai rujukan walau guru sudah
-- menilai; saringan "Perlu dicek" hanya menghitung nilai yang masih dari AI.
LEFT JOIN essay_reviews ai ON ai.attempt_id = ans.attempt_id AND ai.question_id = ans.question_id AND ai.source = 'ai'
LEFT JOIN LATERAL (
    SELECT j.status, j.last_error FROM ai_grading_jobs j
    WHERE j.attempt_id = ans.attempt_id AND j.question_id = ans.question_id AND j.try_no = ea.try_no
    LIMIT 1
) aj ON true
WHERE q.question_type = ANY(sqlc.arg(types)::smallint[])
  -- Jawaban kosong tidak perlu dikoreksi (lihat ListCorrectionSchedules).
  AND (COALESCE(ans.answer->>'text', '') ~ '[^ \t\n\v\f\r\u0085\u00a0\u1680\u2000-\u200a\u2028\u2029\u202f\u205f\u3000]'
       OR (jsonb_typeof(ans.answer->'images') = 'array' AND jsonb_array_length(ans.answer->'images') > 0))
  AND (sqlc.narg(question_id)::uuid IS NULL OR ans.question_id = sqlc.narg(question_id)::uuid)
  AND (sqlc.narg(student_id)::uuid IS NULL OR ea.student_id = sqlc.narg(student_id)::uuid)
ORDER BY qb.code, q.sequence, st.exam_no;

-- name: LockAttemptSubmission :one
-- Mengunci baris attempt supaya reset atau percobaan ulang menunggu koreksi
-- selesai disimpan.
SELECT status, submitted_at FROM exam_attempts WHERE id = $1 FOR UPDATE;

-- name: LockAttemptGrading :exec
-- Kunci per attempt (dilepas saat transaksi selesai) agar simpan koreksi
-- dan hitung nilai tidak saling menimpa.
SELECT pg_advisory_xact_lock(hashtextextended(sqlc.arg(attempt_id)::uuid::text, 0));
