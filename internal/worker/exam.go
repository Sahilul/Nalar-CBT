// Package worker menjalankan proses latar: autosave dan auto-submit.
package worker

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/redis/go-redis/v9"

	"nalar/internal/domain/attempt"
	"nalar/internal/exam"
	"nalar/internal/service"
)

// Autosave memindahkan entri Redis Stream ke Postgres.
type Autosave struct {
	log      *slog.Logger
	store    *exam.Store
	exams    *service.ExamService
	batch    int64
	block    time.Duration
	consumer string
	// reclaimEvery: selang pemeriksaan entri tertunda; minIdle: umur entri
	// tertunda sebelum diambil alih; maxDeliveries: batas kirim ulang
	// sebelum entri dipindah ke stream entri gagal.
	reclaimEvery  time.Duration
	minIdle       time.Duration
	maxDeliveries int64
}

// NewAutosave membuat worker autosave.
func NewAutosave(log *slog.Logger, store *exam.Store, exams *service.ExamService, consumer string) *Autosave {
	return &Autosave{
		log:           log,
		store:         store,
		exams:         exams,
		batch:         200,
		block:         2 * time.Second,
		consumer:      consumer,
		reclaimEvery:  time.Minute,
		minIdle:       time.Minute,
		maxDeliveries: 50,
	}
}

// Run menjalankan loop worker sampai ctx dibatalkan. Entri yang tertunda
// (consumer lama mati, atau simpan gagal) diambil alih saat mulai dan
// secara berkala.
func (w *Autosave) Run(ctx context.Context) {
	if err := w.store.EnsureGroup(ctx); err != nil {
		w.log.Error("buat group autosave gagal", "err", err)
	}
	w.reclaim(ctx)
	lastReclaim := time.Now()
	for {
		if ctx.Err() != nil {
			return
		}
		if time.Since(lastReclaim) >= w.reclaimEvery {
			w.reclaim(ctx)
			lastReclaim = time.Now()
		}
		msgs, err := w.store.ReadAutosave(ctx, w.consumer, w.batch, w.block)
		if err != nil {
			if errors.Is(err, context.Canceled) {
				return
			}
			w.log.Error("baca autosave gagal", "err", err)
			time.Sleep(time.Second)
			continue
		}
		if len(msgs) == 0 {
			continue
		}
		w.process(ctx, msgs)
	}
}

// process menyimpan entri ke Postgres satu per satu dan hanya meng-ack yang
// berhasil. Entri yang gagal tetap tertunda dan dikembalikan.
func (w *Autosave) process(ctx context.Context, msgs []redis.XMessage) []redis.XMessage {
	done := make([]string, 0, len(msgs))
	entries := make([]exam.AutosaveEntry, 0, len(msgs))
	pending := make([]redis.XMessage, 0, len(msgs))
	for _, m := range msgs {
		e, perr := exam.ParseAutosave(m)
		if perr != nil {
			w.log.Warn("entri autosave rusak", "id", m.ID, "err", perr)
			done = append(done, m.ID)
			continue
		}
		entries = append(entries, e)
		pending = append(pending, m)
	}
	var failed []redis.XMessage
	var firstErr error
	if len(entries) > 0 {
		for i, err := range w.exams.FlushAnswers(ctx, entries) {
			if err == nil {
				done = append(done, pending[i].ID)
				continue
			}
			if firstErr == nil {
				firstErr = err
			}
			failed = append(failed, pending[i])
		}
	}
	if firstErr != nil {
		w.log.Error("simpan autosave gagal", "err", firstErr, "gagal", len(failed), "n", len(entries))
	}
	if err := w.store.AckAutosave(ctx, done...); err != nil {
		w.log.Error("ack autosave gagal", "err", err)
	}
	return failed
}

