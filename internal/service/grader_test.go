package service

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"

	"nalar/internal/domain/attempt"
	"nalar/internal/domain/question"
)

var quiet = slog.New(slog.NewTextHandler(io.Discard, nil))

func TestGraderLimitsAndShares(t *testing.T) {
	g := NewGrader(quiet, nil, nil, 2)
	var now, peak, runs atomic.Int64
	gate := make(chan struct{})
	g.run = func(j *GradeJob) error {
		n := now.Add(1)
		for p := peak.Load(); n > p && !peak.CompareAndSwap(p, n); p = peak.Load() {
		}
		runs.Add(1)
		<-gate
		now.Add(-1)
		score := 80.0
		j.score = &score
		return nil
	}
	ids := make([]uuid.UUID, 20)
	jobs := make([]*GradeJob, len(ids))
	for i := range ids {
		ids[i] = uuid.New()
		jobs[i] = g.Submit(ids[i])
	}
	// Kiriman ulang selama masih antre atau berjalan memakai pekerjaan lama.
	for i, id := range ids {
		if g.Submit(id) != jobs[i] {
			t.Fatalf("kiriman ulang ke-%d membuat pekerjaan baru", i)
		}
	}
	if score, done := jobs[19].Wait(10 * time.Millisecond); done || score != nil {
		t.Fatalf("masih antre: done=%v score=%v", done, score)
	}
	close(gate)
	var w sync.WaitGroup
	for _, j := range jobs {
		w.Add(1)
		go func() {
			defer w.Done()
			if score, done := j.Wait(5 * time.Second); !done || score == nil || *score != 80 {
				t.Errorf("hasil: done=%v score=%v", done, score)
			}
		}()
	}
	w.Wait()
	if runs.Load() != 20 || peak.Load() > 2 {
		t.Fatalf("dinilai %d kali, bersamaan %d; mau 20 dan paling banyak 2", runs.Load(), peak.Load())
	}
	// Setelah selesai, attempt yang sama bisa dinilai lagi (percobaan ulang).
	if g.Submit(ids[0]) == jobs[0] {
		t.Fatal("pekerjaan selesai masih dipakai")
	}
}

func TestGraderSurvivesFailure(t *testing.T) {
	g := NewGrader(quiet, nil, nil, 1)
	n := 0
	g.run = func(*GradeJob) error {
		n++
		if n == 1 {
			panic("rusak")
		}
		return errors.New("gagal")
	}
	a, b := g.Submit(uuid.New()), g.Submit(uuid.New())
	for _, j := range []*GradeJob{a, b} {
		if score, done := j.Wait(5 * time.Second); !done || score != nil {
			t.Fatalf("done=%v score=%v, mau selesai tanpa nilai", done, score)
		}
	}
}

func TestGradeKeyAt(t *testing.T) {
	base := time.Date(2026, 12, 24, 7, 0, 0, 0, time.UTC)
	old, added := GradeQuestion{ID: uuid.New(), CreatedAt: base}, GradeQuestion{ID: uuid.New(), CreatedAt: base.Add(time.Hour)}
	gone := GradeQuestion{ID: uuid.New(), Question: question.Question{Type: question.TypeMultipleChoice}}
	k := gradeKey{parts: []GradePart{{Weight: 2, Questions: []GradeQuestion{old, added, gone}}}, newest: added.CreatedAt}
	count := func(at *time.Time) int { return len(k.at(at)[0].Questions) }
	before, after := base.Add(time.Minute), base.Add(2*time.Hour)
	if count(nil) != 3 || count(&after) != 3 {
		t.Fatalf("semua soal ikut dinilai: %d %d", count(nil), count(&after))
	}
	if got := k.at(&before)[0]; len(got.Questions) != 2 || got.Weight != 2 || got.Questions[1].ID != gone.ID {
		t.Fatalf("soal yang ditambah sesudahnya ikut dinilai: %+v", got)
	}
	if len(k.parts[0].Questions) != 3 {
		t.Fatal("kunci bersama berubah")
	}
}

