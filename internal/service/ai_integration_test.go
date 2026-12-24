package service

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"nalar/internal/ai"
	"nalar/internal/db/gen"
	"nalar/internal/domain/attempt"
)

// fakeAI adalah penyedia tiruan untuk kedua format API. reply menentukan
// jawaban tiap permintaan (n mulai dari 1); bawaan nilai 80.
type fakeAI struct {
	srv   *httptest.Server
	calls atomic.Int32
	mu    sync.Mutex
	reply func(n int) (int, string)
	last  string
}

const fakeVerdict = `{"nilai": 80, "alasan": "Menyebut dua penyebab.", "perlu_dicek": false, "sebab_dicek": ""}`

func newFakeAI(t *testing.T) *fakeAI {
	t.Helper()
	f := &fakeAI{}
	f.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := int(f.calls.Add(1))
		body, _ := io.ReadAll(r.Body)
		f.mu.Lock()
		f.last = string(body)
		reply := f.reply
		f.mu.Unlock()
		status, verdict := 200, fakeVerdict
		if reply != nil {
			status, verdict = reply(n)
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		if status != 200 {
			_, _ = w.Write([]byte(`{"type":"error","error":{"type":"x","message":"` + http.StatusText(status) + `"}}`))
			return
		}
		quoted, _ := json.Marshal(verdict)
		switch r.URL.Path {
		case "/v1/chat/completions":
			_, _ = w.Write([]byte(`{"model":"model-uji","choices":[{"message":{"content":` + string(quoted) +
				`},"finish_reason":"stop"}],"usage":{"prompt_tokens":100,"completion_tokens":20}}`))
		case "/v1/messages":
			_, _ = w.Write([]byte(`{"id":"msg_1","type":"message","role":"assistant","model":"claude-uji","content":[{"type":"text","text":` +
				string(quoted) + `}],"stop_reason":"end_turn","usage":{"input_tokens":100,"output_tokens":20}}`))
		default:
			w.WriteHeader(404)
		}
	}))
	t.Cleanup(f.srv.Close)
	return f
}

func (f *fakeAI) setReply(fn func(n int) (int, string)) {
	f.mu.Lock()
	f.reply = fn
	f.mu.Unlock()
	f.calls.Store(0)
}

func (f *fakeAI) lastBody() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.last
}

// aiFixture: jadwal Koreksi AI dengan satu PG berkunci A dan beberapa
// soal uraian berjawaban rujukan.
type aiFixture struct {
	schedule, student, attempt, reviewer, pg uuid.UUID
	essays                                   []uuid.UUID
}

func seedAI(t *testing.T, pool *pgxpool.Pool, essays int) aiFixture {
	t.Helper()
	ctx := context.Background()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatalf("seed: %v", err)
		}
	}
	var f aiFixture
	f.attempt = seedAttempt(t, pool)
	no := uuid.NewString()[:8]
	var subjectID, bankID uuid.UUID
	must(pool.QueryRow(ctx, "SELECT schedule_id, student_id FROM exam_attempts WHERE id = $1", f.attempt).Scan(&f.schedule, &f.student))
	must(pool.QueryRow(ctx, `INSERT INTO users (username, name, password_hash, role_id)
		VALUES ($1, 'Guru', 'x', (SELECT id FROM roles WHERE code = 'admin')) RETURNING id`, "u"+no).Scan(&f.reviewer))
	must(pool.QueryRow(ctx, "INSERT INTO subjects (code, name) VALUES ($1, 'Mapel') RETURNING id", "M"+no).Scan(&subjectID))
	must(pool.QueryRow(ctx, "INSERT INTO question_banks (code, name, subject_id, author_id) VALUES ($1, 'Bank', $2, $3) RETURNING id",
		"B"+no, subjectID, f.reviewer).Scan(&bankID))
	_, err := pool.Exec(ctx, "INSERT INTO exam_schedule_parts (schedule_id, bank_id) VALUES ($1, $2)", f.schedule, bankID)
	must(err)
	must(pool.QueryRow(ctx, `INSERT INTO questions (bank_id, question_type, payload, answer_key, sequence, created_at)
		VALUES ($1, 1, '{"text":"?","options":[{"key":"A","text":"a"},{"key":"B","text":"b"}]}', '{"choice":"A"}', 1, now() - interval '1 hour')
		RETURNING id`, bankID).Scan(&f.pg))
	for i := 0; i < essays; i++ {
		var id uuid.UUID
		must(pool.QueryRow(ctx, `INSERT INTO questions (bank_id, question_type, payload, answer_key, sequence, created_at)
			VALUES ($1, 2, '{"text":"Sebutkan <b>penyebab</b> banjir."}', '{"reference":"Hujan deras, sampah, hutan gundul."}', $2, now() - interval '1 hour')
			RETURNING id`, bankID, i+2).Scan(&id))
		f.essays = append(f.essays, id)
	}
	_, err = pool.Exec(ctx, "UPDATE exam_schedules SET ai_grading = true, duration_min = 30, exam_date = $2 WHERE id = $1", f.schedule, Today())
	must(err)
	// Nama dan nomor siswa tidak boleh ikut terkirim ke penyedia AI.
	_, err = pool.Exec(ctx, "UPDATE students SET name = 'Nama Rahasia Uji', exam_no = $2 WHERE id = $1", f.student, "NOMOR-"+no)
	must(err)
	return f
}

