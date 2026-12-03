// Package service berisi logika bisnis aplikasi.
package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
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

// AdminRole adalah kode role admin. Role ini selalu memegang semua izin dan
// hanya admin yang boleh memberikannya.
const AdminRole = "admin"

// sessionCheckTTL adalah lama hasil cek status akun disimpan di memori.
// Pencabutan lewat UI langsung menghapus sesi; cek ini menangkap sisanya
// (mis. perubahan langsung di database atau restore backup).
const sessionCheckTTL = 15 * time.Second

// AuthService menangani login, logout, dan pemuatan izin.
type AuthService struct {
	q    *gen.Queries
	pool *pgxpool.Pool
	sess *auth.SessionStore
	// acct membatasi salah password per (username, IP) dengan jendela
	// pendek: hanya menunda, tidak mengunci akun lama.
	acct *auth.LoginLimiter
	// ip membatasi total salah password dari satu IP (semua username).
	ip *auth.LoginLimiter

	checkMu sync.Mutex
	checked map[string]sessionCheck
}

// sessionCheck adalah status akun yang disimpan sebentar (key: user ID).
type sessionCheck struct {
	active bool // akun ada dan aktif
	role   string
	exp    time.Time
}

// NewAuthService membuat AuthService. ipLimiter boleh nil.
func NewAuthService(pool *pgxpool.Pool, sess *auth.SessionStore, acctLimiter, ipLimiter *auth.LoginLimiter) *AuthService {
	return &AuthService{q: gen.New(pool), pool: pool, sess: sess, acct: acctLimiter, ip: ipLimiter, checked: map[string]sessionCheck{}}
}

// LoginLimitKeys mengembalikan key limiter per akun (username huruf kecil
// + IP; username di database tidak membedakan huruf besar/kecil) dan per IP.
func LoginLimitKeys(username, ip string) (acct, perIP string) {
	return strings.ToLower(strings.TrimSpace(username)) + "|" + ip, ip
}

// SessionStore mengembalikan store sesi.
func (s *AuthService) SessionStore() *auth.SessionStore { return s.sess }

// Login memverifikasi kredensial dan membuat sesi.
func (s *AuthService) Login(ctx context.Context, username, password, ip string) (string, auth.Session, error) {
	key, ipKey := LoginLimitKeys(username, ip)

	allowed, err := s.acct.Allowed(ctx, key)
	if err != nil {
		return "", auth.Session{}, err
	}
	if allowed && s.ip != nil {
		if allowed, err = s.ip.Allowed(ctx, ipKey); err != nil {
			return "", auth.Session{}, err
		}
	}
	if !allowed {
		return "", auth.Session{}, ErrTooManyAttempts
	}

	user, err := s.q.GetUserByUsername(ctx, username)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			if ferr := s.loginFailed(ctx, key, ipKey); ferr != nil {
				return "", auth.Session{}, ferr
			}
			return "", auth.Session{}, ErrInvalidCredentials
		}
		return "", auth.Session{}, fmt.Errorf("cari pengguna: %w", err)
	}

	ok, err := auth.VerifyPassword(password, user.PasswordHash)
	if err != nil || !ok {
		if ferr := s.loginFailed(ctx, key, ipKey); ferr != nil {
			return "", auth.Session{}, ferr
		}
		return "", auth.Session{}, ErrInvalidCredentials
	}

	if !user.IsActive {
		return "", auth.Session{}, ErrUserInactive
	}

	if err := s.acct.Reset(ctx, key); err != nil {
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

// loginFailed mencatat satu password salah di kedua limiter.
func (s *AuthService) loginFailed(ctx context.Context, key, ipKey string) error {
	if _, err := s.acct.Fail(ctx, key); err != nil {
		return err
	}
	if s.ip != nil {
		if _, err := s.ip.Fail(ctx, ipKey); err != nil {
			return err
		}
	}
	return nil
}

// Logout menghapus sesi.
func (s *AuthService) Logout(ctx context.Context, sessionID string) error {
	return s.sess.Delete(ctx, sessionID)
}

// RevokeUser menghapus semua sesi seorang pengguna kecuali keep (sesi yang
// sedang dipakai, boleh kosong).
func (s *AuthService) RevokeUser(ctx context.Context, userID uuid.UUID, keep string) error {
	s.checkMu.Lock()
	delete(s.checked, userID.String())
	s.checkMu.Unlock()
	_, err := s.sess.DeleteUser(ctx, userID.String(), keep)
	return err
}

// CheckSession melaporkan apakah pemilik sesi masih ada, aktif, dan role-nya
// sama dengan saat login. Hasilnya disimpan sebentar di memori.
func (s *AuthService) CheckSession(ctx context.Context, sess auth.Session) (bool, error) {
	now := time.Now()
	s.checkMu.Lock()
	v, hit := s.checked[sess.UserID]
	s.checkMu.Unlock()
	if !hit || !now.Before(v.exp) {
		v = sessionCheck{exp: now.Add(sessionCheckTTL)}
		if id, err := uuid.Parse(sess.UserID); err == nil {
			u, err := s.q.GetUserByID(ctx, id)
			switch {
			case err == nil:
				v.active, v.role = u.IsActive, u.RoleCode
			case !errors.Is(err, pgx.ErrNoRows):
				return false, fmt.Errorf("cek akun sesi: %w", err)
			}
		}
		s.checkMu.Lock()
		if len(s.checked) > 10000 {
			s.checked = map[string]sessionCheck{}
		}
		s.checked[sess.UserID] = v
		s.checkMu.Unlock()
	}
	return v.active && v.role == sess.RoleCode, nil
}

// Permissions memuat daftar izin untuk role tertentu. Role admin selalu
// memegang semua izin, apa pun isi tabel role_permissions.
func (s *AuthService) Permissions(ctx context.Context, roleCode string) (map[string]bool, error) {
	if roleCode == AdminRole {
		all, err := s.q.ListPermissions(ctx)
		if err != nil {
			return nil, fmt.Errorf("muat izin: %w", err)
		}
		perms := make(map[string]bool, len(all))
		for _, p := range all {
			perms[p.Code] = true
		}
		return perms, nil
	}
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
