// Package worker menjalankan proses latar: autosave dan auto-submit.
package worker

import (
	"context"
	"errors"
	"log/slog"
	"time"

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
}

// NewAutosave membuat worker autosave.
func NewAutosave(log *slog.Logger, store *exam.Store, exams *service.ExamService, consumer string) *Autosave {
	return &Autosave{
		log:      log,
		store:    store,
		exams:    exams,
		batch:    200,
		block:    2 * time.Second,
		consumer: consumer,
	}
}

// Run menjalankan loop worker sampai ctx dibatalkan.
func (w *Autosave) Run(ctx context.Context) {
	if err := w.store.EnsureGroup(ctx); err != nil {
		w.log.Error("buat group autosave gagal", "err", err)
	}
	for {
		if ctx.Err() != nil {
			return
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
		entries := make([]exam.AutosaveEntry, 0, len(msgs))
		ids := make([]string, 0, len(msgs))
		for _, m := range msgs {
			e, perr := exam.ParseAutosave(m)
			if perr != nil {
				w.log.Warn("entri autosave rusak", "id", m.ID, "err", perr)
				ids = append(ids, m.ID)
				continue
			}
			entries = append(entries, e)
			ids = append(ids, m.ID)
		}
		if len(entries) > 0 {
			if err := w.exams.FlushAnswers(ctx, entries); err != nil {
				w.log.Error("simpan autosave gagal", "err", err, "n", len(entries))
				continue
			}
		}
		if err := w.store.AckAutosave(ctx, ids...); err != nil {
			w.log.Error("ack autosave gagal", "err", err)
		}
	}
}

// AutoSubmit menyelesaikan attempt yang lewat deadline.
type AutoSubmit struct {
	log   *slog.Logger
	exams *service.ExamService
	every time.Duration
}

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
}
