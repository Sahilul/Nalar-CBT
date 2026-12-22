package service

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"nalar/internal/db/gen"
	"nalar/internal/domain/attempt"
	"nalar/internal/exam"
)

// retakeFixture: jadwal ulang otomatis (KKM 75, maksimal 1 kali ulang) hari
// ini dengan sesi peserta dibuka, bank berisi dua PG berkunci A.
type retakeFixture struct {
	schedule, student, attempt, q1, q2 uuid.UUID
}

func seedRetake(t *testing.T, pool *pgxpool.Pool) retakeFixture {
	t.Helper()
	ctx := context.Background()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatalf("seed: %v", err)
		}
	}
	var f retakeFixture
	f.attempt = seedAttempt(t, pool)
	no := uuid.NewString()[:8]
	var userID, subjectID, bankID, sessionID uuid.UUID
	must(pool.QueryRow(ctx, "SELECT schedule_id, student_id FROM exam_attempts WHERE id = $1", f.attempt).Scan(&f.schedule, &f.student))
	must(pool.QueryRow(ctx, `INSERT INTO users (username, name, password_hash, role_id)
		VALUES ($1, 'Guru', 'x', (SELECT id FROM roles WHERE code = 'admin')) RETURNING id`, "u"+no).Scan(&userID))
	must(pool.QueryRow(ctx, "INSERT INTO subjects (code, name) VALUES ($1, 'Mapel') RETURNING id", "M"+no).Scan(&subjectID))
	must(pool.QueryRow(ctx, "INSERT INTO question_banks (code, name, subject_id, author_id) VALUES ($1, 'Bank', $2, $3) RETURNING id",
		"B"+no, subjectID, userID).Scan(&bankID))
	_, err := pool.Exec(ctx, "INSERT INTO exam_schedule_parts (schedule_id, bank_id) VALUES ($1, $2)", f.schedule, bankID)
	must(err)
	for i, id := range []*uuid.UUID{&f.q1, &f.q2} {
		must(pool.QueryRow(ctx, `INSERT INTO questions (bank_id, question_type, payload, answer_key, sequence, created_at)
			VALUES ($1, 1, '{"text":"?","options":[{"key":"A","text":"a"},{"key":"B","text":"b"}]}', '{"choice":"A"}', $2, now() - interval '1 hour')
			RETURNING id`, bankID, i+1).Scan(id))
	}
	must(pool.QueryRow(ctx, "INSERT INTO exam_sessions (code, name) VALUES ($1, 'Sesi 1') RETURNING id", "S"+no).Scan(&sessionID))
	_, err = pool.Exec(ctx, "UPDATE students SET session_id = $1 WHERE id = $2", sessionID, f.student)
	must(err)
	_, err = pool.Exec(ctx, `UPDATE exam_schedules SET retake_enabled = true, kkm = 75, max_retakes = 1,
		duration_min = 30, exam_date = $2, open_session_id = $3 WHERE id = $1`, f.schedule, Today(), sessionID)
	must(err)
	return f
}

// finishTry memulai (bila perlu), mengisi jawaban, mengumpulkan, dan menilai.
func finishTry(t *testing.T, s *ExamService, pool *pgxpool.Pool, f retakeFixture, a1, a2 string, version int) float64 {
	t.Helper()
	ctx := context.Background()
	cur, err := s.GetAttempt(ctx, f.attempt)
	if err != nil {
		t.Fatal(err)
	}
	if cur.Status == attempt.StatusNotStarted {
		if _, err := s.StartAttempt(ctx, f.attempt, 30*time.Minute, 0); err != nil {
			t.Fatalf("mulai: %v", err)
		}
	}
	answer(t, pool, f.attempt, f.q1, `{"choice":"`+a1+`"}`, version)
	answer(t, pool, f.attempt, f.q2, `{"choice":"`+a2+`"}`, version)
	if _, err := s.ApplyEvent(ctx, f.attempt, attempt.EventSubmit, 0); err != nil {
		t.Fatalf("kumpul: %v", err)
	}
	score, manual, err := s.Grade(ctx, f.attempt)
	if err != nil || manual {
		t.Fatalf("nilai: %v manual=%v", err, manual)
	}
	return score
}

