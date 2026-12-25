// Package jalan merangkai semua job latar jadi satu, dipakai cmd/worker dan
// cmd/pc.
package jalan

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"

	"nalar/internal/config"
	"nalar/internal/db"
	"nalar/internal/exam"
	"nalar/internal/monitor"
	"nalar/internal/service"
	"nalar/internal/storage"
	"nalar/internal/worker"
)

// Jalankan menjalankan job latar sampai ctx dibatalkan.
func Jalankan(ctx context.Context, cfg config.Config, log *slog.Logger) error {
	pool, err := db.NewPool(ctx, db.PoolConfig{
		URL:            cfg.Postgres.URL,
		MaxConns:       cfg.Postgres.MaxConns,
		MinConns:       cfg.Postgres.MinConns,
		ConnectTimeout: 5 * time.Second,
	})
	if err != nil {
		return err
	}
	defer pool.Close()

	rdb := redis.NewClient(&redis.Options{
		Addr:     cfg.Redis.Addr,
		Password: cfg.Redis.Password,
		DB:       cfg.Redis.DB,
	})
	defer func() { _ = rdb.Close() }()
	if err := rdb.Ping(ctx).Err(); err != nil {
		return fmt.Errorf("ping redis: %w", err)
	}

	store := exam.NewStore(rdb)
	exams := service.NewExamService(pool, store)
	// Auto-submit oleh worker ikut dikirim ke Monitor lewat Redis.
	monitors := service.NewMonitorService(pool)
	exams.SetNotifier(func(ctx context.Context, ids []uuid.UUID) {
		rows, err := monitors.Rows(ctx, ids)
		if err != nil {
			log.Warn("baris monitor gagal dibaca", "jumlah", len(ids), "err", err)
			return
		}
		for _, row := range rows {
			_ = monitor.PublishRemote(ctx, redisPub{rdb}, monitor.Message{
				Type: "row", ScheduleID: row.ScheduleID.String(), Data: row, Origin: "worker",
			})
		}
	})

	host, _ := os.Hostname()
	consumer := fmt.Sprintf("%s-%d", host, os.Getpid())

	log.Info("nalar worker mulai", "consumer", consumer)

	// Koreksi AI membaca gambar soal dan jawaban dari penyimpanan media.
	files, err := storage.Open(ctx, cfg.Storage.Driver, cfg.Storage.Dir, storage.S3Config{
		Endpoint:  cfg.S3.Endpoint,
		AccessKey: cfg.S3.AccessKey,
		SecretKey: cfg.S3.SecretKey,
		Bucket:    cfg.S3.Bucket,
		UseSSL:    cfg.S3.UseSSL,
		Region:    cfg.S3.Region,
	})
	var media *service.MediaService
	if err != nil {
		log.Warn("penyimpanan media tidak tersedia; Koreksi AI tidak mengirim gambar", "err", err)
	} else {
		media = service.NewMediaService(pool, files)
	}
	aiSvc := service.NewAIService(pool, exams, media, cfg.AppKey)

	autosave := worker.NewAutosave(log, store, exams, consumer)
	autoSubmit := worker.NewAutoSubmit(log, exams)
	autoSubmit.SetAI(aiSvc)
	partitions := worker.NewPartitions(log, pool)
	aiGrader := worker.NewAIGrader(log, aiSvc)

	go autosave.Run(ctx)
	go autoSubmit.Run(ctx)
	go partitions.Run(ctx)
	aiDone := make(chan struct{})
	go func() {
		defer close(aiDone)
		aiGrader.Run(ctx)
	}()

	<-ctx.Done()
	// Tunggu pekerjaan AI yang berjalan mengembalikan dirinya ke antrean.
	<-aiDone
	log.Info("nalar worker berhenti")
	return nil
}

// redisPub membungkus klien Redis agar cocok dengan monitor.Publisher.
type redisPub struct{ rdb *redis.Client }

func (p redisPub) Publish(ctx context.Context, channel string, message any) error {
	return p.rdb.Publish(ctx, channel, message).Err()
}
