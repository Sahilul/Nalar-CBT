package service

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/google/uuid"
)

// graderTimeout membatasi satu penilaian; yang gagal diulang worker.
const graderTimeout = 30 * time.Second

// Grader menghitung nilai attempt yang baru dikumpulkan, paling banyak `slots`
// sekaligus, supaya lonjakan pengumpulan tidak menahan balasan ke siswa lain.
// Antreannya di memori: bila server berhenti, worker menilai sisanya.
type Grader struct {
	exams *ExamService
	ai    *AIService
	log   *slog.Logger
	slots int
	run   func(*GradeJob) error // diganti di test

	mu     sync.Mutex
	jobs   map[uuid.UUID]*GradeJob
	queue  []*GradeJob
	active int
}

// GradeJob adalah satu penilaian yang antre atau sedang berjalan.
type GradeJob struct {
	attemptID uuid.UUID
	done      chan struct{}
	score     *float64
	ai        bool
}

// NewGrader membuat Grader.
func NewGrader(log *slog.Logger, exams *ExamService, aiSvc *AIService, slots int) *Grader {
	g := &Grader{exams: exams, ai: aiSvc, log: log, slots: max(1, slots), jobs: map[uuid.UUID]*GradeJob{}}
	g.run = g.grade
	return g
}

// Submit mengantrekan penilaian attempt. Attempt yang masih diantre atau
// dinilai memakai pekerjaan yang sama, jadi kiriman ulang tidak dihitung dua
// kali.
func (g *Grader) Submit(attemptID uuid.UUID) *GradeJob {
	g.mu.Lock()
	defer g.mu.Unlock()
	if j, ok := g.jobs[attemptID]; ok {
		return j
	}
	j := &GradeJob{attemptID: attemptID, done: make(chan struct{})}
	g.jobs[attemptID] = j
	g.queue = append(g.queue, j)
	if g.active < g.slots {
		g.active++
		go g.work()
	}
	return j
}

// AIQueued melaporkan apakah jawaban uraiannya masuk antrean Koreksi AI. Hanya
// berlaku setelah Wait mengembalikan done.
func (j *GradeJob) AIQueued() bool { return j.ai }

// Wait menunggu paling lama d. done false berarti penilaian belum selesai;
// score nil dengan done true berarti menunggu koreksi uraian atau gagal.
func (j *GradeJob) Wait(d time.Duration) (score *float64, done bool) {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-j.done:
		return j.score, true
	case <-t.C:
		return nil, false
	}
}

func (g *Grader) work() {
	for {
		g.mu.Lock()
		if len(g.queue) == 0 {
			g.queue = nil
			g.active--
			g.mu.Unlock()
			return
		}
		j := g.queue[0]
		g.queue[0] = nil
		g.queue = g.queue[1:]
		g.mu.Unlock()

		if err := g.safeRun(j); err != nil {
			g.log.Error("hitung nilai gagal", "err", err, "attempt", j.attemptID)
		}

		g.mu.Lock()
		delete(g.jobs, j.attemptID)
		g.mu.Unlock()
		close(j.done)
	}
}

// safeRun mencegah panic di goroutine penilaian mematikan seluruh server.
func (g *Grader) safeRun(j *GradeJob) (err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("panic: %v", r)
		}
	}()
	return g.run(j)
}

func (g *Grader) grade(j *GradeJob) error {
	ctx, cancel := context.WithTimeout(context.Background(), graderTimeout)
	defer cancel()
	res, answers, err := g.exams.grade(ctx, j.attemptID)
	if err != nil {
		return err
	}
	if !res.NeedsManual {
		j.score = &res.Score
		return nil
	}
	manual := make(map[uuid.UUID]json.RawMessage)
	for id, v := range res.Items {
		if v < 0 {
			manual[id] = answers[id]
		}
	}
	queued, err := g.ai.enqueue(ctx, j.attemptID, false, manual)
	if err != nil {
		// Tanpa tanda menunggu koreksi, worker mencoba lagi pada putaran berikut.
		return fmt.Errorf("masukkan ke antrean Koreksi AI: %w", err)
	}
	j.ai = queued.Queued > 0
	return g.exams.MarkManualGrading(ctx, j.attemptID)
}
