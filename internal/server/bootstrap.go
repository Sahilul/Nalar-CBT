package server

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"

	"nalar/internal/auth"
	"nalar/internal/config"
	"nalar/internal/db"
	"nalar/internal/db/gen"
)

// adminUsername adalah username akun admin bawaan.
const adminUsername = "admin"

// ensureAdmin dijalankan setelah migrasi saat server mulai. Bila
// ADMIN_RESET_PASSWORD diisi, password akun "admin" diganti (akun dibuat bila
// belum ada) dan diaktifkan. Dipakai saat admin lupa password: isi
// ADMIN_RESET_PASSWORD di tab Environment Dokploy, deploy, login, lalu
// kosongkan lagi. Mengembalikan ID akun admin bila password direset (sesi
// lamanya dicabut pemanggil), uuid.Nil bila tidak.
func ensureAdmin(ctx context.Context, pool *pgxpool.Pool, cfg config.Admin, log *slog.Logger) (uuid.UUID, error) {
	pw := cfg.ResetPassword
	if pw == "" {
		return uuid.Nil, nil
	}
	if len(pw) < 8 {
		return uuid.Nil, errors.New("ADMIN_RESET_PASSWORD: minimal 8 karakter")
	}
	q := gen.New(pool)
	id, created, err := setAdminPassword(ctx, q, pw)
	if err != nil {
		return uuid.Nil, err
	}
	// Akun admin sudah ada: halaman setup awal tidak perlu dibuka lagi.
	if err := q.MarkSetupDone(ctx); err != nil {
		return uuid.Nil, fmt.Errorf("tandai setup selesai: %w", err)
	}
	what := "Password akun admin direset"
	if created {
		what = "Akun admin dibuat"
	}
	printAdminBanner(what, "Kosongkan lagi ADMIN_RESET_PASSWORD di tab Environment supaya password tidak direset setiap deploy.")
	log.Warn("password admin direset lewat ADMIN_RESET_PASSWORD", "username", adminUsername)
	return id, nil
}

// ResetAdmin mengganti password akun admin (dibuat bila belum ada) dan mencabut
// login lamanya, tanpa mematikan server. Dipakai varian PC.
func ResetAdmin(ctx context.Context, cfg config.Config, password string) (username string, err error) {
	pool, err := db.NewPool(ctx, db.PoolConfig{URL: cfg.Postgres.URL, MaxConns: 2, MinConns: 0, ConnectTimeout: 5 * time.Second})
	if err != nil {
		return "", err
	}
	defer pool.Close()
	q := gen.New(pool)
	id, _, err := setAdminPassword(ctx, q, password)
	if err != nil {
		return "", err
	}
	if err := q.MarkSetupDone(ctx); err != nil {
		return "", fmt.Errorf("tandai setup selesai: %w", err)
	}
	rdb := redis.NewClient(&redis.Options{Addr: cfg.Redis.Addr, Password: cfg.Redis.Password, DB: cfg.Redis.DB})
	defer func() { _ = rdb.Close() }()
	if _, err := auth.NewSessionStore(rdb, time.Hour).DeleteUser(ctx, id.String(), ""); err != nil {
		return "", fmt.Errorf("cabut login lama: %w", err)
	}
	return adminUsername, nil
}

// setAdminPassword mengganti password akun admin, atau membuatnya bila belum
// ada. created bernilai true bila akun baru dibuat.
func setAdminPassword(ctx context.Context, q *gen.Queries, password string) (id uuid.UUID, created bool, err error) {
	hash, err := auth.HashPassword(password)
	if err != nil {
		return uuid.Nil, false, err
	}
	u, err := q.GetUserByUsername(ctx, adminUsername)
	switch {
	case err == nil:
		if err := q.UpdateUserPassword(ctx, gen.UpdateUserPasswordParams{ID: u.ID, PasswordHash: hash}); err != nil {
			return uuid.Nil, false, fmt.Errorf("ganti password admin: %w", err)
		}
		if !u.IsActive {
			if err := q.SetUserActive(ctx, gen.SetUserActiveParams{ID: u.ID, IsActive: true}); err != nil {
				return uuid.Nil, false, fmt.Errorf("aktifkan admin: %w", err)
			}
		}
		return u.ID, false, nil
	case errors.Is(err, pgx.ErrNoRows):
		role, err := q.GetRoleByCode(ctx, "admin")
		if err != nil {
			return uuid.Nil, false, fmt.Errorf("cari role admin: %w", err)
		}
		nu, err := q.CreateUser(ctx, gen.CreateUserParams{
			Username:     adminUsername,
			Name:         "Administrator",
			PasswordHash: hash,
			RoleID:       role.ID,
			IsActive:     true,
		})
		if err != nil {
			return uuid.Nil, false, fmt.Errorf("buat admin: %w", err)
		}
		return nu.ID, true, nil
	default:
		return uuid.Nil, false, fmt.Errorf("cari akun admin: %w", err)
	}
}

// printAdminBanner menulis pemberitahuan reset dalam teks biasa (bukan JSON)
// agar mudah dibaca di log. Password tidak ikut ditulis.
func printAdminBanner(title, note string) {
	line := strings.Repeat("=", 60)
	fmt.Printf("\n%s\n%s\n  Login di /dapur dengan username %q dan password dari ADMIN_RESET_PASSWORD.\n%s\n%s\n\n", line, title, adminUsername, note, line)
}
