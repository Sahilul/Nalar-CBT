-- Data contoh untuk melihat tampilan siswa (akun DEMO001 / Demo1234).
-- Aman dijalankan berulang: data DEMO-* lama dihapus dulu.
-- Jalankan: make seed-demo
--   atau: docker compose exec -T postgres psql -U nalar -d nalar -f - < scripts/seed-demo.sql
BEGIN;

-- Bersihkan data demo lama.
DELETE FROM events WHERE code LIKE 'DEMO-%';
DELETE FROM questions WHERE bank_id IN (SELECT id FROM question_banks WHERE code LIKE 'DEMO-%');
DELETE FROM question_banks WHERE code LIKE 'DEMO-%';
DELETE FROM subjects WHERE code LIKE 'DEMO-%';

CREATE TEMP TABLE demo_bank (code text PRIMARY KEY, id uuid) ON COMMIT DROP;

-- Mapel + bank soal.
WITH subj AS (
  INSERT INTO subjects (code, name) VALUES
    ('DEMO-MTK', 'Matematika (Demo)'),
    ('DEMO-BIN', 'Bahasa Indonesia (Demo)'),
    ('DEMO-IPA', 'IPA (Demo)'),
    ('DEMO-BIG', 'Bahasa Inggris (Demo)'),
    ('DEMO-SEJ', 'Sejarah (Demo)'),
    ('DEMO-PKN', 'PKn (Demo)')
  RETURNING id, code, name
), bank AS (
  INSERT INTO question_banks (code, name, subject_id, author_id)
  SELECT code, 'Bank ' || name, id,
         (SELECT id FROM users ORDER BY created_at LIMIT 1)
  FROM subj
  RETURNING id, code
)
INSERT INTO demo_bank SELECT code, id FROM bank;

-- Helper pilihan ganda: teks soal, 4 opsi, kunci.
CREATE TEMP TABLE demo_q (bank text, seq int, qtype smallint, payload jsonb, akey jsonb) ON COMMIT DROP;

