package worker

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/url"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"

	"nalar/internal/db"
	"nalar/internal/exam"
	"nalar/internal/service"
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

type env struct {
	pool  *pgxpool.Pool
	rdb   *redis.Client
	store *exam.Store
	exams *service.ExamService
	log   *slog.Logger
}

// newEnv memakai database dan Redis DB 10 milik paket ini.
func newEnv(t *testing.T) env {
	t.Helper()
	pool := isolatedPool(t, "nalar_test_worker")
	rdb := redis.NewClient(&redis.Options{Addr: testutil.RedisAddr(), DB: 10})
	t.Cleanup(func() { _ = rdb.Close() })
	if err := rdb.FlushDB(context.Background()).Err(); err != nil {
		t.Fatalf("flush redis: %v", err)
	}
	store := exam.NewStore(rdb)
	return env{
		pool:  pool,
		rdb:   rdb,
		store: store,
		exams: service.NewExamService(pool, store),
		log:   slog.New(slog.NewTextHandler(io.Discard, nil)),
	}
}

// seedAttempt membuat attempt yang sedang dikerjakan sejak satu jam lalu.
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
	must(pool.QueryRow(ctx, `INSERT INTO exam_attempts (schedule_id, student_id, status, started_at, deadline_at)
		VALUES ($1, $2, 'in_progress', now() - interval '1 hour', now() + interval '1 hour') RETURNING id`,
		scheduleID, studentID).Scan(&attemptID))
	return attemptID
}

func countRows(t *testing.T, pool *pgxpool.Pool, sql string, args ...any) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(context.Background(), sql, args...).Scan(&n); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
	return n
}

// P1: insert jauh ke depan tidak boleh gagal, dan partisi bulanan disiapkan.
func TestIntegrationPartitions(t *testing.T) {
	ctx := context.Background()
	pool := isolatedPool(t, "nalar_test_worker")

	testutil.MustExec(t, pool, "INSERT INTO attempt_events (attempt_id, kind, created_at) VALUES (gen_random_uuid(), 'x', now() + interval '4 months')")
	testutil.MustExec(t, pool, "INSERT INTO attempt_answers (attempt_id, question_id, created_at) VALUES (gen_random_uuid(), gen_random_uuid(), now() + interval '4 months')")

	failed, err := EnsurePartitions(ctx, pool)
	if err != nil || len(failed) != 0 {
		t.Fatalf("EnsurePartitions: failed=%v err=%v", failed, err)
	}
	// Nama partisi dihitung di database supaya zona waktunya sama.
	partsSQL := `SELECT count(*) FROM generate_series(0, $1::int) i, unnest(ARRAY['attempt_answers_', 'attempt_events_']) tbl
		WHERE to_regclass(tbl || to_char(date_trunc('month', now()) + make_interval(months => i), 'YYYYMM')) IS NOT NULL`
	if n := countRows(t, pool, partsSQL, PartitionMonthsAhead); n != 2*(PartitionMonthsAhead+1) {
		t.Fatalf("partisi bulan ini sampai +%d = %d, mau %d", PartitionMonthsAhead, n, 2*(PartitionMonthsAhead+1))
	}

	// Bulan +4 sudah punya baris di partisi DEFAULT: pembuatan partisinya
	// gagal dengan rapi, bulan +5 tetap dibuat.
	var msgs []string
	if err := pool.QueryRow(ctx, "SELECT ensure_attempt_partitions(date_trunc('month', now())::date, 5)").Scan(&msgs); err != nil {
		t.Fatalf("ensure 5 bulan: %v", err)
	}
	if len(msgs) != 2 {
		t.Fatalf("mau 2 partisi gagal (bulan +4), dapat %v", msgs)
	}
	if n := countRows(t, pool, partsSQL, 5); n != 2*6-2 {
		t.Fatalf("partisi sampai +5 = %d, mau %d (semua kecuali bulan +4)", n, 2*6-2)
	}
	if countRows(t, pool, "SELECT count(*) FROM attempt_events") != 1 {
		t.Fatal("baris di partisi DEFAULT hilang")
	}
}

