package pc

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/redis/go-redis/v9"
)

// Redis menyalakan redis-server dan menghidupkannya lagi bila berhenti.
type Redis struct {
	Exe      string
	Dir      string
	Log      string
	Port     int
	Password string
	// Fsync adalah nilai appendfsync. Kosong berarti "always": jawaban sudah
	// di disk sebelum siswa melihat "tersimpan".
	Fsync  string
	Logger *slog.Logger

	mu    sync.Mutex
	p     *proses
	henti context.CancelFunc
	usai  chan struct{}
	ulang int
}

// Alamat adalah alamat Redis untuk klien.
func (r *Redis) Alamat() string { return fmt.Sprintf("127.0.0.1:%d", r.Port) }

// Ulang adalah jumlah Redis dihidupkan ulang sejak Mulai.
func (r *Redis) Ulang() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.ulang
}

func (r *Redis) klien() *redis.Client {
	return redis.NewClient(&redis.Options{
		Addr: r.Alamat(), Password: r.Password, PoolSize: 1, MaxRetries: -1,
		DialTimeout: 2 * time.Second, ReadTimeout: 2 * time.Second, WriteTimeout: 2 * time.Second,
	})
}

// tulisKonfigurasi memakai path relatif saja: redis-windows berjalan di atas
// Cygwin yang membaca path Windows dengan cara berbeda.
func (r *Redis) tulisKonfigurasi() error {
	if err := os.MkdirAll(r.Dir, 0o750); err != nil {
		return err
	}
	fsync := r.Fsync
	if fsync == "" {
		fsync = "always"
	}
	isi := strings.Join([]string{
		"bind 127.0.0.1",
		fmt.Sprintf("port %d", r.Port),
		"protected-mode yes",
		"requirepass " + r.Password,
		"dir ./",
		"daemonize no",
		"appendonly yes",
		"appendfsync " + fsync,
		"aof-load-truncated yes",
		"aof-load-corrupt-tail-max-size 1048576",
		// fork di Windows tidak andal, jadi tidak ada penulisan ulang di latar.
		"auto-aof-rewrite-percentage 0",
		`save ""`,
		"maxmemory-policy noeviction",
		"maxclients 512",
		"",
	}, "\n")
	return os.WriteFile(filepath.Join(r.Dir, "redis.conf"), []byte(isi), 0o600)
}

// Mulai menyalakan Redis dan mengawasinya sampai Berhenti dipanggil.
func (r *Redis) Mulai(ctx context.Context) error {
	if err := r.tulisKonfigurasi(); err != nil {
		return fmt.Errorf("tulis konfigurasi Redis: %w", err)
	}
	r.hentikanSisa(ctx)
	if err := r.nyalakan(ctx); err != nil {
		if ctx.Err() != nil {
			return err
		}
		// Berkas jawaban sementara yang tidak terbaca disisihkan supaya ujian
		// tetap bisa jalan; jawaban yang sudah di database tidak terpengaruh.
		if !r.sisihkanData(err) {
			return err
		}
		if err := r.nyalakan(ctx); err != nil {
			return err
		}
	}
	jaga, henti := context.WithCancel(context.Background())
	r.mu.Lock()
	r.henti, r.usai = henti, make(chan struct{})
	r.mu.Unlock()
	go r.awasi(jaga, r.usai)
	return nil
}

func (r *Redis) nyalakan(ctx context.Context) error {
	p, err := jalankanProses(r.Exe, r.Dir, r.Log, nil, "redis.conf")
	if err != nil {
		return err
	}
	r.mu.Lock()
	r.p = p
	r.mu.Unlock()

	rdb := r.klien()
	defer func() { _ = rdb.Close() }()
	// Memuat berkas AOF besar bisa memakan waktu.
	batas := time.Now().Add(2 * time.Minute)
	for {
		err := rdb.Ping(ctx).Err()
		if err == nil {
			return nil
		}
		if !p.hidup() {
			return fmt.Errorf("redis berhenti saat dinyalakan: %w", errors.Join(p.err, errors.New(strings.TrimSpace(ekorLog(r.Log, 1500)))))
		}
		if ctx.Err() != nil || time.Now().After(batas) {
			p.tungguMati(0)
			return fmt.Errorf("redis tidak menjawab: %w", err)
		}
		time.Sleep(100 * time.Millisecond)
	}
}

