package service

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"

	"nalar/internal/db"
	"nalar/internal/db/gen"
	"nalar/internal/domain/attempt"
	"nalar/internal/exam"
	"nalar/internal/testutil"
)

// isolatedPool membuat database sendiri untuk test paket ini, supaya tidak
// bentrok dengan test integrasi paket lain yang berjalan bersamaan.
func isolatedPool(t *testing.T, name string) *pgxpool.Pool {
	t.Helper()
	testutil.SkipIfNoIntegration(t)
	ctx := context.Background()
	dropDB := func() {
		admin, err := pgxpool.New(ctx, testutil.DatabaseURL())
		if err != nil {
			t.Fatalf("pool admin: %v", err)
		}
		defer admin.Close()
		if _, err := admin.Exec(ctx, "DROP DATABASE IF EXISTS "+name+" WITH (FORCE)"); err != nil {
			t.Fatalf("hapus database test: %v", err)
		}
	}
	dropDB()
	admin, err := pgxpool.New(ctx, testutil.DatabaseURL())
	if err != nil {
		t.Fatalf("pool admin: %v", err)
	}
	if _, err := admin.Exec(ctx, "CREATE DATABASE "+name); err != nil {
		admin.Close()
		t.Fatalf("buat database test: %v", err)
	}
	admin.Close()
	u, err := url.Parse(testutil.DatabaseURL())
	if err != nil {
		t.Fatal(err)
	}
	u.Path = "/" + name
	pool, err := pgxpool.New(ctx, u.String())
	if err != nil {
		t.Fatalf("pool test: %v", err)
	}
	t.Cleanup(func() { pool.Close(); dropDB() })
	if err := db.Migrate(ctx, pool); err != nil {
		t.Fatalf("migrasi: %v", err)
	}
	return pool
}

// newExamEnv menyiapkan ExamService dengan Redis DB 11 milik paket ini.
func newExamEnv(t *testing.T) (*pgxpool.Pool, *redis.Client, *ExamService) {
	t.Helper()
	pool := isolatedPool(t, "nalar_test_service")
	rdb := redis.NewClient(&redis.Options{Addr: testutil.RedisAddr(), DB: 11})
	t.Cleanup(func() { _ = rdb.Close() })
	if err := rdb.FlushDB(context.Background()).Err(); err != nil {
		t.Fatalf("flush redis: %v", err)
	}
	return pool, rdb, NewExamService(pool, exam.NewStore(rdb))
}

// seedAttempt membuat event, jadwal, siswa, dan attempt not_started.
func seedAttempt(t *testing.T, pool *pgxpool.Pool) uuid.UUID {
	t.Helper()
	ctx := context.Background()
	no := uuid.NewString()[:8]
	var eventID, scheduleID, studentID, attemptID uuid.UUID
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatalf("seed: %v", err)
		}
	}
	must(pool.QueryRow(ctx, "INSERT INTO events (code, name) VALUES ($1, 'Event') RETURNING id", "E"+no).Scan(&eventID))
	must(pool.QueryRow(ctx, "INSERT INTO exam_schedules (event_id, name) VALUES ($1, 'Jadwal') RETURNING id", eventID).Scan(&scheduleID))
	must(pool.QueryRow(ctx, "INSERT INTO students (exam_no, name, password_hash) VALUES ($1, 'Siswa', 'x') RETURNING id", "S"+no).Scan(&studentID))
	must(pool.QueryRow(ctx, "INSERT INTO exam_attempts (schedule_id, student_id) VALUES ($1, $2) RETURNING id", scheduleID, studentID).Scan(&attemptID))
	return attemptID
}