// N3: entri tertunda (consumer mati, atau simpan gagal) diproses ulang; entri
// yang terus gagal dipindah ke stream entri gagal.
func TestIntegrationAutosaveReclaim(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t)
	id := seedAttempt(t, e.pool)
	if err := e.store.EnsureGroup(ctx); err != nil {
		t.Fatal(err)
	}
	save := func(qid string) {
		t.Helper()
		if _, err := e.store.SaveAnswer(ctx, exam.AutosaveEntry{
			AttemptID: id.String(), QuestionID: qid, Answer: json.RawMessage(`{"choice":"A"}`),
			Version: time.Now().UnixMilli(), At: time.Now(),
		}); err != nil {
			t.Fatalf("simpan jawaban: %v", err)
		}
	}
	save(uuid.NewString())
	save(uuid.NewString())
	// Consumer lama membaca lalu mati sebelum ack.
	if msgs, err := e.store.ReadAutosave(ctx, "mati", 10, 0); err != nil || len(msgs) != 2 {
		t.Fatalf("baca consumer lama: %d %v", len(msgs), err)
	}

	w := NewAutosave(e.log, e.store, e.exams, "baru")
	w.minIdle = 0
	w.maxDeliveries = 2
	w.reclaim(ctx)
	if n := countRows(t, e.pool, "SELECT count(*) FROM attempt_answers WHERE attempt_id = $1", id); n != 2 {
		t.Fatalf("jawaban tersimpan = %d, mau 2", n)
	}
	if p := e.rdb.XPending(ctx, exam.StreamKey, exam.StreamGroup).Val(); p.Count != 0 {
		t.Fatalf("masih ada %d entri tertunda", p.Count)
	}

	// Satu soal selalu gagal disimpan.
	bad := uuid.New()
	testutil.MustExec(t, e.pool, "ALTER TABLE attempt_answers ADD CONSTRAINT tolak_soal CHECK (question_id <> '"+bad.String()+"')")
	save(bad.String())
	save(uuid.NewString())
	msgs, err := e.store.ReadAutosave(ctx, "baru", 10, 0)
	if err != nil || len(msgs) != 2 {
		t.Fatalf("baca: %d %v", len(msgs), err)
	}
	if failed := w.process(ctx, msgs); len(failed) != 1 {
		t.Fatalf("entri gagal = %d, mau 1 (yang lain tetap di-ack)", len(failed))
	}
	if p := e.rdb.XPending(ctx, exam.StreamKey, exam.StreamGroup).Val(); p.Count != 1 {
		t.Fatalf("entri tertunda = %d, mau 1", p.Count)
	}
	// Kirim ulang ke-2 mencapai batas: pindah ke stream entri gagal.
	w.reclaim(ctx)
	if p := e.rdb.XPending(ctx, exam.StreamKey, exam.StreamGroup).Val(); p.Count != 0 {
		t.Fatalf("entri tertunda setelah batas = %d, mau 0", p.Count)
	}
	if n := e.rdb.XLen(ctx, exam.DeadStreamKey).Val(); n != 1 {
		t.Fatalf("stream entri gagal = %d, mau 1", n)
	}
}

// N7 dan N4: attempt diblokir yang lewat deadline dikumpulkan otomatis, dan
// attempt submitted tanpa nilai dinilai ulang.
func TestIntegrationAutoSubmitTick(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t)
	blocked := seedAttempt(t, e.pool)
	testutil.MustExec(t, e.pool, "UPDATE exam_attempts SET status = 'blocked', blocked = true, deadline_at = now() - interval '1 minute' WHERE id = $1", blocked)
	ungraded := seedAttempt(t, e.pool)
	testutil.MustExec(t, e.pool, "UPDATE exam_attempts SET status = 'submitted', submitted_at = now() - interval '1 minute' WHERE id = $1", ungraded)
	paused := seedAttempt(t, e.pool)
	testutil.MustExec(t, e.pool, "UPDATE exam_attempts SET status = 'paused', paused_at = now(), deadline_at = now() - interval '1 minute' WHERE id = $1", paused)

	NewAutoSubmit(e.log, e.exams).tick(ctx)

	for _, c := range []struct {
		id   uuid.UUID
		want string
	}{{blocked, "graded"}, {ungraded, "graded"}, {paused, "paused"}} {
		var status string
		if err := e.pool.QueryRow(ctx, "SELECT status FROM exam_attempts WHERE id = $1", c.id).Scan(&status); err != nil {
			t.Fatal(err)
		}
		if status != c.want {
			t.Errorf("attempt %s: status = %s, mau %s", c.id, status, c.want)
		}
	}
}
