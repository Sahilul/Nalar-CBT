package service

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"nalar/internal/db/gen"
	"nalar/internal/domain/question"
)

// gradingFixture: satu jadwal dengan bank berisi PG (kunci A) dan uraian,
// dibuat satu jam lalu, plus satu attempt yang dikumpulkan 30 menit lalu.
type gradingFixture struct {
	schedule, bank, attempt, pg, essay uuid.UUID
}

func seedGrading(t *testing.T, pool *pgxpool.Pool) gradingFixture {
	t.Helper()
	ctx := context.Background()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatalf("seed: %v", err)
		}
	}
	var f gradingFixture
	f.attempt = seedAttempt(t, pool)
	no := uuid.NewString()[:8]
	var userID, subjectID uuid.UUID
	must(pool.QueryRow(ctx, "SELECT schedule_id FROM exam_attempts WHERE id = $1", f.attempt).Scan(&f.schedule))
	must(pool.QueryRow(ctx, `INSERT INTO users (username, name, password_hash, role_id)
		VALUES ($1, 'Guru', 'x', (SELECT id FROM roles WHERE code = 'admin')) RETURNING id`, "u"+no).Scan(&userID))
	must(pool.QueryRow(ctx, "INSERT INTO subjects (code, name) VALUES ($1, 'Mapel') RETURNING id", "M"+no).Scan(&subjectID))
	must(pool.QueryRow(ctx, "INSERT INTO question_banks (code, name, subject_id, author_id) VALUES ($1, 'Bank', $2, $3) RETURNING id",
		"B"+no, subjectID, userID).Scan(&f.bank))
	_, err := pool.Exec(ctx, "INSERT INTO exam_schedule_parts (schedule_id, bank_id) VALUES ($1, $2)", f.schedule, f.bank)
	must(err)
	must(pool.QueryRow(ctx, `INSERT INTO questions (bank_id, question_type, payload, answer_key, sequence, created_at)
		VALUES ($1, 1, '{"text":"?","options":[{"key":"A","text":"a"},{"key":"B","text":"b"}]}', '{"choice":"A"}', 1, now() - interval '1 hour')
		RETURNING id`, f.bank).Scan(&f.pg))
	must(pool.QueryRow(ctx, `INSERT INTO questions (bank_id, question_type, payload, sequence, created_at)
		VALUES ($1, 2, '{"text":"Jelaskan."}', 2, now() - interval '1 hour') RETURNING id`, f.bank).Scan(&f.essay))
	answer(t, pool, f.attempt, f.pg, `{"choice":"B"}`, 1)
	answer(t, pool, f.attempt, f.essay, `{"text":"  "}`, 1)
	_, err = pool.Exec(ctx, `UPDATE exam_attempts SET status = 'submitted', started_at = now() - interval '50 minutes',
		submitted_at = now() - interval '30 minutes' WHERE id = $1`, f.attempt)
	must(err)
	return f
}

func answer(t *testing.T, pool *pgxpool.Pool, attemptID, questionID uuid.UUID, raw string, version int) {
	t.Helper()
	if _, err := pool.Exec(context.Background(), `INSERT INTO attempt_answers (attempt_id, question_id, answer, version, created_at)
		VALUES ($1, $2, $3::jsonb, $4, now() + make_interval(secs => $5::float8))`, attemptID, questionID, raw, version, float64(version)); err != nil {
		t.Fatalf("jawaban: %v", err)
	}
}

func attemptScore(t *testing.T, pool *pgxpool.Pool, id uuid.UUID) float64 {
	t.Helper()
	var v float64
	if err := pool.QueryRow(context.Background(), "SELECT COALESCE(score, -1)::float8 FROM exam_attempts WHERE id = $1", id).Scan(&v); err != nil {
		t.Fatal(err)
	}
	return v
}

