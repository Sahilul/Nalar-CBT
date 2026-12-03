package server

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"nalar/internal/auth"
	"nalar/internal/config"
	"nalar/internal/db/gen"
)

// adminUsername adalah username akun admin bawaan.
const adminUsername = "admin"

// ensureAdmin dijalankan setelah migrasi saat server mulai. Bila
// ADMIN_RESET_PASSWORD diisi, password akun "admin" diganti (akun dibuat bila
// belum ada) dan diaktifkan. Dipakai saat admin lupa password: isi
// ADMIN_RESET_PASSWORD di tab Environment Dokploy, deploy, login, lalu
// kosongkan lagi.
func ensureAdmin(ctx context.Context, pool *pgxpool.Pool, cfg config.Admin, log *slog.Logger) error {
	pw := cfg.ResetPassword
	if pw == "" {
		return nil
	}
	if len(pw) < 8 {
		return errors.New("ADMIN_RESET_PASSWORD: minimal 8 karakter")
	}
	created, err := setAdminPassword(ctx, gen.New(pool), pw)
	if err != nil {
		return err
	}
	what := "Password akun admin direset"
	if created {
		what = "Akun admin dibuat"
	}
	printAdminBanner(what, "Kosongkan lagi ADMIN_RESET_PASSWORD di tab Environment supaya password tidak direset setiap deploy.")
	log.Warn("password admin direset lewat ADMIN_RESET_PASSWORD", "username", adminUsername)
	return nil
}

// setAdminPassword mengganti password akun admin, atau membuatnya bila belum
// ada. created bernilai true bila akun baru dibuat.
func setAdminPassword(ctx context.Context, q *gen.Queries, password string) (created bool, err error) {
	hash, err := auth.HashPassword(password)
	if err != nil {
		return false, err
	}
	u, err := q.GetUserByUsername(ctx, adminUsername)
	switch {
	case err == nil:
		if err := q.UpdateUserPassword(ctx, gen.UpdateUserPasswordParams{ID: u.ID, PasswordHash: hash}); err != nil {
			return false, fmt.Errorf("ganti password admin: %w", err)
		}
		if !u.IsActive {
			if err := q.SetUserActive(ctx, gen.SetUserActiveParams{ID: u.ID, IsActive: true}); err != nil {
				return false, fmt.Errorf("aktifkan admin: %w", err)
			}
		}
		return false, nil
	case errors.Is(err, pgx.ErrNoRows):
		role, err := q.GetRoleByCode(ctx, "admin")
		if err != nil {
			return false, fmt.Errorf("cari role admin: %w", err)
		}
		if _, err := q.CreateUser(ctx, gen.CreateUserParams{
			Username:     adminUsername,
			Name:         "Administrator",
			PasswordHash: hash,
			RoleID:       role.ID,
			IsActive:     true,
		}); err != nil {
			return false, fmt.Errorf("buat admin: %w", err)
		}
		return true, nil
	default:
		return false, fmt.Errorf("cari akun admin: %w", err)
	}
}

// printAdminBanner menulis pemberitahuan reset dalam teks biasa (bukan JSON)
// agar mudah dibaca di log. Password tidak ikut ditulis.
func printAdminBanner(title, note string) {
	line := strings.Repeat("=", 60)
	fmt.Printf("\n%s\n%s\n  Login di /dapur dengan username %q dan password dari ADMIN_RESET_PASSWORD.\n%s\n%s\n\n", line, title, adminUsername, note, line)
}
