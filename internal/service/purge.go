package service

import (
	"context"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"
)

// ErrPurgeConfirm adalah kesalahan bila teks konfirmasi tidak cocok.
var ErrPurgeConfirm = errors.New("teks konfirmasi tidak cocok")

// PurgeConfirmText adalah teks yang wajib diketik pengguna.
const PurgeConfirmText = "HAPUS DATA"

// PurgeResult merangkum jumlah baris yang dihapus per tabel.
type PurgeResult struct {
	Attempts     int64 `json:"attempts"`
	Answers      int64 `json:"answers"`
	Events       int64 `json:"events"`
	Reviews      int64 `json:"reviews"`
	Devices      int64 `json:"devices"`
	ItemStats    int64 `json:"item_statistics"`
	BankStats    int64 `json:"bank_statistics"`
	AttemptEvent int64 `json:"attempt_events"`
}

// PurgeService menghapus data transaksi ujian.
type PurgeService struct {
	pool *pgxpool.Pool
}

// NewPurgeService membuat layanan hapus data transaksi.
func NewPurgeService(pool *pgxpool.Pool) *PurgeService {
	return &PurgeService{pool: pool}
}

// purgeTables adalah tabel transaksi yang dihapus, urut dari anak ke induk.
var purgeTables = []string{
	"attempt_answers",
	"attempt_events",
	"essay_reviews",
	"devices",
	"item_statistics",
	"bank_statistics",
	"exam_attempts",
}

// Purge menghapus seluruh data transaksi ujian bila teks konfirmasi cocok.
func (s *PurgeService) Purge(ctx context.Context, confirm string) (PurgeResult, error) {
	var res PurgeResult
	if strings.TrimSpace(confirm) != PurgeConfirmText {
		return res, ErrPurgeConfirm
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return res, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	counts := make(map[string]int64, len(purgeTables))
	for _, t := range purgeTables {
		var n int64
		if err := tx.QueryRow(ctx, "SELECT count(*) FROM "+t).Scan(&n); err != nil {
			return res, err
		}
		counts[t] = n
		if _, err := tx.Exec(ctx, "DELETE FROM "+t); err != nil {
			return res, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return res, err
	}
	res.Attempts = counts["exam_attempts"]
	res.Answers = counts["attempt_answers"]
	res.AttemptEvent = counts["attempt_events"]
	res.Reviews = counts["essay_reviews"]
	res.Devices = counts["devices"]
	res.ItemStats = counts["item_statistics"]
	res.BankStats = counts["bank_statistics"]
	res.Events = counts["attempt_events"]
	return res, nil
}

// Preview menghitung jumlah baris yang akan dihapus tanpa menghapus.
func (s *PurgeService) Preview(ctx context.Context) (PurgeResult, error) {
	var res PurgeResult
	counts := make(map[string]int64, len(purgeTables))
	for _, t := range purgeTables {
		var n int64
		if err := s.pool.QueryRow(ctx, "SELECT count(*) FROM "+t).Scan(&n); err != nil {
			return res, err
		}
		counts[t] = n
	}
	res.Attempts = counts["exam_attempts"]
	res.Answers = counts["attempt_answers"]
	res.AttemptEvent = counts["attempt_events"]
	res.Reviews = counts["essay_reviews"]
	res.Devices = counts["devices"]
	res.ItemStats = counts["item_statistics"]
	res.BankStats = counts["bank_statistics"]
	res.Events = counts["attempt_events"]
	return res, nil
}
