package service

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"

	"nalar/internal/auth"
)

// Profil: password diganti tanpa password lama, tidak berubah bila
// dikosongkan, dan minimal 8 karakter.
func TestUpdateProfilePassword(t *testing.T) {
	pool := migratedPool(t)
	ctx := context.Background()
	svc := NewUserService(pool)
	hash, err := auth.HashPassword("awal-12345")
	if err != nil {
		t.Fatal(err)
	}
	var id uuid.UUID
	if err := pool.QueryRow(ctx, `INSERT INTO users (username, name, password_hash, role_id) VALUES ('uji_profil', 'Guru', $1, (SELECT id FROM roles WHERE code = 'guru')) RETURNING id`, hash).Scan(&id); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		pass, valid string
		err         error
	}{
		{"", "awal-12345", nil},
		{"pendek", "awal-12345", ErrValidation},
		{"baru-12345", "baru-12345", nil},
	} {
		if err := svc.UpdateProfile(ctx, id, ProfileInput{Name: "Guru", NewPassword: tc.pass}); !errors.Is(err, tc.err) {
			t.Fatalf("password %q: err = %v, mau %v", tc.pass, err, tc.err)
		}
		var got string
		if err := pool.QueryRow(ctx, `SELECT password_hash FROM users WHERE id = $1`, id).Scan(&got); err != nil {
			t.Fatal(err)
		}
		if ok, err := auth.VerifyPassword(tc.valid, got); err != nil || !ok {
			t.Fatalf("setelah %q, password %q tidak berlaku (%v)", tc.pass, tc.valid, err)
		}
	}
}