func TestIntegrationRetakeFlow(t *testing.T) {
	pool, _, s := newExamEnv(t)
	ctx := context.Background()
	f := seedRetake(t, pool)
	cfg, err := s.GetScheduleConfig(ctx, f.schedule)
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.RetakeEnabled || cfg.KKM != 75 || cfg.MaxRetakes != 1 {
		t.Fatalf("config = %+v", cfg)
	}

	// Percobaan 1: satu benar dari dua = 50, di bawah KKM.
	if got := finishTry(t, s, pool, f, "A", "B", 1); got != 50 {
		t.Fatalf("nilai percobaan 1 = %v, mau 50", got)
	}
	testExec(t, pool, "UPDATE exam_attempts SET blur_count = 2 WHERE id = $1", f.attempt)
	att, _ := s.GetAttempt(ctx, f.attempt)
	if st, ok := RetakeFor(cfg, att); !ok || st.Status != attempt.RetakeCanRetake || st.TriesLeft != 1 {
		t.Fatalf("keadaan setelah percobaan 1 = %+v ok=%v", st, ok)
	}
	pend, err := s.PendingRetakes(ctx, f.student)
	if err != nil || len(pend) != 1 || pend[0].ScheduleID != f.schedule || pend[0].Score != 50 {
		t.Fatalf("PendingRetakes = %+v err=%v", pend, err)
	}

	// Mulai percobaan 2.
	got, err := s.Retake(ctx, f.attempt, cfg)
	if err != nil {
		t.Fatalf("ulang: %v", err)
	}
	if got.Status != attempt.StatusInProgress || got.TryNo != 2 || got.Score != nil || got.BlurCount != 2 {
		t.Fatalf("attempt setelah ulang: status=%s try=%d score=%v blur=%d", got.Status, got.TryNo, got.Score, got.BlurCount)
	}
	if got.DeadlineAt == nil || got.StartedAt == nil || got.DeadlineAt.Sub(*got.StartedAt) != 30*time.Minute {
		t.Fatalf("tenggat percobaan 2 = %v - %v, mau 30 menit penuh", got.StartedAt, got.DeadlineAt)
	}
	var nAns int
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM attempt_answers WHERE attempt_id = $1", f.attempt).Scan(&nAns); err != nil || nAns != 0 {
		t.Fatalf("jawaban tersisa = %d (err %v), mau 0", nAns, err)
	}
	tries, err := s.ListTries(ctx, f.attempt)
	if err != nil || len(tries) != 1 || tries[0].TryNo != 1 || tries[0].Score == nil || *tries[0].Score != 50 || tries[0].BlurCount != 2 {
		t.Fatalf("riwayat = %+v err=%v", tries, err)
	}
	var saved []triedAnswer
	var raw []byte
	if err := pool.QueryRow(ctx, "SELECT answers FROM attempt_tries WHERE attempt_id = $1 AND try_no = 1", f.attempt).Scan(&raw); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &saved); err != nil || len(saved) != 2 {
		t.Fatalf("salinan jawaban = %s err=%v", raw, err)
	}
	// Ulang lagi selagi berjalan ditolak.
	if _, err := s.Retake(ctx, f.attempt, cfg); !errors.Is(err, ErrRetakeNotAllowed) {
		t.Fatalf("ulang saat berjalan: err = %v, mau ErrRetakeNotAllowed", err)
	}
	// Jawaban dari antrean percobaan 1 ditolak.
	if _, err := s.SaveAnswerChecked(ctx, AnswerInput{AttemptID: f.attempt, QuestionID: f.q1, Answer: json.RawMessage(`{"choice":"B"}`), ClientSeq: 9, TryNo: 1}); !errors.Is(err, ErrStaleTry) {
		t.Fatalf("jawaban percobaan lama: err = %v, mau ErrStaleTry", err)
	}
	if _, err := s.SaveAnswerChecked(ctx, AnswerInput{AttemptID: f.attempt, QuestionID: f.q1, Answer: json.RawMessage(`{"choice":"B"}`), ClientSeq: 10, TryNo: 2}); err != nil {
		t.Fatalf("jawaban percobaan 2: %v", err)
	}
	// Antrean percobaan 1 yang baru di-flush worker tidak boleh masuk.
	old := exam.AutosaveEntry{AttemptID: f.attempt.String(), QuestionID: f.q2.String(), Answer: json.RawMessage(`{"choice":"B"}`), Version: 3, At: got.StartedAt.Add(-time.Minute)}
	if errs := s.FlushAnswers(ctx, []exam.AutosaveEntry{old}); errs[0] != nil {
		t.Fatalf("flush: %v", errs[0])
	}
	if err := s.q.UpsertAnswer(ctx, gen.UpsertAnswerParams{AttemptID: f.attempt, QuestionID: f.q2, Answer: old.Answer, Version: 4, At: old.At}); err != nil {
		t.Fatalf("upsert langsung: %v", err)
	}
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM attempt_answers WHERE attempt_id = $1 AND question_id = $2", f.attempt, f.q2).Scan(&nAns); err != nil || nAns != 0 {
		t.Fatalf("jawaban lama masuk percobaan baru: %d (err %v)", nAns, err)
	}

	// Percobaan 2 lebih buruk (0): nilai akhir tetap tertinggi (50) dan
	// kesempatan habis.
	if _, err := pool.Exec(ctx, "DELETE FROM attempt_answers WHERE attempt_id = $1", f.attempt); err != nil {
		t.Fatal(err)
	}
	if got := finishTry(t, s, pool, f, "B", "B", 20); got != 0 {
		t.Fatalf("nilai percobaan 2 = %v, mau 0", got)
	}
	if got := attemptScore(t, pool, f.attempt); got != 50 {
		t.Fatalf("nilai akhir = %v, mau 50 (tertinggi)", got)
	}
	att, _ = s.GetAttempt(ctx, f.attempt)
	if st, _ := RetakeFor(cfg, att); st.Status != attempt.RetakeExhausted {
		t.Fatalf("keadaan setelah percobaan 2 = %+v, mau exhausted", st)
	}
	if _, err := s.Retake(ctx, f.attempt, cfg); !errors.Is(err, ErrRetakeNotAllowed) {
		t.Fatalf("ulang setelah habis: err = %v", err)
	}
	if pend, _ := s.PendingRetakes(ctx, f.student); len(pend) != 0 {
		t.Fatalf("PendingRetakes setelah habis = %+v, mau kosong (jadwal lain terbuka)", pend)
	}

	// Nilai ulang tetap memakai nilai tertinggi.
	if _, err := s.RegradeSchedule(ctx, f.schedule); err != nil {
		t.Fatal(err)
	}
	if got := attemptScore(t, pool, f.attempt); got != 50 {
		t.Fatalf("nilai akhir setelah nilai ulang = %v, mau 50", got)
	}

	// Reset menghapus riwayat.
	if err := NewMonitorService(gen.New(pool)).ResetAttempt(ctx, f.attempt); err != nil {
		t.Fatal(err)
	}
	att, _ = s.GetAttempt(ctx, f.attempt)
	if att.TryNo != 1 || att.Status != attempt.StatusNotStarted {
		t.Fatalf("setelah reset: try=%d status=%s", att.TryNo, att.Status)
	}
	if tries, _ := s.ListTries(ctx, f.attempt); len(tries) != 0 {
		t.Fatalf("riwayat setelah reset = %+v", tries)
	}
}