INSERT INTO demo_q VALUES
-- Matematika: campuran tipe soal.
('DEMO-MTK', 1, 1, '{"text":"<p>Hasil dari 12 × 8 adalah ...</p>","options":[{"key":"A","text":"86"},{"key":"B","text":"96"},{"key":"C","text":"98"},{"key":"D","text":"106"}]}', '{"choice":"B"}'),
('DEMO-MTK', 2, 1, '{"text":"<p>Akar kuadrat dari 144 adalah ...</p>","options":[{"key":"A","text":"11"},{"key":"B","text":"12"},{"key":"C","text":"13"},{"key":"D","text":"14"}]}', '{"choice":"B"}'),
('DEMO-MTK', 3, 4, '{"text":"<p>Pilih semua bilangan prima.</p>","options":[{"key":"A","text":"2"},{"key":"B","text":"9"},{"key":"C","text":"11"},{"key":"D","text":"15"}]}', '{"choices":["A","C"]}'),
('DEMO-MTK', 4, 6, '{"text":"<p>Keliling persegi dengan sisi 7 cm adalah ... cm.</p>"}', '{"texts":["28"]}'),
('DEMO-MTK', 5, 8, '{"text":"<p>Tentukan benar atau salah.</p>","statements":[{"text":"0,5 sama dengan 1/2"},{"text":"3² = 6"}]}', '{"booleans":[true,false]}'),
('DEMO-MTK', 6, 7, '{"text":"<p>Urutkan dari yang terkecil.</p>","items":["0,75","1/4","0,5"]}', '{"order":["1/4","0,5","0,75"]}'),
('DEMO-MTK', 7, 1, '{"text":"<p>Jika x + 5 = 12, maka x = ...</p>","options":[{"key":"A","text":"5"},{"key":"B","text":"6"},{"key":"C","text":"7"},{"key":"D","text":"17"}]}', '{"choice":"C"}'),
('DEMO-MTK', 8, 2, '{"text":"<p>Jelaskan cara menghitung luas lingkaran berjari-jari 7 cm.</p>"}', '{"reference":"L = π r² = 22/7 × 7 × 7 = 154 cm²"}'),
-- Bahasa Indonesia.
('DEMO-BIN', 1, 1, '{"text":"<p>Kata baku yang tepat adalah ...</p>","options":[{"key":"A","text":"Apotik"},{"key":"B","text":"Apotek"},{"key":"C","text":"Apotiek"},{"key":"D","text":"Apothek"}]}', '{"choice":"B"}'),
('DEMO-BIN', 2, 1, '{"text":"<p>Sinonim kata <em>cerdas</em> adalah ...</p>","options":[{"key":"A","text":"Pandai"},{"key":"B","text":"Malas"},{"key":"C","text":"Lambat"},{"key":"D","text":"Ragu"}]}', '{"choice":"A"}'),
('DEMO-BIN', 3, 5, '{"text":"<p>Jodohkan kata dengan lawan katanya.</p>","pairs":[{"left":"Tinggi","right":"Rendah"},{"left":"Panas","right":"Dingin"},{"left":"Cepat","right":"Lambat"}]}', '{"pairs":[{"left":"Tinggi","right":"Rendah"},{"left":"Panas","right":"Dingin"},{"left":"Cepat","right":"Lambat"}]}'),
('DEMO-BIN', 4, 6, '{"text":"<p>Ibu kota provinsi Jawa Barat adalah ...</p>"}', '{"texts":["Bandung","bandung"]}'),
('DEMO-BIN', 5, 2, '{"text":"<p>Tuliskan satu paragraf pendek tentang kegiatanmu di sekolah.</p>"}', '{"reference":"Paragraf berisi kalimat utama dan kalimat penjelas."}'),
-- IPA.
('DEMO-IPA', 1, 1, '{"text":"<p>Planet terdekat dengan Matahari adalah ...</p>","options":[{"key":"A","text":"Venus"},{"key":"B","text":"Bumi"},{"key":"C","text":"Merkurius"},{"key":"D","text":"Mars"}]}', '{"choice":"C"}'),
('DEMO-IPA', 2, 1, '{"text":"<p>Zat hijau daun disebut ...</p>","options":[{"key":"A","text":"Klorofil"},{"key":"B","text":"Stomata"},{"key":"C","text":"Xilem"},{"key":"D","text":"Floem"}]}', '{"choice":"A"}'),
-- Bahasa Inggris.
('DEMO-BIG', 1, 1, '{"text":"<p>The opposite of <em>happy</em> is ...</p>","options":[{"key":"A","text":"Glad"},{"key":"B","text":"Sad"},{"key":"C","text":"Kind"},{"key":"D","text":"Brave"}]}', '{"choice":"B"}'),
-- Sejarah & PKn (sudah selesai dikerjakan).
('DEMO-SEJ', 1, 1, '{"text":"<p>Proklamasi kemerdekaan Indonesia dibacakan pada tahun ...</p>","options":[{"key":"A","text":"1942"},{"key":"B","text":"1945"},{"key":"C","text":"1949"},{"key":"D","text":"1950"}]}', '{"choice":"B"}'),
('DEMO-PKN', 1, 1, '{"text":"<p>Dasar negara Indonesia adalah ...</p>","options":[{"key":"A","text":"UUD 1945"},{"key":"B","text":"Pancasila"},{"key":"C","text":"Bhinneka Tunggal Ika"},{"key":"D","text":"Tap MPR"}]}', '{"choice":"B"}');

INSERT INTO questions (bank_id, question_type, payload, answer_key, sequence)
SELECT b.id, q.qtype, q.payload, q.akey, q.seq
FROM demo_q q JOIN demo_bank b ON b.code = q.bank;

-- Kegiatan ujian hari ini dengan dua sif (Master > Sesi, docs/spec/sesi-ulang.md).
-- DEMO001 ikut Sesi 1.
INSERT INTO events (code, name, starts_on, ends_on, is_active)
VALUES ('DEMO-PAS', 'Penilaian Akhir Semester (Demo)', CURRENT_DATE - 1, CURRENT_DATE + 7, true);

INSERT INTO exam_sessions (code, name, position)
VALUES ('1', 'Sesi 1', 1), ('2', 'Sesi 2', 2)
ON CONFLICT (code) DO NOTHING;

UPDATE students SET session_id = (SELECT id FROM exam_sessions WHERE code = '1')
WHERE exam_no = 'DEMO001';

CREATE TEMP TABLE demo_sched (key text PRIMARY KEY, id uuid) ON COMMIT DROP;

