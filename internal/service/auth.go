// Package service berisi logika bisnis aplikasi.
package service

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"nalar/internal/auth"
	"nalar/internal/db/gen"
)

// ErrInvalidCredentials menandakan username/password salah.
var ErrInvalidCredentials = errors.New("username atau password salah")

// ErrUserInactive menandakan akun dinonaktifkan.
var ErrUserInactive = errors.New("akun dinonaktifkan")

// ErrTooManyAttempts menandakan percobaan login melebihi batas.
var ErrTooManyAttempts = errors.New("terlalu banyak percobaan login, coba lagi nanti")

// AuthService menangani login, logout, dan pemuatan izin.
type AuthService struct {
	q       *gen.Queries
	pool    *pgxpool.Pool
	sess    *auth.SessionStore
	limiter *auth.LoginLimiter
}

// NewAuthService membuat AuthService.
func NewAuthService(pool *pgxpool.Pool, sess *auth.SessionStore, limiter *auth.LoginLimiter) *AuthService {
	return &AuthService{q: gen.New(pool), pool: pool, sess: sess, limiter: limiter}
}

// SessionStore mengembalikan store sesi.
func (s *AuthService) SessionStore() *auth.SessionStore { return s.sess }

// Login memverifikasi kredensial dan membuat sesi.
func (s *AuthService) Login(ctx context.Context, username, password, ip string) (string, auth.Session, error) {
	key := username + "|" + ip

	allowed, err := s.limiter.Allowed(ctx, key)
	if err != nil {
		return "", auth.Session{}, err
	}
	if !allowed {
		return "", auth.Session{}, ErrTooManyAttempts
	}

	user, err := s.q.GetUserByUsername(ctx, username)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			if _, ferr := s.limiter.Fail(ctx, key); ferr != nil {
				return "", auth.Session{}, ferr
			}
			return "", auth.Session{}, ErrInvalidCredentials
		}
		return "", auth.Session{}, fmt.Errorf("cari pengguna: %w", err)
	}

	ok, err := auth.VerifyPassword(password, user.PasswordHash)
	if err != nil || !ok {
		if _, ferr := s.limiter.Fail(ctx, key); ferr != nil {
			return "", auth.Session{}, ferr
		}
		return "", auth.Session{}, ErrInvalidCredentials
	}

	if !user.IsActive {
		return "", auth.Session{}, ErrUserInactive
	}

	if err := s.limiter.Reset(ctx, key); err != nil {
		return "", auth.Session{}, err
	}

	sess := auth.Session{
		UserID:   user.ID.String(),
		Username: user.Username,
		Name:     user.Name,
		RoleCode: user.RoleCode,
		RoleName: user.RoleName,
	}
	id, err := s.sess.Create(ctx, sess)
	if err != nil {
		return "", auth.Session{}, err
	}

	if err := s.q.TouchUserLogin(ctx, user.ID); err != nil {
		return "", auth.Session{}, fmt.Errorf("catat login: %w", err)
	}

	stored, err := s.sess.Get(ctx, id)
	if err != nil {
		return "", auth.Session{}, err
	}
	return id, stored, nil
}

// Logout menghapus sesi.
func (s *AuthService) Logout(ctx context.Context, sessionID string) error {
	return s.sess.Delete(ctx, sessionID)
}

// Permissions memuat daftar izin untuk role tertentu.
func (s *AuthService) Permissions(ctx context.Context, roleCode string) (map[string]bool, error) {
	role, err := s.q.GetRoleByCode(ctx, roleCode)
	if err != nil {
		return nil, fmt.Errorf("cari role: %w", err)
	}
	codes, err := s.q.ListPermissionsByRole(ctx, role.ID)
	if err != nil {
		return nil, fmt.Errorf("muat izin: %w", err)
	}
	perms := make(map[string]bool, len(codes))
	for _, c := range codes {
		perms[c] = true
	}
	return perms, nil
}

// SessionTTL mengembalikan masa berlaku sesi.
func (s *AuthService) SessionTTL() time.Duration { return s.sess.TTL() }
