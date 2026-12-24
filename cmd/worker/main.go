// Command worker menjalankan job latar Nalar CBT (flush jawaban, auto-submit,
// partisi bulanan, Koreksi AI).
package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"

	"nalar/internal/config"
	"nalar/internal/db"
	"nalar/internal/db/gen"
	"nalar/internal/exam"
	"nalar/internal/logx"
	"nalar/internal/monitor"
	"nalar/internal/service"
	"nalar/internal/storage"
	"nalar/internal/worker"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintf(os.Stderr, "fatal: %v\n", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	log := logx.New(cfg.LogLevel)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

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
	monitors := service.NewMonitorService(gen.New(pool))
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