func TestIntegrationGraderAIFlow(t *testing.T) {
	pool, s, svc, _, f := newAIEnv(t, "openai", 1)
	ctx := context.Background()
	if _, err := s.StartAttempt(ctx, f.attempt, 30*time.Minute, 0); err != nil {
		t.Fatal(err)
	}
	answer(t, pool, f.attempt, f.pg, `{"choice":"A"}`, 1)
	answer(t, pool, f.attempt, f.essays[0], `{"text":"Hujan dan sampah."}`, 1)
	progress := func(step string, wantAI, wantWaiting bool) {
		t.Helper()
		if aiOpen, waiting, err := svc.Progress(ctx, f.attempt); err != nil || aiOpen != wantAI || waiting != wantWaiting {
			t.Fatalf("%s: aiOpen=%v waiting=%v err=%v, mau %v %v", step, aiOpen, waiting, err, wantAI, wantWaiting)
		}
	}
	progress("mengerjakan", false, false)
	if _, err := s.ApplyEvent(ctx, f.attempt, attempt.EventSubmit, 0); err != nil {
		t.Fatal(err)
	}
	progress("dikumpulkan", false, true)
	g := NewGrader(quiet, s, svc, 2)
	if score, done := g.Submit(f.attempt).Wait(10 * time.Second); !done || score != nil {
		t.Fatalf("done=%v score=%v, mau menunggu AI", done, score)
	}
	progress("masuk antrean AI", true, false)
	// Worker tidak perlu menilainya lagi.
	if _, err := pool.Exec(ctx, "UPDATE exam_attempts SET submitted_at = submitted_at - interval '1 minute' WHERE id = $1", f.attempt); err != nil {
		t.Fatal(err)
	}
	if ids, err := s.ListUngradedSubmitted(ctx, 10); err != nil || len(ids) != 0 {
		t.Fatalf("worker mendapat %v err=%v, mau kosong", ids, err)
	}
	if out := runAll(t, svc); len(out) != 1 || out[0] != AIDone {
		t.Fatalf("hasil AI = %v", out)
	}
	progress("dinilai", false, false)
	if got := attemptScore(t, pool, f.attempt); got != 90 {
		t.Fatalf("nilai = %v, mau 90", got)
	}
}

func TestIntegrationGradeKeyFollowsEdit(t *testing.T) {
	pool, s, _, _, f := newAIEnv(t, "openai", 0)
	ctx := context.Background()
	if _, err := s.StartAttempt(ctx, f.attempt, 30*time.Minute, 0); err != nil {
		t.Fatal(err)
	}
	answer(t, pool, f.attempt, f.pg, `{"choice":"A"}`, 1)
	if _, err := s.ApplyEvent(ctx, f.attempt, attempt.EventSubmit, 0); err != nil {
		t.Fatal(err)
	}
	score := func() float64 {
		t.Helper()
		res, err := s.Evaluate(ctx, f.attempt)
		if err != nil {
			t.Fatal(err)
		}
		return res.Score
	}
	if got := score(); got != 100 {
		t.Fatalf("nilai = %v, mau 100", got)
	}
	if _, err := pool.Exec(ctx, `UPDATE questions SET answer_key = '{"choice":"B"}' WHERE id = $1`, f.pg); err != nil {
		t.Fatal(err)
	}
	// Nilai ulang selalu membaca kunci terbaru, tanpa menunggu ingatan habis.
	if _, err := s.RegradeSchedule(ctx, f.schedule); err != nil {
		t.Fatal(err)
	}
	if got := attemptScore(t, pool, f.attempt); got != 0 {
		t.Fatalf("nilai ulang = %v, mau 0", got)
	}
	if err := s.InvalidatePaket(ctx, f.schedule); err != nil {
		t.Fatal(err)
	}
	if got := score(); got != 0 {
		t.Fatalf("setelah soal diubah = %v, mau 0", got)
	}
}