// submitAI mengerjakan attempt (PG benar, uraian terisi) lalu menilainya;
// nilainya masih menunggu koreksi manual.
func submitAI(t *testing.T, s *ExamService, pool *pgxpool.Pool, f aiFixture, version int) {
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
	answer(t, pool, f.attempt, f.pg, `{"choice":"A"}`, version)
	for _, q := range f.essays {
		answer(t, pool, f.attempt, q, `{"text":"Hujan dan sampah."}`, version)
	}
	if _, err := s.ApplyEvent(ctx, f.attempt, attempt.EventSubmit, 0); err != nil {
		t.Fatalf("kumpul: %v", err)
	}
	if _, manual, err := s.Grade(ctx, f.attempt); err != nil || !manual {
		t.Fatalf("nilai: err=%v manual=%v, mau menunggu koreksi", err, manual)
	}
}

func newAIEnv(t *testing.T, format string, essays int) (*pgxpool.Pool, *ExamService, *AIService, *fakeAI, aiFixture) {
	t.Helper()
	pool, _, s := newExamEnv(t)
	fake := newFakeAI(t)
	svc := NewAIService(pool, s, nil, bytes.Repeat([]byte{7}, 32))
	svc.SetHTTPClient(fake.srv.Client())
	key := "sk-uji-rahasia"
	base := fake.srv.URL
	if format == ai.FormatOpenAI {
		base += "/v1"
	}
	if _, _, err := svc.SaveSettings(context.Background(), AISettingsInput{
		Enabled: true, Format: format, BaseURL: base, Model: "model-uji", APIKey: &key,
	}, uuid.Nil); err != nil {
		t.Fatalf("simpan pengaturan: %v", err)
	}
	return pool, s, svc, fake, seedAI(t, pool, essays)
}

// runAll menjalankan semua pekerjaan yang siap dan mengembalikan hasilnya.
func runAll(t *testing.T, svc *AIService) []AIOutcome {
	t.Helper()
	ctx := context.Background()
	jobs, err := svc.Claim(ctx, 10)
	if err != nil {
		t.Fatalf("ambil: %v", err)
	}
	out := make([]AIOutcome, 0, len(jobs))
	for _, j := range jobs {
		o, err := svc.Run(ctx, j)
		if err != nil {
			t.Fatalf("jalankan: %v", err)
		}
		out = append(out, o)
	}
	return out
}

func jobStatus(t *testing.T, pool *pgxpool.Pool, attemptID uuid.UUID) (status string, tries int, lastErr string) {
	t.Helper()
	if err := pool.QueryRow(context.Background(), "SELECT status, tries, last_error FROM ai_grading_jobs WHERE attempt_id = $1 ORDER BY created_at LIMIT 1",
		attemptID).Scan(&status, &tries, &lastErr); err != nil {
		t.Fatal(err)
	}
	return
}