func TestIntegrationSubmitIsAtomic(t *testing.T) {
	pool, _, s := newExamEnv(t)
	ctx := context.Background()
	id := seedAttempt(t, pool)
	if _, err := s.StartAttempt(ctx, id, time.Hour, 0); err != nil {
		t.Fatalf("mulai: %v", err)
	}
	// Event submit gagal disimpan: status tidak boleh ikut berubah dan
	// jawaban tidak boleh terkunci.
	testutil.MustExec(t, pool, "ALTER TABLE attempt_events ADD CONSTRAINT tolak_submit CHECK (kind <> 'submit')")
	if _, err := s.ApplyEvent(ctx, id, attempt.EventSubmit, 0); err == nil {
		t.Fatal("submit harus gagal saat event gagal disimpan")
	}
	cur, err := s.GetAttempt(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if cur.Status != attempt.StatusInProgress {
		t.Fatalf("status = %s, mau in_progress (transaksi dibatalkan)", cur.Status)
	}
	entry := exam.AutosaveEntry{AttemptID: id.String(), QuestionID: uuid.NewString(), Answer: json.RawMessage(`{"choice":"A"}`), Version: 1, At: time.Now()}
	if _, err := s.store.SaveAnswer(ctx, entry); err != nil {
		t.Fatalf("jawaban harus tetap bisa disimpan: %v", err)
	}

	testutil.MustExec(t, pool, "ALTER TABLE attempt_events DROP CONSTRAINT tolak_submit")
	got, err := s.ApplyEvent(ctx, id, attempt.EventSubmit, 0)
	if err != nil {
		t.Fatalf("submit: %v", err)
	}
	if got.Status != attempt.StatusSubmitted {
		t.Fatalf("status = %s, mau submitted", got.Status)
	}
	var n int
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM attempt_events WHERE attempt_id = $1 AND kind = 'submit'", id).Scan(&n); err != nil || n != 1 {
		t.Fatalf("event submit = %d (err %v), mau 1", n, err)
	}
	entry.Version = 2
	if _, err := s.store.SaveAnswer(ctx, entry); !errors.Is(err, exam.ErrAnswersLocked) {
		t.Fatalf("jawaban setelah submit: err = %v, mau ErrAnswersLocked", err)
	}
}

