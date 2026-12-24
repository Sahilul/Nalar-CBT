package exam

import (
	"context"
	"fmt"
	"testing"
	"time"
)

func TestIntegrationTurnQueue(t *testing.T) {
	ctx := context.Background()
	rdb := newTestRedis(t)
	busy := false
	q := NewTurnQueue(rdb, "login", 20, 3, func() bool { return busy })
	enter := func(no string) int64 { t.Helper(); return q.Enter(ctx, no).Ahead }

	// Saat sepi, sebanyak burst langsung masuk; sisanya bernomor urut.
	busy = true // tahan laju supaya hitungannya pasti
	for i, want := range []int64{0, 0, 0, 1, 2, 3} {
		if got := enter(fmt.Sprintf("S%d", i)); got != want {
			t.Fatalf("siswa ke-%d: ahead = %d, mau %d", i, got, want)
		}
	}
	// Mengirim ulang login (halaman dimuat ulang) tidak memindahkan posisi.
	if got := enter("S4"); got != 2 {
		t.Fatalf("nomor lama: ahead = %d, mau 2", got)
	}
	// Selama ditahan, antrean tidak maju walau waktu lewat.
	time.Sleep(120 * time.Millisecond)
	if turn := q.Position(ctx, "S5"); turn.Ahead != 3 || turn.Wait != 150*time.Millisecond {
		t.Fatalf("saat ditahan: %+v, mau ahead 3 dan 150 ms", turn)
	}
	// Melihat posisi tidak mengambil nomor baru.
	if got := q.Position(ctx, "TAMU").Ahead; got != 0 {
		t.Fatalf("tanpa nomor: ahead = %d, mau 0", got)
	}
	if rdb.Exists(ctx, q.ticketKey("TAMU")).Val() != 0 {
		t.Fatal("Position membuat nomor antrean")
	}

	// Dilepas: maju menurut waktu. S3 dan S4 pergi, S5 tetap mendapat giliran.
	busy = false
	time.Sleep(250 * time.Millisecond)
	if got := q.Position(ctx, "S5").Ahead; got != 0 {
		t.Fatalf("setelah 250 ms: ahead = %d, mau 0", got)
	}
	// Password salah: nomor masih berlaku sampai login berhasil.
	if got := enter("S5"); got != 0 {
		t.Fatalf("coba lagi: ahead = %d, mau 0", got)
	}
	if err := q.Leave(ctx, "S5"); err != nil || rdb.Exists(ctx, q.ticketKey("S5")).Val() != 0 {
		t.Fatalf("nomor harus hilang setelah login berhasil (%v)", err)
	}
	for _, k := range []string{q.queueKey(), q.ticketKey("S4")} {
		if ttl := rdb.PTTL(ctx, k).Val(); ttl <= 0 {
			t.Fatalf("%s tanpa masa berlaku", k)
		}
	}
}

// Nomor dari antrean yang sudah hilang tidak boleh menahan peserta.
func TestIntegrationTurnQueueLostState(t *testing.T) {
	ctx := context.Background()
	rdb := newTestRedis(t)
	q := NewTurnQueue(rdb, "login", 1, 1, nil)
	if err := rdb.Set(ctx, q.ticketKey("LAMA"), 900, time.Minute).Err(); err != nil {
		t.Fatal(err)
	}
	if got := q.Enter(ctx, "LAMA"); got.Ahead != 0 {
		t.Fatalf("nomor lama: %+v, mau langsung masuk", got)
	}
}

// Redis mati: login tetap dilayani.
func TestIntegrationTurnQueueRedisDown(t *testing.T) {
	rdb := newTestRedis(t)
	q := NewTurnQueue(rdb, "login", 1, 0, nil)
	_ = rdb.Close()
	if got := q.Enter(context.Background(), "A"); got.Ahead != 0 {
		t.Fatalf("tanpa Redis: %+v, mau langsung masuk", got)
	}
}