func TestIntegrationRetakePassAndStop(t *testing.T) {
	pool, _, s := newExamEnv(t)
	ctx := context.Background()
	f := seedRetake(t, pool)
	cfg, _ := s.GetScheduleConfig(ctx, f.schedule)
	finishTry(t, s, pool, f, "B", "B", 1)

	// Hentikan ulang: tidak lagi diminta mengulang, jadwal lain terbuka.
	if err := s.StopRetake(ctx, f.attempt); err != nil {
		t.Fatal(err)
	}
	att, _ := s.GetAttempt(ctx, f.attempt)
	if st, _ := RetakeFor(cfg, att); st.Status != attempt.RetakeStopped {
		t.Fatalf("keadaan setelah dihentikan = %+v", st)
	}
	if pend, _ := s.PendingRetakes(ctx, f.student); len(pend) != 0 {
		t.Fatalf("PendingRetakes setelah dihentikan = %+v", pend)
	}
	if _, err := s.Retake(ctx, f.attempt, cfg); !errors.Is(err, ErrRetakeNotAllowed) {
		t.Fatalf("ulang setelah dihentikan: err = %v", err)
	}

	// Jadwal lain: tanpa ulang otomatis, jadwal tidak ikut.
	testExec(t, pool, "UPDATE exam_attempts SET retake_stopped = false WHERE id = $1", f.attempt)
	testExec(t, pool, "UPDATE exam_schedules SET retake_enabled = false WHERE id = $1", f.schedule)
	if pend, _ := s.PendingRetakes(ctx, f.student); len(pend) != 0 {
		t.Fatalf("PendingRetakes tanpa ulang otomatis = %+v", pend)
	}
	testExec(t, pool, "UPDATE exam_schedules SET retake_enabled = true WHERE id = $1", f.schedule)

	// Sesi ditutup: kunci lepas sendiri.
	testExec(t, pool, "UPDATE exam_schedules SET open_session_id = NULL WHERE id = $1", f.schedule)
	if pend, _ := s.PendingRetakes(ctx, f.student); len(pend) != 0 {
		t.Fatalf("PendingRetakes saat sesi ditutup = %+v", pend)
	}

	// Lulus di percobaan 2.
	testExec(t, pool, "UPDATE exam_schedules SET open_session_id = (SELECT session_id FROM students WHERE id = $2) WHERE id = $1", f.schedule, f.student)
	cfg, _ = s.GetScheduleConfig(ctx, f.schedule)
	if _, err := s.Retake(ctx, f.attempt, cfg); err != nil {
		t.Fatalf("ulang: %v", err)
	}
	if got := finishTry(t, s, pool, f, "A", "A", 20); got != 100 {
		t.Fatalf("nilai percobaan 2 = %v", got)
	}
	att, _ = s.GetAttempt(ctx, f.attempt)
	if st, _ := RetakeFor(cfg, att); st.Status != attempt.RetakePassed || *att.Score != 100 {
		t.Fatalf("keadaan = %+v nilai=%v, mau passed 100", st, att.Score)
	}
}

