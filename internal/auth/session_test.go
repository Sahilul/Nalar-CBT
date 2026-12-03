package auth

import (
	"context"
	"errors"
	"testing"
	"time"

	"nalar/internal/testutil"
)

// L1: semua sesi satu pengguna bisa dicabut sekaligus, kecuali sesi yang
// sedang dipakai.
func TestSessionStoreDeleteUser(t *testing.T) {
	rdb := testutil.NewRedis(t)
	ctx := context.Background()
	store := NewSessionStore(rdb, time.Hour)

	mk := func(uid string) string {
		t.Helper()
		id, err := store.Create(ctx, Session{UserID: uid, Username: uid, RoleCode: "guru"})
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	a1, a2, a3 := mk("user-a"), mk("user-a"), mk("user-a")
	b1 := mk("user-b")

	// Logout biasa ikut mengeluarkan sesi dari set pengguna.
	if err := store.Delete(ctx, a3); err != nil {
		t.Fatal(err)
	}
	n, err := store.DeleteUser(ctx, "user-a", a2)
	if err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("sesi dicabut = %d, mau 1 (a3 sudah logout, a2 dipertahankan)", n)
	}
	if _, err := store.Get(ctx, a1); !errors.Is(err, ErrSessionNotFound) {
		t.Errorf("sesi a1 masih ada: %v", err)
	}
	if _, err := store.Get(ctx, a2); err != nil {
		t.Errorf("sesi yang dipertahankan ikut hilang: %v", err)
	}
	if _, err := store.Get(ctx, b1); err != nil {
		t.Errorf("sesi pengguna lain ikut hilang: %v", err)
	}
	if n, _ := store.DeleteUser(ctx, "user-a", ""); n != 1 {
		t.Errorf("cabut semua: %d, mau 1", n)
	}
	if _, err := store.Get(ctx, a2); !errors.Is(err, ErrSessionNotFound) {
		t.Errorf("sesi a2 masih ada setelah cabut semua: %v", err)
	}
}