func TestIntegrationAIGradeFlow(t *testing.T) {
	for _, format := range []string{ai.FormatOpenAI, ai.FormatAnthropic} {
		t.Run(format, func(t *testing.T) {
			pool, s, svc, fake, f := newAIEnv(t, format, 1)
			ctx := context.Background()

			// Kunci API tersimpan terenkripsi, tidak pernah apa adanya.
			var stored string
			if err := pool.QueryRow(ctx, "SELECT value FROM settings WHERE key = 'ai.api_key'").Scan(&stored); err != nil {
				t.Fatal(err)
			}
			if !strings.HasPrefix(stored, "enc:v1:") || strings.Contains(stored, "sk-uji") {
				t.Fatalf("kunci tersimpan = %q", stored)
			}

			submitAI(t, s, pool, f, 1)
			res, err := svc.Enqueue(ctx, f.attempt, false)
			if err != nil || res.Queued != 1 || res.Teacher != 0 {
				t.Fatalf("antre = %+v err=%v", res, err)
			}
			// Dipanggil lagi (mis. dari worker dan dari /selesai): tidak dobel.
			if res, _ := svc.Enqueue(ctx, f.attempt, false); res.Queued != 0 {
				t.Fatalf("antre kedua = %+v, mau 0", res)
			}
			if p, _, _ := svc.Progress(ctx, f.attempt); !p {
				t.Fatal("aiOpen = false, mau true")
			}

			fake.setReply(nil)
			if out := runAll(t, svc); len(out) != 1 || out[0] != AIDone {
				t.Fatalf("hasil = %v", out)
			}
			if !strings.Contains(fake.lastBody(), "Hujan dan sampah.") || strings.Contains(fake.lastBody(), "<b>") ||
				strings.Contains(fake.lastBody(), "Nama Rahasia") || strings.Contains(fake.lastBody(), "NOMOR-") {
				t.Fatalf("permintaan ke penyedia: %s", fake.lastBody())
			}
			if p, _, _ := svc.Progress(ctx, f.attempt); p {
				t.Fatal("aiOpen = true setelah dinilai")
			}
			att, _ := s.GetAttempt(ctx, f.attempt)
			// PG benar (100) dan uraian 80: rata-rata 90.
			if att.Status != attempt.StatusGraded || attemptScore(t, pool, f.attempt) != 90 {
				t.Fatalf("attempt: status=%s nilai=%v", att.Status, attemptScore(t, pool, f.attempt))
			}
			if st, n, _ := jobStatus(t, pool, f.attempt); st != "done" || n != 1 {
				t.Fatalf("pekerjaan = %s tries=%d", st, n)
			}
			usage, err := svc.Usage(ctx)
			if err != nil || usage.Graded != 1 || usage.InputTokens != 100 || usage.OutputTokens != 20 {
				t.Fatalf("pemakaian = %+v err=%v", usage, err)
			}

			// Guru mengubah nilai: nilai guru menang, nilai AI tetap ada.
			corr := NewCorrectionService(gen.New(pool))
			testExec(t, pool, "UPDATE essay_reviews SET ai_flag = 'ragu' WHERE attempt_id = $1 AND source = 'ai'", f.attempt)
			if v, err := corr.View(ctx, f.schedule, CorrectionFilter{State: "check"}); err != nil || v.AICount != 1 || v.CheckCount != 1 || len(v.Items) != 1 {
				t.Fatalf("view sebelum guru = %+v err=%v", v, err)
			}
			if _, err := corr.SaveReview(ctx, f.attempt, f.essays[0], f.reviewer, 40, "", true); err != nil {
				t.Fatal(err)
			}
			// Saringan AI kosong, tetapi nilai, alasan, dan tanda AI tetap
			// ada di butir sebagai rujukan.
			v, err := corr.View(ctx, f.schedule, CorrectionFilter{State: "done"})
			if err != nil || v.AICount != 0 || v.CheckCount != 0 || len(v.Items) != 1 {
				t.Fatalf("view setelah guru = %+v err=%v", v, err)
			}
			if it := v.Items[0]; it.Source != "guru" || it.AIScore == nil || *it.AIScore != 80 || it.AIFlag != "ragu" || it.AINote == "" {
				t.Fatalf("butir setelah guru = %+v", it)
			}
			if _, _, err := s.Grade(ctx, f.attempt); err != nil {
				t.Fatal(err)
			}
			if got := attemptScore(t, pool, f.attempt); got != 70 {
				t.Fatalf("nilai setelah koreksi guru = %v, mau 70", got)
			}
			revs, err := corr.ListReviews(ctx, f.attempt)
			if err != nil || len(revs) != 2 || revs[0].Source != "guru" || revs[1].Source != "ai" || revs[1].Score != 80 {
				t.Fatalf("koreksi = %+v err=%v", revs, err)
			}
			// AI tidak lagi menimpa nilai guru, walau dijalankan ulang.
			testExec(t, pool, "UPDATE ai_grading_jobs SET status = 'queued', next_run_at = now() WHERE attempt_id = $1", f.attempt)
			if out := runAll(t, svc); len(out) != 1 || out[0] != AISkipped {
				t.Fatalf("hasil setelah guru menilai = %v", out)
			}
			if got := attemptScore(t, pool, f.attempt); got != 70 {
				t.Fatalf("nilai = %v, mau tetap 70", got)
			}
		})
	}
}

