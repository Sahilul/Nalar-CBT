package service

import (
	"context"
	"errors"

	"github.com/google/uuid"

	"nalar/internal/db/gen"
)

// WithAttemptLock menjalankan fn dalam satu transaksi yang memegang kunci per
// attempt (pg_advisory_xact_lock). Simpan koreksi, Nilai ulang, dan hitung
// nilai yang memakai kunci ini berjalan bergantian, sehingga nilai akhir
// selalu dihitung dari koreksi terbaru. ex dan q memakai transaksi itu, jadi
// semua kueri fn berjalan di koneksi yang sama dan ikut di-commit bersama.
func (s *ExamService) WithAttemptLock(ctx context.Context, attemptID uuid.UUID, fn func(ex *ExamService, q *gen.Queries) error) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	q := s.q.WithTx(tx)
	if err := q.LockAttemptGrading(ctx, attemptID); err != nil {
		return err
	}
	ex := &ExamService{q: q, pool: s.pool, store: s.store, notify: s.notify}
	if err := fn(ex, q); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// RegradeResult merangkum hasil Nilai ulang satu jadwal.
type RegradeResult struct {
	// Graded adalah attempt yang nilainya dihitung ulang dan disimpan.
	Graded int
	// Pending adalah attempt yang masih menunggu koreksi uraian.
	Pending int
	// Failed adalah attempt yang gagal dinilai.
	Failed int
}

// RegradeSchedule menilai ulang semua attempt jadwal yang sudah dikumpulkan
// dengan kunci jawaban terbaru (jalur Grade yang sama). Soal yang ditambahkan
// setelah attempt dikumpulkan tidak ikut dinilai (lihat Evaluate).
func (s *ExamService) RegradeSchedule(ctx context.Context, scheduleID uuid.UUID) (RegradeResult, error) {
	ids, err := s.q.ListRegradeAttempts(ctx, scheduleID)
	if err != nil {
		return RegradeResult{}, err
	}
	var res RegradeResult
	for _, id := range ids {
		if err := ctx.Err(); err != nil {
			return res, err
		}
		var needsManual bool
		err := s.WithAttemptLock(ctx, id, func(ex *ExamService, _ *gen.Queries) error {
			var gerr error
			_, needsManual, gerr = ex.Grade(ctx, id)
			return gerr
		})
		switch {
		case errors.Is(err, ErrNotSubmitted):
			// Di-reset sejak daftar diambil; tidak ada nilai untuk dihitung.
		case err != nil:
			res.Failed++
		case needsManual:
			res.Pending++
		default:
			res.Graded++
		}
	}
	return res, nil
}