func TestIntegrationRegradeAfterKeyFix(t *testing.T) {
	pool, _, s := newExamEnv(t)
	ctx := context.Background()
	f := seedGrading(t, pool)

	if _, _, err := s.Grade(ctx, f.attempt); err != nil {
		t.Fatalf("grade: %v", err)
	}
	if got := attemptScore(t, pool, f.attempt); got != 0 {
		t.Fatalf("nilai awal = %v, mau 0 (PG salah, uraian kosong)", got)
	}

	// Soal baru setelah peserta mengumpulkan tidak boleh menurunkan nilai.
	if _, err := pool.Exec(ctx, `INSERT INTO questions (bank_id, question_type, payload, answer_key, sequence)
		VALUES ($1, 1, '{"text":"baru","options":[{"key":"A","text":"a"},{"key":"B","text":"b"}]}', '{"choice":"A"}', 3)`, f.bank); err != nil {
		t.Fatal(err)
	}
	if err := s.InvalidatePaket(ctx, f.schedule); err != nil {
		t.Fatal(err)
	}
	// Kunci dibetulkan menjadi B.
	if _, err := pool.Exec(ctx, `UPDATE questions SET answer_key = '{"choice":"B"}' WHERE id = $1`, f.pg); err != nil {
		t.Fatal(err)
	}
	res, err := s.RegradeSchedule(ctx, f.schedule)
	if err != nil {
		t.Fatalf("nilai ulang: %v", err)
	}
	if res.Graded != 1 || res.Pending != 0 || res.Failed != 0 {
		t.Fatalf("hasil nilai ulang = %+v", res)
	}
	if got := attemptScore(t, pool, f.attempt); got != 50 {
		t.Fatalf("nilai setelah nilai ulang = %v, mau 50 (1 dari 2 soal; soal baru diabaikan)", got)
	}
}

func TestIntegrationCorrectionSkipsBlankEssay(t *testing.T) {
	pool, _, _ := newExamEnv(t)
	ctx := context.Background()
	f := seedGrading(t, pool)
	q := gen.New(pool)
	pending := func() int64 {
		t.Helper()
		rows, err := q.ListCorrectionSchedules(ctx, gen.ListCorrectionSchedulesParams{Types: essayTypes})
		if err != nil {
			t.Fatal(err)
		}
		var n int64
		for _, r := range rows {
			n += r.Total - r.Done
		}
		return n
	}
	view := func() int {
		t.Helper()
		v, err := NewCorrectionService(q).View(ctx, f.schedule, CorrectionFilter{})
		if err != nil {
			t.Fatal(err)
		}
		return v.Total
	}
	if n, v := pending(), view(); n != 0 || v != 0 {
		t.Fatalf("uraian kosong: belum dikoreksi = %d, tampil = %d, mau 0", n, v)
	}
	answer(t, pool, f.attempt, f.essay, `{"text":"Fotosintesis adalah ..."}`, 2)
	if n, v := pending(), view(); n != 1 || v != 1 {
		t.Fatalf("uraian terisi: belum dikoreksi = %d, tampil = %d, mau 1", n, v)
	}
	// Dikosongkan lagi (hanya spasi tak terputus dan baris baru).
	answer(t, pool, f.attempt, f.essay, "{\"text\":\" \\n \"}", 3)
	if n, v := pending(), view(); n != 0 || v != 0 {
		t.Fatalf("uraian dikosongkan: belum dikoreksi = %d, tampil = %d, mau 0", n, v)
	}
	answer(t, pool, f.attempt, f.essay, `{"text":"","images":["m1"]}`, 4)
	if n := pending(); n != 1 {
		t.Fatalf("uraian berisi foto: belum dikoreksi = %d, mau 1", n)
	}
}

