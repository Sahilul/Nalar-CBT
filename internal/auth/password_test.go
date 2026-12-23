package auth

import (
	"strings"
	"testing"
	"time"
)

func TestHashAndVerify(t *testing.T) {
	hash, err := HashPassword("rahasia123")
	if err != nil {
		t.Fatalf("HashPassword error = %v", err)
	}
	if !strings.HasPrefix(hash, "$argon2id$v=19$") {
		t.Fatalf("hash tidak berformat PHC argon2id: %q", hash)
	}

	ok, err := VerifyPassword("rahasia123", hash)
	if err != nil {
		t.Fatalf("VerifyPassword error = %v", err)
	}
	if !ok {
		t.Fatal("password benar ditolak")
	}

	ok, err = VerifyPassword("salah", hash)
	if err != nil {
		t.Fatalf("VerifyPassword(salah) error = %v", err)
	}
	if ok {
		t.Fatal("password salah diterima")
	}
}

func TestHashIsSalted(t *testing.T) {
	a, err := HashPassword("sama")
	if err != nil {
		t.Fatalf("HashPassword error = %v", err)
	}
	b, err := HashPassword("sama")
	if err != nil {
		t.Fatalf("HashPassword error = %v", err)
	}
	if a == b {
		t.Fatal("dua hash password sama identik; salt tidak acak")
	}
}

func TestVerifyInvalidHash(t *testing.T) {
	for _, in := range []string{"", "bukan-hash", "$argon2i$v=19$m=1,t=1,p=1$aa$bb", "$argon2id$v=99$m=1,t=1,p=1$aa$bb"} {
		if _, err := VerifyPassword("x", in); err == nil {
			t.Errorf("VerifyPassword(%q) seharusnya error", in)
		}
	}
}

// Login di luar slot harus menunggu, bukan ikut memakai memori.
func TestVerifyPasswordMenungguSlot(t *testing.T) {
	hash, err := HashPassword("rahasia")
	if err != nil {
		t.Fatal(err)
	}
	for range cap(hashSlots) {
		hashSlots <- struct{}{}
	}
	done := make(chan bool, 1)
	go func() {
		ok, err := VerifyPassword("rahasia", hash)
		done <- ok && err == nil
	}()
	select {
	case <-done:
		t.Fatal("verifikasi berjalan padahal semua slot terpakai")
	case <-time.After(200 * time.Millisecond):
	}
	for range cap(hashSlots) {
		<-hashSlots
	}
	select {
	case ok := <-done:
		if !ok {
			t.Fatal("password benar ditolak setelah menunggu")
		}
	case <-time.After(10 * time.Second):
		t.Fatal("verifikasi tidak berjalan setelah slot kosong")
	}
}
