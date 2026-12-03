package worker

import (
	"context"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// PartitionMonthsAhead adalah jumlah bulan ke depan yang partisinya
// disiapkan untuk attempt_answers dan attempt_events.
const PartitionMonthsAhead = 3

// EnsurePartitions membuat partisi bulanan attempt_answers dan
// attempt_events untuk bulan berjalan sampai PartitionMonthsAhead bulan ke
// depan (fungsi SQL dari migrasi 0034). Partisi yang gagal dibuat, misalnya
// karena partisi DEFAULT sudah berisi baris bulan itu, dikembalikan sebagai
// daftar pesan; INSERT tetap aman karena masuk ke partisi DEFAULT.
func EnsurePartitions(ctx context.Context, pool *pgxpool.Pool) ([]string, error) {
	var failed []string
	err := pool.QueryRow(ctx,
		"SELECT ensure_attempt_partitions(date_trunc('month', now())::date, $1)",
		PartitionMonthsAhead).Scan(&failed)
	return failed, err
}

// LogEnsurePartitions menjalankan EnsurePartitions dan hanya mencatat
// kegagalan ke log (tidak pernah menghentikan proses).
func LogEnsurePartitions(ctx context.Context, log *slog.Logger, pool *pgxpool.Pool) {
	failed, err := EnsurePartitions(ctx, pool)
	if err != nil {
		log.Error("siapkan partisi jawaban gagal", "err", err)
		return
	}
	for _, f := range failed {
		log.Warn("partisi jawaban tidak bisa dibuat; baris bulan itu tetap di partisi default", "detail", f)
	}
}

// Partitions menyiapkan partisi bulanan secara berkala.
type Partitions struct {
	log   *slog.Logger
	pool  *pgxpool.Pool
	every time.Duration
}

// NewPartitions membuat job partisi.
func NewPartitions(log *slog.Logger, pool *pgxpool.Pool) *Partitions {
	return &Partitions{log: log, pool: pool, every: 6 * time.Hour}
}

// Run menyiapkan partisi saat mulai lalu setiap selang, sampai ctx dibatalkan.
func (p *Partitions) Run(ctx context.Context) {
	LogEnsurePartitions(ctx, p.log, p.pool)
	ticker := time.NewTicker(p.every)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			LogEnsurePartitions(ctx, p.log, p.pool)
		}
	}
}