func TestIntegrationAITeacherFirst(t *testing.T) {
	pool, s, svc, fake, f := newAIEnv(t, ai.FormatOpenAI, 1)
	ctx := context.Background()
	submitAI(t, s, pool, f, 1)
	if res, _ := svc.Enqueue(ctx, f.attempt, false); res.Queued != 1 {
		t.Fatalf("antre = %+v", res)
	}
	corr := NewCorrectionService(gen.New(pool))
	if _, err := corr.SaveReview(ctx, f.attempt, f.essays[0], f.reviewer, 60, "", true); err != nil {
		t.Fatal(err)
	}
	fake.setReply(nil)
	if out := runAll(t, svc); len(out) != 1 || out[0] != AISkipped {
		t.Fatalf("hasil = %v", out)
	}
	if fake.calls.Load() != 0 {
		t.Fatalf("penyedia dipanggil %d kali, mau 0", fake.calls.Load())
	}
	var n int
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM essay_reviews WHERE attempt_id = $1 AND source = 'ai'", f.attempt).Scan(&n); err != nil || n != 0 {
		t.Fatalf("nilai AI = %d err=%v, mau 0", n, err)
	}
}

func TestIntegrationAIRetryAndHalt(t *testing.T) {
	pool, s, svc, fake, f := newAIEnv(t, ai.FormatOpenAI, 1)
	ctx := context.Background()
	submitAI(t, s, pool, f, 1)
	if _, err := svc.Enqueue(ctx, f.attempt, false); err != nil {
		t.Fatal(err)
	}

	// 429: dicoba lagi nanti, tidak langsung diambil lagi.
	fake.setReply(func(int) (int, string) { return 429, "" })
	if out := runAll(t, svc); len(out) != 1 || out[0] != AIRetry {
		t.Fatalf("hasil 429 = %v", out)
	}
	if st, n, msg := jobStatus(t, pool, f.attempt); st != "queued" || n != 1 || !strings.Contains(msg, "batas laju") {
		t.Fatalf("pekerjaan setelah 429 = %s tries=%d err=%q", st, n, msg)
	}
	if out := runAll(t, svc); len(out) != 0 {
		t.Fatalf("diambil lagi sebelum waktunya: %v", out)
	}
	testExec(t, pool, "UPDATE ai_grading_jobs SET next_run_at = now() WHERE attempt_id = $1", f.attempt)
	fake.setReply(nil)
	if out := runAll(t, svc); len(out) != 1 || out[0] != AIDone {
		t.Fatalf("hasil setelah 429 = %v", out)
	}

	// 401: antrean berhenti dan pekerjaan dikembalikan tanpa dihitung gagal.
	testExec(t, pool, "DELETE FROM essay_reviews WHERE attempt_id = $1", f.attempt)
	testExec(t, pool, "UPDATE ai_grading_jobs SET status = 'queued', tries = 0, next_run_at = now() WHERE attempt_id = $1", f.attempt)
	fake.setReply(func(int) (int, string) { return 401, "" })
	if out := runAll(t, svc); len(out) != 1 || out[0] != AIHalted {
		t.Fatalf("hasil 401 = %v", out)
	}
	st, err := svc.Settings(ctx)
	if err != nil || st.Halt == nil || !strings.Contains(st.Halt.Reason, "kunci API ditolak") {
		t.Fatalf("halt = %+v err=%v", st.Halt, err)
	}
	if s, n, _ := jobStatus(t, pool, f.attempt); s != "queued" || n != 0 {
		t.Fatalf("pekerjaan setelah berhenti = %s tries=%d, mau queued 0", s, n)
	}
	// Selama berhenti penyedia tidak dipanggil.
	fake.setReply(nil)
	if out := runAll(t, svc); len(out) != 1 || out[0] != AIHalted || fake.calls.Load() != 0 {
		t.Fatalf("hasil saat berhenti = %v, panggilan %d", out, fake.calls.Load())
	}
	if err := svc.Resume(ctx, uuid.Nil); err != nil {
		t.Fatal(err)
	}
	if out := runAll(t, svc); len(out) != 1 || out[0] != AIDone {
		t.Fatalf("hasil setelah dilanjutkan = %v", out)
	}
}

