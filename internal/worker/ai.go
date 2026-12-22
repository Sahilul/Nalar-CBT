package worker

import (
	"context"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"

	"nalar/internal/service"
)

// AIGrader menjalankan antrean Koreksi AI: mengambil pekerjaan sebanyak
// ai.concurrency dan menilainya bersamaan. Beberapa worker aman berjalan
// bersamaan karena pekerjaan diambil dengan SKIP LOCKED.
type AIGrader struct {
	log   *slog.Logger
	svc   *service.AIService
	every time.Duration

	running atomic.Int32
	wake    chan struct{}
	wg      sync.WaitGroup
}

// NewAIGrader membuat worker Koreksi AI.
func NewAIGrader(log *slog.Logger, svc *service.AIService) *AIGrader {
	return &AIGrader{log: log, svc: svc, every: 2 * time.Second, wake: make(chan struct{}, 1)}
}

// Run menjalankan loop sampai ctx dibatalkan, lalu menunggu pekerjaan yang
// sedang berjalan selesai (pekerjaan yang terputus dikembalikan ke antrean).
func (w *AIGrader) Run(ctx context.Context) {
	ticker := time.NewTicker(w.every)
	defer ticker.Stop()
	defer w.wg.Wait()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		case <-w.wake:
		}
		w.tick(ctx)
	}
}

func (w *AIGrader) tick(ctx context.Context) {
	st, err := w.svc.Settings(ctx)
	if err != nil {
		w.log.Warn("baca pengaturan Koreksi AI gagal", "err", err)
		return
	}
	if !st.Enabled || st.Halt != nil {
		return
	}
	free := st.Concurrency - int(w.running.Load())
	if free <= 0 {
		return
	}
	jobs, err := w.svc.Claim(ctx, free)
	if err != nil {
		if ctx.Err() == nil {
			w.log.Warn("ambil pekerjaan Koreksi AI gagal", "err", err)
		}
		return
	}
	for _, job := range jobs {
		w.running.Add(1)
		w.wg.Add(1)
		go func(job service.AIJob) {
			defer w.wg.Done()
			defer func() {
				w.running.Add(-1)
				select {
				case w.wake <- struct{}{}:
				default:
				}
			}()
			out, err := w.svc.Run(ctx, job)
			switch {
			case err != nil:
				w.log.Warn("pekerjaan Koreksi AI gagal dicatat", "job", job.ID, "err", err)
			case out == service.AIHalted && ctx.Err() == nil:
				w.log.Warn("antrean Koreksi AI berhenti", "job", job.ID)
			}
		}(job)
	}
}
