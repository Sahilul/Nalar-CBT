package service

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/google/uuid"

	"nalar/internal/db/gen"
	"nalar/internal/domain/attempt"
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
		var needsManual, skipped bool
		err := s.WithAttemptLock(ctx, id, func(ex *ExamService, q *gen.Queries) error {
			if err := ex.regradeTries(ctx, q, id, scheduleID); err != nil {
				return err
			}
			att, err := ex.GetAttempt(ctx, id)
			if err != nil || (att.Status != attempt.StatusSubmitted && att.Status != attempt.StatusGraded) {
				skipped = err == nil
				return err
			}
			_, needsManual, err = ex.Grade(ctx, id)
			return err
		})
		switch {
		case skipped:
			// Sedang mengulang atau baru di-reset: tidak ada kiriman untuk dinilai.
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

// regradeTries menghitung ulang nilai percobaan lama dengan kunci terbaru.
// Nilai akhir diambil dari yang tertinggi, jadi percobaan lama harus ikut
// kunci yang sama dengan percobaan terakhir.
func (s *ExamService) regradeTries(ctx context.Context, q *gen.Queries, attemptID, scheduleID uuid.UUID) error {
	rows, err := q.ListAttemptTryAnswers(ctx, attemptID)
	if err != nil {
		return err
	}
	for _, r := range rows {
		var saved []triedAnswer
		if err := json.Unmarshal(r.Answers, &saved); err != nil {
			return fmt.Errorf("jawaban percobaan %d: %w", r.TryNo, err)
		}
		answers := make(map[uuid.UUID]json.RawMessage, len(saved))
		reviews := make(map[uuid.UUID]float64, len(saved))
		for _, a := range saved {
			answers[a.QuestionID] = a.Answer
			if a.Review != nil {
				reviews[a.QuestionID] = a.Review.Score
			}
		}
		res, err := s.evaluate(ctx, scheduleID, timePtr(r.SubmittedAt), answers, reviews)
		if err != nil {
			return err
		}
		if res.NeedsManual {
			continue // soalnya kini bertipe uraian; nilai lama dipertahankan
		}
		if err := q.SetAttemptTryScore(ctx, gen.SetAttemptTryScoreParams{AttemptID: attemptID, TryNo: r.TryNo, Score: numericFromFloat(res.Score)}); err != nil {
			return err
		}
	}
	return nil
}