-- key | nama | sesi dibuka (kosong = Tertutup) | jam mulai | durasi | min selesai | pakai token | tampil nilai
-- Untuk DEMO001 (Sesi 1): Matematika dan Bahasa Indonesia bisa dimulai,
-- Bahasa Inggris menunggu dibuka, IPA sedang dibuka untuk Sesi 2.
WITH spec(key, name, sess, start, dur, minsub, use_tok, show_res) AS (VALUES
  ('mtk', 'Matematika',        'Sesi 1', '07:30', 90, 10, true,  false),
  ('bin', 'Bahasa Indonesia',  'Sesi 1', '09:30', 60,  0, false, true),
  ('big', 'Bahasa Inggris',    '',       '10:45', 60,  0, true,  false),
  ('ipa', 'IPA',               'Sesi 2', '13:00', 45,  0, true,  false),
  ('sej', 'Sejarah',           'Sesi 1', '07:30', 60,  0, false, true),
  ('pkn', 'PKn',               'Sesi 1', '09:00', 60,  0, false, false)
), ins AS (
  INSERT INTO exam_schedules (event_id, exam_date, start_time, open_session_id, name, duration_min,
                              min_submit_min, use_token, show_result)
  SELECT e.id, (now() AT TIME ZONE 'Asia/Jakarta')::date, sp.start::time, s.id, sp.name, sp.dur,
         sp.minsub, sp.use_tok, sp.show_res
  FROM spec sp
  JOIN events e ON e.code = 'DEMO-PAS'
  LEFT JOIN exam_sessions s ON s.name = sp.sess
  RETURNING id, name
)
INSERT INTO demo_sched
SELECT sp.key, ins.id FROM ins JOIN spec sp ON sp.name = ins.name;

-- Bank soal tiap jadwal (satu jadwal satu bank).
INSERT INTO exam_schedule_parts (schedule_id, bank_id, position)
SELECT s.id, b.id, p.pos
FROM (VALUES ('mtk','DEMO-MTK',1), ('bin','DEMO-BIN',1),
             ('big','DEMO-BIG',1), ('ipa','DEMO-IPA',1), ('sej','DEMO-SEJ',1),
             ('pkn','DEMO-PKN',1)) AS p(sk, bk, pos)
JOIN demo_sched s ON s.key = p.sk
JOIN demo_bank b ON b.code = p.bk;

-- Group demo berisi DEMO001, menjadi target semua jadwal demo.
INSERT INTO groups (name)
SELECT 'Demo peserta' WHERE NOT EXISTS (SELECT 1 FROM groups WHERE name = 'Demo peserta');
INSERT INTO group_members (group_id, student_id)
SELECT g.id, st.id FROM groups g, students st
WHERE g.name = 'Demo peserta' AND st.exam_no = 'DEMO001'
ON CONFLICT DO NOTHING;
INSERT INTO exam_schedule_groups (schedule_id, group_id)
SELECT s.id, g.id FROM demo_sched s, groups g WHERE g.name = 'Demo peserta'
ON CONFLICT DO NOTHING;

-- Riwayat: Sejarah sudah dinilai (nilai tampil), PKn sudah dikumpulkan (nilai disembunyikan).
INSERT INTO exam_attempts (schedule_id, student_id, status, started_at, deadline_at,
                           submitted_at, graded_at, score)
SELECT s.id, st.id, a.status,
       now() - interval '4 hours' + a.off,
       now() - interval '3 hours' + a.off,
       now() - interval '3 hours 20 minutes' + a.off,
       CASE WHEN a.status = 'graded' THEN now() - interval '3 hours' + a.off END,
       a.score
FROM (VALUES ('sej', 'graded',    interval '0',          85.5::numeric),
             ('pkn', 'submitted', interval '30 minutes', NULL::numeric)) AS a(sk, status, off, score)
JOIN demo_sched s ON s.key = a.sk
CROSS JOIN students st WHERE st.exam_no = 'DEMO001';

-- Token ujian global DEMO01 (docs/spec/token-global.md): token aktif lama
-- diganti; berganti otomatis sesuai setting interval.
UPDATE exam_tokens SET replaced_at = now() WHERE replaced_at IS NULL AND revoked_at IS NULL;
INSERT INTO exam_tokens (token, kind, starts_at) VALUES ('DEMO01', 'manual', now());

COMMIT;

SELECT sc.name, CASE WHEN sc.use_token THEN 'wajib (DEMO01)' ELSE '-' END AS token,
       COALESCE(sess.name || ' dibuka', 'Tertutup') AS sesi,
       (SELECT count(*) FROM exam_schedule_parts p WHERE p.schedule_id = sc.id) AS part,
       COALESCE((SELECT a.status FROM exam_attempts a WHERE a.schedule_id = sc.id LIMIT 1), 'belum') AS status
FROM exam_schedules sc
JOIN events e ON e.id = sc.event_id AND e.code = 'DEMO-PAS'
LEFT JOIN exam_sessions sess ON sess.id = sc.open_session_id
ORDER BY sc.name;
