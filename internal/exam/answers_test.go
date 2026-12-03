package exam

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"

	"nalar/internal/testutil"
)

// newTestRedis memakai DB 12 sendiri agar tidak bentrok dengan test paket lain.
func newTestRedis(t *testing.T) *redis.Client {
	t.Helper()
	testutil.SkipIfNoIntegration(t)
	rdb := redis.NewClient(&redis.Options{Addr: testutil.RedisAddr(), DB: 12})
	t.Cleanup(func() { _ = rdb.Close() })
	if err := rdb.FlushDB(context.Background()).Err(); err != nil {
		t.Fatalf("flush redis: %v", err)
	}
	return rdb
}

func TestIntegrationResetClientSeq(t *testing.T) {
	ctx := context.Background()
	s := NewStore(newTestRedis(t))
	entry := func(seq int64) AutosaveEntry {
		return AutosaveEntry{AttemptID: "a1", QuestionID: "q1", Answer: json.RawMessage(`{"choice":"A"}`), Version: seq, At: time.Now()}
	}
	// Perangkat A (jam lebih cepat) menyimpan dengan nomor urut besar.
	v1, err := s.SaveAnswer(ctx, entry(2_000_000))
	if err != nil {
		t.Fatalf("simpan A: %v", err)
	}
	// Perangkat B (jam lebih lambat) ditolak sebagai basi.
	if _, err := s.SaveAnswer(ctx, entry(1_000_000)); !errors.Is(err, ErrStaleAnswer) {
		t.Fatalf("simpan B sebelum reset: err = %v, mau ErrStaleAnswer", err)
	}
	// Setelah /mulai di perangkat B, nomor urut lama dihapus.
	if err := s.ResetClientSeq(ctx, "a1"); err != nil {
		t.Fatalf("reset: %v", err)
	}
	v2, err := s.SaveAnswer(ctx, entry(1_000_000))
	if err != nil {
		t.Fatalf("simpan B setelah reset: %v", err)
	}
	if v2 <= v1 {
		t.Fatalf("versi server harus tetap naik: %d -> %d", v1, v2)
	}
	if _, err := s.SaveAnswer(ctx, entry(999_999)); !errors.Is(err, ErrStaleAnswer) {
		t.Fatalf("urutan dalam satu perangkat tetap diperiksa: err = %v", err)
	}
}

func TestIntegrationLoginGateExpiry(t *testing.T) {
	ctx := context.Background()
	rdb := newTestRedis(t)
	// Sisa versi lama: hitungan penuh tanpa masa berlaku.
	if err := rdb.Set(ctx, loginGateKey, 1000, 0).Err(); err != nil {
		t.Fatal(err)
	}
	g := NewLoginGate(rdb, 5, 100*time.Millisecond)
	start := time.Now()
	if err := g.Wait(ctx); err != nil {
		t.Fatalf("Wait: %v", err)
	}
	if time.Since(start) > 2*time.Second {
		t.Fatalf("Wait terlalu lama: %v", time.Since(start))
	}
	if ttl := rdb.PTTL(ctx, loginGateKey).Val(); ttl <= 0 {
		t.Fatalf("kunci gate harus punya masa berlaku, PTTL = %v", ttl)
	}

	// Kuota penuh terus: Wait berhenti setelah batas tunggu.
	g = NewLoginGate(rdb, 0, time.Minute)
	g.maxWait = 200 * time.Millisecond
	if err := g.Wait(ctx); !errors.Is(err, ErrGateBusy) {
		t.Fatalf("Wait saat penuh: err = %v, mau ErrGateBusy", err)
	}
}