func TestIntegrationScheduleRetakeValidation(t *testing.T) {
	pool, _, _ := newExamEnv(t)
	ctx := context.Background()
	f := seedGrading(t, pool) // bank berisi PG dan uraian
	ev := NewEventService(pool)
	sc, err := ev.GetSchedule(ctx, f.schedule)
	if err != nil {
		t.Fatal(err)
	}
	var groupID uuid.UUID
	if err := pool.QueryRow(ctx, "INSERT INTO groups (name) VALUES ('Kelas') RETURNING id").Scan(&groupID); err != nil {
		t.Fatal(err)
	}
	in := ScheduleInput{
		EventID: sc.EventID.String(), Name: "Jadwal", DurationMin: 30, ExamDate: Today().Time.Format("2006-01-02"),
		StartTime: "07:30", BankID: f.bank.String(), GroupIDs: []string{groupID.String()}, RetakeEnabled: true, KKM: "75",
	}
	if err := ev.UpdateSchedule(ctx, f.schedule, in); err == nil || !errors.Is(err, ErrValidation) {
		t.Fatalf("bank berisi uraian: err = %v, mau ErrValidation", err)
	}

	// Uraian boleh bila jadwal memakai Koreksi AI dan semua soalnya punya
	// jawaban rujukan atau pedoman.
	fake := newFakeAI(t)
	aiSvc := NewAIService(pool, nil, nil, nil)
	aiSvc.SetHTTPClient(fake.srv.Client())
	if _, _, err := aiSvc.SaveSettings(ctx, AISettingsInput{Enabled: true, Format: "openai", BaseURL: fake.srv.URL + "/v1", Model: "m"}, uuid.Nil); err != nil {
		t.Fatalf("pengaturan AI: %v", err)
	}
	ev.SetAI(aiSvc)
	if err := ev.UpdateSchedule(ctx, f.schedule, in); err == nil || !strings.Contains(err.Error(), "Koreksi AI") {
		t.Fatalf("AI aktif, jadwal tanpa Koreksi AI: err = %v", err)
	}
	in.AIGrading = true
	if err := ev.UpdateSchedule(ctx, f.schedule, in); err == nil || !strings.Contains(err.Error(), "1 soal Uraian") {
		t.Fatalf("uraian tanpa rujukan: err = %v", err)
	}
	testExec(t, pool, `UPDATE questions SET answer_key = '{"rubric":"Skor 100 bila lengkap."}' WHERE id = $1`, f.essay)
	if err := ev.UpdateSchedule(ctx, f.schedule, in); err != nil {
		t.Fatalf("uraian dengan pedoman dan Koreksi AI: %v", err)
	}
	if sc, _ := ev.GetSchedule(ctx, f.schedule); !sc.AIGrading || !sc.RetakeEnabled {
		t.Fatalf("tersimpan: ai=%v ulang=%v", sc.AIGrading, sc.RetakeEnabled)
	}
	testExec(t, pool, `UPDATE questions SET payload = '{"text":"Lihat <img src=\"data:image/png;base64,AQID\">"}' WHERE id = $1`, f.essay)
	if err := ev.UpdateSchedule(ctx, f.schedule, in); err == nil || !strings.Contains(err.Error(), "bergambar") {
		t.Fatalf("uraian bergambar tanpa vision: err = %v", err)
	}
	in.AIGrading = false
	ev.SetAI(nil)
	testExec(t, pool, "DELETE FROM questions WHERE id = $1", f.essay)
	in.KKM = ""
	if err := ev.UpdateSchedule(ctx, f.schedule, in); err == nil || !errors.Is(err, ErrValidation) {
		t.Fatalf("KKM kosong: err = %v, mau ErrValidation", err)
	}
	in.KKM = "101"
	if err := ev.UpdateSchedule(ctx, f.schedule, in); err == nil || !errors.Is(err, ErrValidation) {
		t.Fatalf("KKM 101: err = %v, mau ErrValidation", err)
	}
	in.KKM, in.MaxRetakes = "72,5", 3
	if err := ev.UpdateSchedule(ctx, f.schedule, in); err != nil {
		t.Fatalf("simpan: %v", err)
	}
	sc, _ = ev.GetSchedule(ctx, f.schedule)
	if !sc.RetakeEnabled || sc.KKM != 72.5 || sc.MaxRetakes != 3 {
		t.Fatalf("tersimpan = %v %v %v", sc.RetakeEnabled, sc.KKM, sc.MaxRetakes)
	}
	id, err := ev.DuplicateSchedule(ctx, f.schedule)
	if err != nil {
		t.Fatal(err)
	}
	dup, _ := ev.GetSchedule(ctx, id)
	if !dup.RetakeEnabled || dup.KKM != 72.5 || dup.MaxRetakes != 3 {
		t.Fatalf("salinan = %v %v %v", dup.RetakeEnabled, dup.KKM, dup.MaxRetakes)
	}
}