func TestIntegrationStateVersionCheck(t *testing.T) {
	pool, _, s := newExamEnv(t)
	ctx := context.Background()
	id := seedAttempt(t, pool)
	if _, err := s.StartAttempt(ctx, id, time.Hour, 0); err != nil {
		t.Fatalf("mulai: %v", err)
	}
	cur, err := s.GetAttempt(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	next, err := attempt.Apply(attempt.Attempt{Status: cur.Status, StartedAt: *cur.StartedAt, DeadlineAt: *cur.DeadlineAt}, attempt.EventBlur, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	// Pengawas menambah waktu di antara baca dan tulis.
	testutil.MustExec(t, pool, "UPDATE exam_attempts SET deadline_at = deadline_at + interval '10 minutes', version = version + 1 WHERE id = $1", id)
	if err := s.commitState(ctx, cur, next, attempt.EventBlur); !errors.Is(err, errVersionConflict) {
		t.Fatalf("commit dengan versi lama: err = %v, mau errVersionConflict", err)
	}
	// Lewat applyEvent, event dihitung ulang dari data terbaru.
	got, err := s.ApplyBlur(ctx, id, false, 3)
	if err != nil {
		t.Fatalf("blur: %v", err)
	}
	want := cur.DeadlineAt.Add(10 * time.Minute)
	if got.BlurCount != 1 || got.DeadlineAt == nil || got.DeadlineAt.Sub(want).Abs() > time.Second {
		t.Fatalf("blur=%d deadline=%v, mau 1 dan %v (tambahan waktu tidak hilang)", got.BlurCount, got.DeadlineAt, want)
	}
}

func TestIntegrationGradeIgnoresResetAttempt(t *testing.T) {
	pool, _, s := newExamEnv(t)
	ctx := context.Background()
	id := seedAttempt(t, pool)
	if _, _, err := s.Grade(ctx, id); !errors.Is(err, ErrNotSubmitted) {
		t.Fatalf("Grade attempt not_started: err = %v, mau ErrNotSubmitted", err)
	}
	cur, err := s.GetAttempt(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if cur.Status != attempt.StatusNotStarted || cur.Score != nil {
		t.Fatalf("attempt reset berubah: status=%s score=%v", cur.Status, cur.Score)
	}
}

func TestIntegrationFlushAnswersPerEntry(t *testing.T) {
	pool, _, s := newExamEnv(t)
	ctx := context.Background()
	id := seedAttempt(t, pool)
	if _, err := s.StartAttempt(ctx, id, time.Hour, 0); err != nil {
		t.Fatalf("mulai: %v", err)
	}
	ans := json.RawMessage(`{"choice":"A"}`)
	entries := []exam.AutosaveEntry{
		{AttemptID: id.String(), QuestionID: uuid.NewString(), Answer: ans, Version: 1, At: time.Now()},
		{AttemptID: uuid.NewString(), QuestionID: uuid.NewString(), Answer: ans, Version: 1, At: time.Now()},
		{AttemptID: id.String(), QuestionID: uuid.NewString(), Answer: ans, Version: 1, At: time.Now().Add(-time.Hour)},
	}
	for i, err := range s.FlushAnswers(ctx, entries) {
		if err != nil {
			t.Fatalf("entri %d: %v", i, err)
		}
	}
	var n int
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM attempt_answers WHERE attempt_id = $1", id).Scan(&n); err != nil || n != 1 {
		t.Fatalf("jawaban tersimpan = %d (err %v), mau 1", n, err)
	}
}

func TestIntegrationExpiredAndUngradedLists(t *testing.T) {
	pool, _, s := newExamEnv(t)
	ctx := context.Background()
	id := seedAttempt(t, pool)
	testutil.MustExec(t, pool, `UPDATE exam_attempts SET status = 'blocked', blocked = true,
		started_at = now() - interval '2 hours', deadline_at = now() - interval '1 minute' WHERE id = $1`, id)
	rows, err := s.ListExpiredAttempts(ctx, 10)
	if err != nil || len(rows) != 1 || rows[0].ID != id {
		t.Fatalf("attempt diblokir lewat deadline harus ikut dipindai: %v %v", rows, err)
	}
	testutil.MustExec(t, pool, "UPDATE exam_attempts SET status = 'paused', paused_at = now() WHERE id = $1", id)
	if rows, _ := s.ListExpiredAttempts(ctx, 10); len(rows) != 0 {
		t.Fatalf("attempt dijeda tidak boleh ikut: %v", rows)
	}

	testutil.MustExec(t, pool, "UPDATE exam_attempts SET status = 'submitted', submitted_at = now() - interval '1 minute' WHERE id = $1", id)
	ids, err := s.ListUngradedSubmitted(ctx, 10)
	if err != nil || len(ids) != 1 || ids[0] != id {
		t.Fatalf("attempt submitted tanpa nilai harus terdaftar: %v %v", ids, err)
	}
	if err := s.MarkManualGrading(ctx, id); err != nil {
		t.Fatal(err)
	}
	if ids, _ := s.ListUngradedSubmitted(ctx, 10); len(ids) != 0 {
		t.Fatalf("attempt yang menunggu koreksi esai tidak boleh diulang: %v", ids)
	}
}

// Reset saat dijeda membersihkan jeda, jadi percobaan berikutnya mendapat
// waktu penuh dan bisa dijawab.
func TestIntegrationResetClearsPause(t *testing.T) {
	pool, _, s := newExamEnv(t)
	ctx := context.Background()
	id := seedAttempt(t, pool)
	if _, err := s.StartAttempt(ctx, id, time.Hour, 0); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ApplyEvent(ctx, id, attempt.EventPause, 0); err != nil {
		t.Fatalf("jeda: %v", err)
	}
	testutil.MustExec(t, pool, "UPDATE exam_attempts SET paused_total_ms = 600000 WHERE id = $1", id)
	if err := NewMonitorService(gen.New(pool)).ResetAttempt(ctx, id); err != nil {
		t.Fatal(err)
	}
	att, err := s.StartAttempt(ctx, id, time.Hour, 0)
	if err != nil {
		t.Fatalf("mulai lagi: %v", err)
	}
	if att.PausedAt != nil || att.PausedTotal != 0 || att.Status != attempt.StatusInProgress {
		t.Fatalf("sisa jeda: paused_at=%v total=%v status=%s", att.PausedAt, att.PausedTotal, att.Status)
	}
	if got := att.DeadlineAt.Sub(*att.StartedAt); got != time.Hour {
		t.Fatalf("waktu percobaan baru = %v, mau 1 jam", got)
	}
}

// Peserta yang sedang ujian tetap bisa melanjutkan walau dikeluarkan dari
// group target jadwalnya; yang belum mulai tidak.
func TestIntegrationRunningAttemptStaysEnrolled(t *testing.T) {
	pool, _, s := newExamEnv(t)
	ctx := context.Background()
	id := seedAttempt(t, pool)
	var schedule, student uuid.UUID
	if err := pool.QueryRow(ctx, "SELECT schedule_id, student_id FROM exam_attempts WHERE id = $1", id).Scan(&schedule, &student); err != nil {
		t.Fatal(err)
	}
	testutil.MustExec(t, pool, "UPDATE exam_schedules SET exam_date = $2 WHERE id = $1", schedule, Today())
	check := func(want bool) {
		t.Helper()
		got, err := s.IsEnrolled(ctx, schedule, student)
		if err != nil || got != want {
			t.Fatalf("IsEnrolled = %v (%v), mau %v", got, err, want)
		}
		list, err := s.ListTodaySchedules(ctx, student)
		if err != nil || (len(list) == 1) != want {
			t.Fatalf("jadwal hari ini = %d (%v), mau terlihat = %v", len(list), err, want)
		}
	}
	check(false)
	if _, err := s.StartAttempt(ctx, id, time.Hour, 0); err != nil {
		t.Fatal(err)
	}
	check(true)
}