// reclaim mengambil alih entri tertunda yang sudah lama, memprosesnya lagi,
// dan memindahkan entri yang terus gagal ke stream entri gagal.
func (w *Autosave) reclaim(ctx context.Context) {
	start := "0-0"
	// Batas halaman supaya satu putaran tidak berjalan tanpa akhir.
	for page := 0; page < 100; page++ {
		msgs, next, err := w.store.ClaimStaleAutosave(ctx, w.consumer, w.minIdle, start, w.batch)
		if err != nil {
			if ctx.Err() == nil {
				w.log.Error("ambil alih autosave tertunda gagal", "err", err)
			}
			return
		}
		if len(msgs) > 0 {
			w.log.Info("memproses ulang autosave tertunda", "n", len(msgs))
			if failed := w.process(ctx, msgs); len(failed) > 0 {
				moved, derr := w.store.DeadLetterAutosave(ctx, failed, w.maxDeliveries)
				if derr != nil {
					w.log.Error("pindah autosave gagal ke stream gagal", "err", derr)
				}
				if moved > 0 {
					w.log.Error("autosave terus gagal, dipindah ke "+exam.DeadStreamKey, "n", moved)
				}
			}
		}
		if next == "" || next == "0-0" {
			return
		}
		start = next
	}
}

// AutoSubmit menyelesaikan attempt yang lewat deadline dan menilai attempt
// yang sudah dikumpulkan tapi belum bernilai.
type AutoSubmit struct {
	log   *slog.Logger
	exams *service.ExamService
	ai    *service.AIService
	every time.Duration
}

// SetAI memasang Koreksi AI: attempt yang menunggu koreksi uraian dimasukkan
// ke antrean AI bila jadwalnya memakai Koreksi AI.
func (w *AutoSubmit) SetAI(svc *service.AIService) { w.ai = svc }

// NewAutoSubmit membuat worker auto-submit.
func NewAutoSubmit(log *slog.Logger, exams *service.ExamService) *AutoSubmit {
	return &AutoSubmit{log: log, exams: exams, every: 15 * time.Second}
}

// Run menjalankan loop auto-submit sampai ctx dibatalkan.
func (w *AutoSubmit) Run(ctx context.Context) {
	ticker := time.NewTicker(w.every)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			w.tick(ctx)
		}
	}
}

func (w *AutoSubmit) tick(ctx context.Context) {
	rows, err := w.exams.ListExpiredAttempts(ctx, 200)
	if err != nil {
		w.log.Error("ambil attempt kedaluwarsa gagal", "err", err)
		return
	}
	for _, r := range rows {
		if _, err := w.exams.ApplyEvent(ctx, r.ID, attempt.EventTimeout, 0); err != nil {
			w.log.Warn("auto-submit gagal", "attempt", r.ID, "err", err)
			continue
		}
		// Nilai langsung dihitung seperti submit manual.
		if _, _, err := w.exams.Grade(ctx, r.ID); err != nil {
			w.log.Warn("penilaian auto-submit gagal", "attempt", r.ID, "err", err)
		}
	}
	if len(rows) > 0 {
		w.log.Info("auto-submit dijalankan", "n", len(rows))
	}
	w.gradePending(ctx)
}

// gradePending menilai ulang attempt 'submitted' yang nilainya masih kosong
// (penilaian sebelumnya gagal atau terputus). Attempt dengan esai yang belum
// dikoreksi ditandai supaya tidak dihitung ulang setiap putaran.
func (w *AutoSubmit) gradePending(ctx context.Context) {
	ids, err := w.exams.ListUngradedSubmitted(ctx, 50)
	if err != nil {
		w.log.Error("ambil attempt belum dinilai gagal", "err", err)
		return
	}
	for _, id := range ids {
		_, needsManual, err := w.exams.Grade(ctx, id)
		if err != nil {
			w.log.Warn("penilaian ulang gagal", "attempt", id, "err", err)
			continue
		}
		if needsManual {
			if err := w.exams.MarkManualGrading(ctx, id); err != nil {
				w.log.Warn("tandai menunggu koreksi gagal", "attempt", id, "err", err)
			}
			if w.ai != nil {
				if _, err := w.ai.Enqueue(ctx, id, false); err != nil {
					w.log.Warn("masukkan ke antrean Koreksi AI gagal", "attempt", id, "err", err)
				}
			}
		}
	}
}