func TestIntegrationAttemptLockSerializes(t *testing.T) {
	pool, _, s := newExamEnv(t)
	ctx := context.Background()
	id := seedAttempt(t, pool)

	var mu sync.Mutex
	var order []string
	mark := func(v string) { mu.Lock(); order = append(order, v); mu.Unlock() }
	started := make(chan struct{})
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		_ = s.WithAttemptLock(ctx, id, func(*ExamService, *gen.Queries) error {
			close(started)
			mark("a-mulai")
			time.Sleep(200 * time.Millisecond)
			mark("a-selesai")
			return nil
		})
	}()
	<-started
	if err := s.WithAttemptLock(ctx, id, func(*ExamService, *gen.Queries) error {
		mark("b")
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	wg.Wait()
	if len(order) != 3 || order[2] != "b" {
		t.Fatalf("urutan = %v, b harus menunggu a selesai", order)
	}
}

func TestIntegrationStatisticsPopulation(t *testing.T) {
	pool, _, _ := newExamEnv(t)
	ctx := context.Background()
	f := seedGrading(t, pool)
	// Attempt pertama menjawab benar dan dinilai; attempt kedua dinilai tanpa
	// menjawab apa pun (harus dihitung salah).
	answer(t, pool, f.attempt, f.pg, `{"choice":"A"}`, 2)
	if _, err := pool.Exec(ctx, "UPDATE exam_attempts SET status = 'graded', score = 50 WHERE id = $1", f.attempt); err != nil {
		t.Fatal(err)
	}
	var studentID uuid.UUID
	if err := pool.QueryRow(ctx, "INSERT INTO students (exam_no, name, password_hash) VALUES ($1, 'Siswa 2', 'x') RETURNING id",
		"S2"+uuid.NewString()[:6]).Scan(&studentID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO exam_attempts (schedule_id, student_id, status, score, submitted_at)
		VALUES ($1, $2, 'graded', 0, now() - interval '20 minutes')`, f.schedule, studentID); err != nil {
		t.Fatal(err)
	}
	st := NewStatisticService(gen.New(pool))
	if _, err := st.Generate(ctx, f.bank); err != nil {
		t.Fatalf("generate: %v", err)
	}
	items, err := st.Items(ctx, f.bank)
	if err != nil {
		t.Fatal(err)
	}
	for _, it := range items {
		if it.QuestionID != f.pg {
			continue
		}
		if it.SampleSize != 2 || it.CorrectCount != 1 || it.PValue != 0.5 {
			t.Fatalf("PG: sampel %d benar %d p %v, mau 2/1/0.5", it.SampleSize, it.CorrectCount, it.PValue)
		}
		if it.Distractors["(kosong)"] != 1 {
			t.Fatalf("tidak menjawab harus tercatat kosong: %v", it.Distractors)
		}
		return
	}
	t.Fatal("statistik PG tidak ada")
}

// Nilai dari halaman koreksi yang dibuka sebelum reset atau ulang tidak
// boleh menempel ke jawaban percobaan baru.
func TestIntegrationCorrectionRejectsStaleAttempt(t *testing.T) {
	pool, _, _ := newExamEnv(t)
	ctx := context.Background()
	f := seedGrading(t, pool)
	testExec(t, pool, `UPDATE attempt_answers SET answer = '{"text":"jawaban lama"}' WHERE question_id = $1`, f.essay)
	q := gen.New(pool)
	svc := NewCorrectionService(q)

	v, err := svc.View(ctx, f.schedule, CorrectionFilter{})
	if err != nil || len(v.Items) != 1 || v.Items[0].SubmittedAt == nil {
		t.Fatalf("antrean koreksi = %+v err=%v", v.Items, err)
	}
	// Waktu kirim melewati JSON dan form sebelum kembali ke server.
	seen, err := time.Parse(time.RFC3339Nano, v.Items[0].SubmittedAt.Format(time.RFC3339Nano))
	if err != nil {
		t.Fatal(err)
	}
	check := func(when string, want error) {
		t.Helper()
		if err := svc.LockSubmission(ctx, f.attempt, seen); !errors.Is(err, want) {
			t.Fatalf("%s: err = %v, mau %v", when, err, want)
		}
	}
	check("kiriman yang sama", nil)
	testExec(t, pool, "UPDATE exam_attempts SET status = 'graded' WHERE id = $1", f.attempt)
	check("sudah dinilai", nil)
	if err := NewMonitorService(pool).ResetAttempt(ctx, f.attempt); err != nil {
		t.Fatal(err)
	}
	check("setelah reset", ErrStaleReview)
	testExec(t, pool, "UPDATE exam_attempts SET status = 'in_progress', submitted_at = NULL WHERE id = $1", f.attempt)
	check("percobaan baru berjalan", ErrStaleReview)
	testExec(t, pool, "UPDATE exam_attempts SET status = 'submitted', submitted_at = now() WHERE id = $1", f.attempt)
	check("percobaan baru dikumpulkan", ErrStaleReview)
}

// Paket membawa item mengurutkan dalam urutan kunci, walau tersimpan lain.
func TestIntegrationPaketOrderingItems(t *testing.T) {
	pool, _, s := newExamEnv(t)
	ctx := context.Background()
	f := seedGrading(t, pool)
	testExec(t, pool, `UPDATE questions SET question_type = 7, payload = '{"text":"Urutkan","items":["c","a","b"]}',
		answer_key = '{"order":["a","b","c"]}' WHERE id = $1`, f.essay)
	paket, err := s.BuildPaket(ctx, f.schedule, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	for _, q := range paket.Parts[0].Questions {
		var p question.Payload
		if err := json.Unmarshal(q.Payload, &p); err != nil || p.Text == "" {
			t.Fatalf("payload %s: %v", q.Payload, err)
		}
		if want := map[int16][]string{7: {"a", "b", "c"}}[q.Type]; !slices.Equal(p.Items, want) {
			t.Fatalf("tipe %d: item = %v, mau %v", q.Type, p.Items, want)
		}
	}
}