func TestIntegrationAIResetCancelsJobs(t *testing.T) {
	pool, s, svc, _, f := newAIEnv(t, ai.FormatOpenAI, 1)
	ctx := context.Background()
	submitAI(t, s, pool, f, 1)
	if res, _ := svc.Enqueue(ctx, f.attempt, false); res.Queued != 1 {
		t.Fatalf("antre = %+v", res)
	}
	if err := NewMonitorService(gen.New(pool)).ResetAttempt(ctx, f.attempt); err != nil {
		t.Fatalf("reset: %v", err)
	}
	var n int
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM ai_grading_jobs WHERE attempt_id = $1", f.attempt).Scan(&n); err != nil || n != 0 {
		t.Fatalf("pekerjaan setelah reset = %d err=%v", n, err)
	}
	// Dikerjakan lagi dari awal: pekerjaan percobaan 1 bisa dibuat lagi.
	submitAI(t, s, pool, f, 5)
	if res, err := svc.Enqueue(ctx, f.attempt, false); err != nil || res.Queued != 1 {
		t.Fatalf("antre setelah reset = %+v err=%v", res, err)
	}
}

func TestIntegrationAIClaimNoDoubleProcessing(t *testing.T) {
	pool, s, svc, _, f := newAIEnv(t, ai.FormatAnthropic, 6)
	ctx := context.Background()
	submitAI(t, s, pool, f, 1)
	if res, _ := svc.Enqueue(ctx, f.attempt, false); res.Queued != 6 {
		t.Fatalf("antre = %+v", res)
	}
	// Dua worker mengambil bersamaan.
	other := NewAIService(pool, s, nil, bytes.Repeat([]byte{7}, 32))
	var wg sync.WaitGroup
	got := make([][]AIJob, 4)
	for i := range got {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			w := svc
			if i%2 == 1 {
				w = other
			}
			jobs, err := w.Claim(ctx, 2)
			if err != nil {
				t.Errorf("ambil: %v", err)
			}
			got[i] = jobs
		}(i)
	}
	wg.Wait()
	seen := map[uuid.UUID]bool{}
	for _, jobs := range got {
		for _, j := range jobs {
			if seen[j.ID] {
				t.Fatalf("pekerjaan %s diambil dua kali", j.ID)
			}
			seen[j.ID] = true
		}
	}
	if len(seen) != 6 {
		t.Fatalf("diambil %d pekerjaan, mau 6", len(seen))
	}
}