// sisihkanData memindahkan data Redis yang tidak bisa dibuka. Mengembalikan
// false bila memang belum ada data.
func (r *Redis) sisihkanData(sebab error) bool {
	aof := filepath.Join(r.Dir, "appendonlydir")
	if _, err := os.Stat(aof); err != nil {
		return false
	}
	tujuan := filepath.Join(r.Dir, "rusak-"+time.Now().Format("20060102-150405"))
	if err := os.Rename(aof, tujuan); err != nil {
		return false
	}
	r.Logger.Error("data Redis tidak bisa dibuka dan disisihkan", "folder", tujuan, "err", sebab)
	return true
}

// hentikanSisa mematikan Redis dari program Nalar sebelumnya yang masih
// memegang port dan berkas yang sama.
func (r *Redis) hentikanSisa(ctx context.Context) {
	rdb := r.klien()
	defer func() { _ = rdb.Close() }()
	if rdb.Ping(ctx).Err() != nil {
		return
	}
	_ = rdb.Shutdown(ctx).Err()
	for i := 0; i < 50 && rdb.Ping(ctx).Err() == nil; i++ {
		time.Sleep(100 * time.Millisecond)
	}
}

// awasi menghidupkan Redis lagi bila prosesnya berhenti, atau bila prosesnya
// masih ada tetapi tidak menjawab.
func (r *Redis) awasi(ctx context.Context, usai chan struct{}) {
	defer close(usai)
	rdb := r.klien()
	defer func() { _ = rdb.Close() }()
	tik := time.NewTicker(2 * time.Second)
	defer tik.Stop()
	gagal := 0
	for {
		r.mu.Lock()
		p := r.p
		r.mu.Unlock()
		select {
		case <-ctx.Done():
			return
		case <-p.selesai:
			r.Logger.Error("Redis berhenti, dihidupkan lagi", "err", p.err)
		case <-tik.C:
			if rdb.Ping(ctx).Err() == nil {
				gagal = 0
				continue
			}
			if gagal++; gagal < 5 || ctx.Err() != nil {
				continue
			}
			r.Logger.Error("Redis tidak menjawab, dihidupkan ulang")
			p.tungguMati(0)
		}
		gagal = 0
		r.hidupkanLagi(ctx)
	}
}

func (r *Redis) hidupkanLagi(ctx context.Context) {
	for jeda := 200 * time.Millisecond; ctx.Err() == nil; jeda = min(jeda*2, 5*time.Second) {
		err := r.nyalakan(ctx)
		if err == nil {
			r.mu.Lock()
			r.ulang++
			r.mu.Unlock()
			return
		}
		if ctx.Err() == nil {
			r.Logger.Error("Redis belum bisa dihidupkan", "err", err)
		}
		time.Sleep(jeda)
	}
}

// Berhenti mematikan Redis dengan rapi.
func (r *Redis) Berhenti() {
	r.mu.Lock()
	henti, usai := r.henti, r.usai
	r.mu.Unlock()
	if henti == nil {
		return
	}
	henti()
	<-usai
	ctx, batal := context.WithTimeout(context.Background(), 10*time.Second)
	defer batal()
	rdb := r.klien()
	if err := rdb.Shutdown(ctx).Err(); err != nil && !errors.Is(err, context.Canceled) {
		r.Logger.Warn("perintah berhenti Redis tidak dijawab", "err", err)
	}
	_ = rdb.Close()
	r.p.tungguMati(10 * time.Second)
}

// BunuhPaksa mematikan proses Redis seketika, untuk uji.
func (r *Redis) BunuhPaksa() {
	r.mu.Lock()
	p := r.p
	r.mu.Unlock()
	if p != nil && p.hidup() {
		_ = p.cmd.Process.Kill()
	}
}
