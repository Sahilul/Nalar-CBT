// Command ujiredis menguji apakah redis-windows layak dipakai varian PC.
// Banyak siswa simulasi menyimpan jawaban lewat exam.Store sementara Redis
// dimatikan paksa berulang kali. Setiap jawaban yang sudah dikonfirmasi harus
// masih ada di akhir.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"sync/atomic"
	"time"

	"github.com/redis/go-redis/v9"

	"nalar/internal/exam"
	"nalar/internal/pc"
)

type hasil struct {
	mu    sync.Mutex
	akhir map[string]map[string]int64 // attempt -> soal -> versi server terakhir
	lama  []time.Duration
	galat atomic.Int64
}

func main() {
	exe := flag.String("exe", "", "path redis-server")
	siswa := flag.Int("siswa", 300, "jumlah siswa simulasi")
	soal := flag.Int("soal", 40, "jumlah soal")
	lama := flag.Duration("lama", time.Minute, "lama uji")
	bunuh := flag.Duration("bunuh", 0, "selang mematikan Redis paksa (0 = tidak)")
	jeda := flag.Duration("jeda", 0, "jeda antar jawaban per siswa (0 = secepatnya)")
	pool := flag.Int("pool", 40, "jumlah koneksi Redis")
	fsync := flag.String("fsync", "always", "appendfsync")
	flag.Parse()

	if err := uji(*exe, *siswa, *soal, *lama, *bunuh, *jeda, *pool, *fsync); err != nil {
		fmt.Println("GAGAL:", err)
		os.Exit(1)
	}
}

func uji(exe string, siswa, soal int, lama, bunuh, jeda time.Duration, pool int, fsync string) error {
	dir, err := os.MkdirTemp("", "uji redis ")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(dir) }()
	log := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn}))
	r := &pc.Redis{
		Exe: exe, Dir: filepath.Join(dir, "redis"), Log: filepath.Join(dir, "log", "redis.log"),
		Port: 16399, Password: "ujicoba123", Fsync: fsync, Logger: log,
	}
	ctx := context.Background()
	if err := r.Mulai(ctx); err != nil {
		return err
	}
	rdb := redis.NewClient(&redis.Options{Addr: r.Alamat(), Password: r.Password, PoolSize: pool})
	defer func() { _ = rdb.Close() }()
	store := exam.NewStore(rdb)
	if err := store.EnsureGroup(ctx); err != nil {
		return err
	}

	h := &hasil{akhir: map[string]map[string]int64{}}
	batas := time.Now().Add(lama)
	var wg sync.WaitGroup
	for i := range siswa {
		wg.Add(1)
		go func() {
			defer wg.Done()
			h.siswa(ctx, store, fmt.Sprintf("siswa-%04d", i), soal, batas, jeda)
		}()
	}
	henti := make(chan struct{})
	mati := 0
	if bunuh > 0 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			t := time.NewTicker(bunuh)
			defer t.Stop()
			for {
				select {
				case <-henti:
					return
				case <-t.C:
					if time.Until(batas) > 3*time.Second {
						r.BunuhPaksa()
						mati++
					}
				}
			}
		}()
	}
	time.Sleep(time.Until(batas))
	close(henti)
	wg.Wait()

	// Matikan rapi lalu buka lagi: isi berkas AOF ikut diperiksa.
	r.Berhenti()
	mulai := time.Now()
	if err := r.Mulai(ctx); err != nil {
		return fmt.Errorf("buka ulang: %w", err)
	}
	buka := time.Since(mulai)
	defer r.Berhenti()

	// Koneksi lama masih menunjuk ke Redis yang sudah mati, dan go-redis di
	// Windows tidak memeriksanya sebelum dipakai.
	baru := redis.NewClient(&redis.Options{Addr: r.Alamat(), Password: r.Password})
	defer func() { _ = baru.Close() }()
	store = exam.NewStore(baru)
	hilang, total := 0, 0
	for att, m := range h.akhir {
		ada, err := store.ListCachedAnswers(ctx, att)
		if err != nil {
			return err
		}
		for q, v := range m {
			total++
			if ada[q].Version < v {
				hilang++
			}
		}
	}
	sort.Slice(h.lama, func(i, j int) bool { return h.lama[i] < h.lama[j] })
	n := len(h.lama)
	if n == 0 {
		return fmt.Errorf("tidak ada jawaban yang tersimpan")
	}
	fmt.Printf("fsync=%s siswa=%d koneksi=%d lama=%s: %d jawaban tersimpan (%.0f/detik), p50 %s, p95 %s, p99 %s, maks %s, galat sementara %d, dimatikan paksa %d, dihidupkan lagi %d, buka ulang %s\n",
		fsync, siswa, pool, lama, n, float64(n)/lama.Seconds(), bulat(h.lama[n/2]), bulat(h.lama[n*95/100]),
		bulat(h.lama[n*99/100]), bulat(h.lama[n-1]), h.galat.Load(), mati, r.Ulang(), bulat(buka))
	fmt.Printf("jawaban terakhir yang diperiksa %d, hilang %d\n", total, hilang)
	if hilang > 0 {
		return fmt.Errorf("%d jawaban yang sudah dikonfirmasi hilang", hilang)
	}
	if mati == 0 && r.Ulang() > 0 {
		return fmt.Errorf("redis berhenti sendiri %d kali", r.Ulang())
	}
	return nil
}

func bulat(d time.Duration) time.Duration { return d.Round(100 * time.Microsecond) }

func (h *hasil) siswa(ctx context.Context, store *exam.Store, att string, soal int, batas time.Time, jeda time.Duration) {
	akhir := map[string]int64{}
	var lama []time.Duration
	for seq := int64(1); time.Now().Before(batas); seq++ {
		q := fmt.Sprintf("soal-%02d", seq%int64(soal))
		e := exam.AutosaveEntry{
			AttemptID: att, QuestionID: q, Version: seq, At: time.Now(),
			Answer: json.RawMessage(fmt.Sprintf(`{"choice":"%c"}`, 'A'+seq%5)),
		}
		mulai := time.Now()
		c, batal := context.WithTimeout(ctx, 5*time.Second)
		v, err := store.SaveAnswer(c, e)
		batal()
		if err != nil {
			h.galat.Add(1)
			time.Sleep(200 * time.Millisecond)
			continue
		}
		lama = append(lama, time.Since(mulai))
		akhir[q] = v
		if jeda > 0 {
			time.Sleep(jeda)
		}
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	h.akhir[att] = akhir
	h.lama = append(h.lama, lama...)
}