func TestIntegrationAIRetake(t *testing.T) {
	pool, s, svc, fake, f := newAIEnv(t, ai.FormatOpenAI, 1)
	ctx := context.Background()
	testExec(t, pool, "UPDATE exam_schedules SET retake_enabled = true, kkm = 95, max_retakes = 1 WHERE id = $1", f.schedule)
	submitAI(t, s, pool, f, 1)
	if _, err := svc.Enqueue(ctx, f.attempt, false); err != nil {
		t.Fatal(err)
	}
	var prio int16
	if err := pool.QueryRow(ctx, "SELECT priority FROM ai_grading_jobs WHERE attempt_id = $1", f.attempt).Scan(&prio); err != nil || prio != AIPriorityRetake {
		t.Fatalf("prioritas = %d err=%v, mau %d", prio, err, AIPriorityRetake)
	}
	// Siswa menunggu nilai di layar selesai: pekerjaannya didahulukan.
	if err := svc.Boost(ctx, f.attempt); err != nil {
		t.Fatal(err)
	}
	fake.setReply(nil)
	if out := runAll(t, svc); len(out) != 1 || out[0] != AIDone {
		t.Fatalf("hasil = %v", out)
	}
	cfg, err := s.GetScheduleConfig(ctx, f.schedule)
	if err != nil {
		t.Fatal(err)
	}
	att, _ := s.GetAttempt(ctx, f.attempt)
	if st, ok := RetakeFor(cfg, att); !ok || st.Status != attempt.RetakeCanRetake {
		t.Fatalf("keadaan ulang = %+v ok=%v (nilai %v)", st, ok, att.Score)
	}
	// Paket memuat soal Uraian, tetapi Koreksi AI yang menilainya: ulang
	// otomatis berlaku dan jadwal lain terkunci. Tanpa Koreksi AI tidak.
	if ok, err := s.RetakeApplies(ctx, cfg); err != nil || !ok {
		t.Fatalf("RetakeApplies = %v err=%v, mau true", ok, err)
	}
	manual := cfg
	manual.AIGrading = false
	if ok, _ := s.RetakeApplies(ctx, manual); ok {
		t.Fatal("RetakeApplies tanpa Koreksi AI = true, mau false")
	}
	var sessionID uuid.UUID
	if err := pool.QueryRow(ctx, "INSERT INTO exam_sessions (code, name) VALUES ($1, 'Sesi AI') RETURNING id", "SA"+uuid.NewString()[:6]).Scan(&sessionID); err != nil {
		t.Fatal(err)
	}
	testExec(t, pool, "UPDATE students SET session_id = $1 WHERE id = $2", sessionID, f.student)
	testExec(t, pool, "UPDATE exam_schedules SET open_session_id = $1 WHERE id = $2", sessionID, f.schedule)
	if pend, err := s.PendingRetakes(ctx, f.student); err != nil || len(pend) != 1 || pend[0].ScheduleID != f.schedule {
		t.Fatalf("PendingRetakes = %+v err=%v", pend, err)
	}
	// Daftar jadwal siswa membawa ai_grading supaya info ulangnya tetap ada.
	var groupID uuid.UUID
	if err := pool.QueryRow(ctx, "INSERT INTO groups (name) VALUES ('Kelas AI') RETURNING id").Scan(&groupID); err != nil {
		t.Fatal(err)
	}
	testExec(t, pool, "INSERT INTO group_members (group_id, student_id) VALUES ($1, $2)", groupID, f.student)
	testExec(t, pool, "INSERT INTO exam_schedule_groups (schedule_id, group_id) VALUES ($1, $2)", f.schedule, groupID)
	today, err := s.ListTodaySchedules(ctx, f.student)
	if err != nil || len(today) != 1 || !today[0].AIGrading || !today[0].RetakeEnabled {
		t.Fatalf("ListTodaySchedules = %+v err=%v", today, err)
	}

	// Pekerjaan percobaan 1 yang tertinggal tidak menilai percobaan 2.
	testExec(t, pool, "UPDATE ai_grading_jobs SET status = 'queued', next_run_at = now() WHERE attempt_id = $1", f.attempt)
	if _, err := s.Retake(ctx, f.attempt, cfg); err != nil {
		t.Fatalf("ulang: %v", err)
	}
	submitAI(t, s, pool, f, 10)
	fake.setReply(func(int) (int, string) {
		return 200, `{"nilai": 100, "alasan": "Lengkap.", "perlu_dicek": false, "sebab_dicek": ""}`
	})
	outs := runAll(t, svc)
	if len(outs) != 1 || outs[0] != AISkipped {
		t.Fatalf("pekerjaan percobaan 1 = %v, mau dilewati", outs)
	}
	if res, err := svc.Enqueue(ctx, f.attempt, false); err != nil || res.Queued != 1 {
		t.Fatalf("antre percobaan 2 = %+v err=%v", res, err)
	}
	if out := runAll(t, svc); len(out) != 1 || out[0] != AIDone {
		t.Fatalf("hasil percobaan 2 = %v", out)
	}
	att, _ = s.GetAttempt(ctx, f.attempt)
	if st, _ := RetakeFor(cfg, att); st.Status != attempt.RetakePassed || attemptScore(t, pool, f.attempt) != 100 {
		t.Fatalf("setelah percobaan 2: %+v nilai %v", st, attemptScore(t, pool, f.attempt))
	}
}
