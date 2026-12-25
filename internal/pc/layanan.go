package pc

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"runtime/debug"
	"strings"
	"sync"
	"time"

	"nalar/internal/exam"
	"nalar/internal/logx"
	"nalar/internal/server"
	"nalar/internal/worker/jalan"
)

// logBerputar menulis log dan memulai berkas baru setelah batasLog.
type logBerputar struct {
	mu   sync.Mutex
	path string
	f    *os.File
	n    int64
}

func (l *logBerputar) Write(b []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.f == nil || l.n > batasLog {
		if l.f != nil {
			_ = l.f.Close()
		}
		f, err := bukaLog(l.path)
		if err != nil {
			return 0, err
		}
		l.f, l.n = f, 0
		if fi, err := f.Stat(); err == nil {
			l.n = fi.Size()
		}
	}
	n, err := l.f.Write(b)
	l.n += int64(n)
	return n, err
}

func (l *logBerputar) Close() error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.f == nil {
		return nil
	}
	err := l.f.Close()
	l.f = nil
	return err
}

// Jalankan menyalakan Redis, server, dan worker sampai ctx dibatalkan.
// PostgreSQL berjalan sebagai layanan Windows sendiri.
func Jalankan(ctx context.Context, f Folder, versi string, layar io.Writer) (err error) {
	berkas := &logBerputar{path: f.logNalar()}
	defer func() { _ = berkas.Close() }()
	var tujuan io.Writer = berkas
	if layar != nil {
		tujuan = io.MultiWriter(berkas, layar)
	}
	log := slog.New(slog.NewJSONHandler(tujuan, &slog.HandlerOptions{Level: slog.LevelInfo}))
	slog.SetDefault(log)
	defer func() {
		if r := recover(); r != nil {
			log.Error("Nalar berhenti mendadak", "err", r, "jejak", string(debug.Stack()))
			err = fmt.Errorf("berhenti mendadak: %v", r)
		}
		// Dibaca `status` supaya panel bisa menyebut penyebabnya.
		if err != nil {
			log.Error("Nalar berhenti", "err", err)
			_ = os.WriteFile(f.galat(), []byte(err.Error()), 0o640) //nolint:gosec // dibaca panel
		}
	}()
	ctx = logx.WithLogger(ctx, log)

	p, err := f.baca()
	if err != nil {
		return fmt.Errorf("baca pengaturan: %w", err)
	}
	log.Info("Nalar PC mulai", "versi", versi, "port", p.Port)
	jaga, hentiJaga := context.WithCancel(ctx)
	defer hentiJaga()
	go jagaDB(jaga, log)
	if err := p.tungguDB(ctx, 5*time.Minute); err != nil {
		return err
	}
	if !portBebas("0.0.0.0", p.Port) {
		return fmt.Errorf("port %d sedang dipakai program lain di PC ini. Ganti port lewat Pengelola Nalar CBT", p.Port)
	}
	if !portBebas("127.0.0.1", p.PortRedis) {
		log.Warn("port Redis masih dipakai, mencoba mengambil alih", "port", p.PortRedis)
	}

	f.buangSisaRedis()
	rds := &Redis{
		Exe: f.redisExe(), Dir: f.redis(), Log: filepath.Join(f.log(), "redis.log"),
		Port: p.PortRedis, Password: p.SandiRedis, Logger: log,
	}
	if err := rds.Mulai(ctx); err != nil {
		return err
	}
	defer rds.Berhenti()
	if err := f.rapikanRedis(ctx, p, rds, log); err != nil {
		log.Warn("data Redis belum dirapikan", "err", err)
	}

	cfg, err := p.konfigurasi(f)
	if err != nil {
		return err
	}
	app, err := server.New(ctx, cfg, log)
	if err != nil {
		return err
	}
	defer app.Close()

	ctx, henti := context.WithCancel(ctx)
	defer henti()
	galat := make(chan error, 2)
	var wg sync.WaitGroup
	jalankan := func(nama string, fn func() error) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := fn(); err != nil {
				galat <- fmt.Errorf("%s: %w", nama, err)
			}
			henti()
		}()
	}
	jalankan("server", func() error { return app.Run(ctx) })
	jalankan("worker", func() error { return jalan.Jalankan(ctx, cfg, log) })
	wg.Add(1)
	go func() { defer wg.Done(); f.rawat(ctx, log) }()
	if !p.BolehTidur {
		cegahTidur(ctx)
	}
	_ = os.Remove(f.galat())

	<-ctx.Done()
	wg.Wait()
	select {
	case err := <-galat:
		return err
	default:
		log.Info("Nalar PC berhenti")
		return nil
	}
}