func testExec(t *testing.T, pool *pgxpool.Pool, sql string, args ...any) {
	t.Helper()
	if _, err := pool.Exec(context.Background(), sql, args...); err != nil {
		t.Fatalf("exec %q: %v", sql, err)
	}
}

// Kunci yang dibetulkan berlaku juga untuk percobaan lama, termasuk selagi
// peserta mengerjakan percobaan berikutnya.
func TestIntegrationRegradeArchivedTries(t *testing.T) {
	pool, _, s := newExamEnv(t)
	ctx := context.Background()
	f := seedRetake(t, pool)
	cfg, err := s.GetScheduleConfig(ctx, f.schedule)
	if err != nil {
		t.Fatal(err)
	}
	if got := finishTry(t, s, pool, f, "B", "A", 1); got != 50 {
		t.Fatalf("nilai percobaan 1 = %v, mau 50", got)
	}
	if _, err := s.Retake(ctx, f.attempt, cfg); err != nil {
		t.Fatal(err)
	}

	testExec(t, pool, `UPDATE questions SET answer_key = '{"choice":"B"}' WHERE id = $1`, f.q1)
	regrade := func(wantTry1 float64) {
		t.Helper()
		res, err := s.RegradeSchedule(ctx, f.schedule)
		if err != nil || res.Failed != 0 {
			t.Fatalf("nilai ulang: %+v err=%v", res, err)
		}
		tries, err := s.ListTries(ctx, f.attempt)
		if err != nil || len(tries) != 1 || tries[0].Score == nil || *tries[0].Score != wantTry1 {
			t.Fatalf("riwayat = %+v err=%v, mau nilai %v", tries, err, wantTry1)
		}
	}
	regrade(100)
	if att, _ := s.GetAttempt(ctx, f.attempt); att.Status != attempt.StatusInProgress || att.Score != nil {
		t.Fatalf("percobaan berjalan ikut dinilai: status=%s nilai=%v", att.Status, att.Score)
	}

	finishTry(t, s, pool, f, "A", "B", 20)
	if got := attemptScore(t, pool, f.attempt); got != 100 {
		t.Fatalf("nilai akhir = %v, mau 100 dari percobaan 1", got)
	}
	// Kunci dikembalikan: nilai tertinggi tidak boleh tertahan di 100.
	testExec(t, pool, `UPDATE questions SET answer_key = '{"choice":"A"}' WHERE id = $1`, f.q1)
	regrade(50)
	if got := attemptScore(t, pool, f.attempt); got != 50 {
		t.Fatalf("nilai akhir setelah kunci dikembalikan = %v, mau 50", got)
	}
}
