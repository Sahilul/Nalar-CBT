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

// go-redis mengulang skrip bila koneksi putus setelah skrip dijalankan. Entri
// yang sama persis harus dianggap tersimpan dan tidak ditulis dua kali.
func TestIntegrationSaveAnswerDiulang(t *testing.T) {
	ctx := context.Background()
	rdb := newTestRedis(t)
	s := NewStore(rdb)
	e := AutosaveEntry{AttemptID: "a2", QuestionID: "q1", Answer: json.RawMessage(`{"choice":"A"}`), Version: 1000, At: time.Now()}
	v1, err := s.SaveAnswer(ctx, e)
	if err != nil {
		t.Fatalf("simpan: %v", err)
	}
	v2, err := s.SaveAnswer(ctx, e)
	if err != nil || v2 != v1 {
		t.Fatalf("kiriman ulang: versi %d, err %v, mau versi %d", v2, err, v1)
	}
	if n := rdb.XLen(ctx, StreamKey).Val(); n != 1 {
		t.Fatalf("stream berisi %d entri, mau 1", n)
	}
	e.Answer = json.RawMessage(`{"choice":"B"}`)
	if _, err := s.SaveAnswer(ctx, e); !errors.Is(err, ErrStaleAnswer) {
		t.Fatalf("jawaban lain dengan nomor urut sama: err = %v, mau ErrStaleAnswer", err)
	}
}