// jagaDB menyalakan lagi database yang berhenti mendadak. pg_ctl melapor ke
// Windows seolah berhenti normal, jadi pemulihan layanan dari Windows tidak
// berjalan. Nalar selalu dimatikan lebih dulu daripada database, jadi database
// yang mati selagi Nalar menyala pasti bukan disengaja.
func jagaDB(ctx context.Context, log *slog.Logger) {
	const awal, terlama = 2 * time.Second, 30 * time.Second
	tunggu := awal
	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(tunggu):
		}
		switch keadaanLayanan(layananDB) {
		case KeadaanMati:
			log.Error("database berhenti, dihidupkan lagi")
			if err := nyalakanDB(); err != nil {
				log.Error("database belum bisa dihidupkan", "err", err)
			}
			tunggu = min(tunggu*2, terlama)
		case KeadaanMenyala:
			tunggu = awal
		}
	}
}

// batasRedis adalah ukuran berkas Redis sebelum dikosongkan.
const batasRedis = 256 << 20

// rapikanRedis mengosongkan Redis yang sudah besar bila tidak ada ujian dan
// semua jawaban sudah masuk database. Akibatnya semua orang perlu login lagi.
func (f Folder) rapikanRedis(ctx context.Context, p Pengaturan, rds *Redis, log *slog.Logger) error {
	ukuran := ukuranFolder(filepath.Join(f.redis(), "appendonlydir"))
	if ukuran < batasRedis {
		return nil
	}
	n, err := p.siswaAktif(ctx)
	if err != nil || n > 0 {
		return err
	}
	rdb := rds.klien()
	defer func() { _ = rdb.Close() }()
	aliran, err := rdb.XInfoStream(ctx, exam.StreamKey).Result()
	if err != nil && !strings.Contains(err.Error(), "no such key") {
		return err
	}
	if err == nil {
		grup, err := rdb.XInfoGroups(ctx, exam.StreamKey).Result()
		if err != nil {
			return err
		}
		for _, g := range grup {
			if g.Pending > 0 || g.LastDeliveredID != aliran.LastGeneratedID {
				return nil
			}
		}
	}
	log.Info("Redis dikosongkan karena berkasnya besar", "ukuran_mb", ukuran>>20)
	rds.Berhenti()
	if err := os.RemoveAll(filepath.Join(f.redis(), "appendonlydir")); err != nil {
		log.Warn("berkas Redis lama tidak bisa dihapus", "err", err)
	}
	return rds.Mulai(ctx)
}

// rawat membuat cadangan harian saat tidak ada siswa yang mengerjakan.
func (f Folder) rawat(ctx context.Context, log *slog.Logger) {
	tunggu := 10 * time.Minute
	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(tunggu):
		}
		tunggu = 30 * time.Minute
		p, err := f.baca()
		if err != nil {
			continue
		}
		if !f.waktunyaCadangan(time.Now()) {
			continue
		}
		if n, err := p.siswaAktif(ctx); err != nil || n > 0 {
			continue
		}
		if err := f.cadanganHarian(ctx, p); err != nil {
			log.Error("cadangan harian gagal", "err", err)
			continue
		}
		log.Info("cadangan harian selesai")
	}
}

func (f Folder) waktunyaCadangan(kini time.Time) bool {
	for _, c := range daftarCadangan(f.cadangan()) {
		if strings.HasSuffix(c.Nama, "-"+labelOtomatis+".tar") {
			return kini.Sub(c.Waktu) > 20*time.Hour
		}
	}
	return true
}

// ResetAdmin mengganti password akun admin tanpa mematikan Nalar.
func (f Folder) ResetAdmin(ctx context.Context) (pengguna, sandi string, err error) {
	p, err := f.baca()
	if err != nil {
		return "", "", err
	}
	cfg, err := p.konfigurasi(f)
	if err != nil {
		return "", "", err
	}
	sandi = acakDari("abcdefghjkmnpqrstuvwxyz23456789", 10)
	pengguna, err = server.ResetAdmin(ctx, cfg, sandi)
	return pengguna, sandi, err
}
