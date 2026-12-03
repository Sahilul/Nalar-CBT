// Package authmw berisi middleware autentikasi, CSRF, dan otorisasi.
package authmw

import (
	"context"
	"errors"
	"nalar/internal/paths"
	"strings"

	"github.com/gofiber/fiber/v2"

	"nalar/internal/auth"
)

// LoginPath adalah alamat halaman login admin, sama dengan alamat dasar area
// admin (paths.Admin): belum login melihat form login, sudah login melihat
// Dashboard.
const LoginPath = paths.Admin

// CookieName adalah nama cookie sesi.
const CookieName = "nalar_session"

// CSRFHeader adalah header yang membawa token CSRF.
const CSRFHeader = "X-CSRF-Token"

// CSRF form field name.
const CSRFFormField = "_csrf"

type ctxKey int

const (
	ctxSession ctxKey = iota
	ctxPerms
)

// SessionFrom mengambil sesi dari context.
func SessionFrom(c *fiber.Ctx) (auth.Session, bool) {
	v, ok := c.Locals(string(rune(ctxSession))).(auth.Session)
	return v, ok
}

// WithSession menyimpan sesi ke context request.
func WithSession(c *fiber.Ctx, s auth.Session) {
	c.Locals(string(rune(ctxSession)), s)
}

// PermsFrom mengambil daftar izin dari context.
func PermsFrom(c *fiber.Ctx) map[string]bool {
	v, _ := c.Locals(string(rune(ctxPerms))).(map[string]bool)
	return v
}

// WithPerms menyimpan daftar izin ke context request.
func WithPerms(c *fiber.Ctx, perms map[string]bool) {
	c.Locals(string(rune(ctxPerms)), perms)
}

// Can melaporkan apakah sesi saat ini punya izin tertentu.
func Can(c *fiber.Ctx, perm string) bool {
	return PermsFrom(c)[perm]
}

// SessionCheck memeriksa apakah pemilik sesi masih boleh memakai sesinya
// (akun masih ada, aktif, dan role-nya sama). false berarti sesi dicabut.
type SessionCheck func(ctx context.Context, sess auth.Session) (bool, error)

// RequireAuth memastikan request punya sesi valid; jika tidak, redirect ke
// LoginPath. check (boleh nil) menolak sesi milik akun yang sudah nonaktif,
// dihapus, atau berganti role; sesi itu langsung dihapus.
func RequireAuth(store *auth.SessionStore, check SessionCheck) fiber.Handler {
	return func(c *fiber.Ctx) error {
		id := c.Cookies(CookieName)
		sess, err := store.Get(c.UserContext(), id)
		if err != nil {
			if errors.Is(err, auth.ErrSessionNotFound) {
				return redirectLogin(c)
			}
			return err
		}
		if check != nil {
			ok, err := check(c.UserContext(), sess)
			if err != nil {
				return err
			}
			if !ok {
				_ = store.Delete(c.UserContext(), id)
				return redirectLogin(c)
			}
		}
		WithSession(c, sess)
		_ = store.Touch(c.UserContext(), id, sess.UserID)
		return c.Next()
	}
}

// RequirePerm menolak request tanpa izin tertentu.
func RequirePerm(perm string) fiber.Handler {
	return func(c *fiber.Ctx) error {
		if !Can(c, perm) {
			return fiber.NewError(fiber.StatusForbidden, "kamu tidak diizinkan mengakses menu ini")
		}
		return c.Next()
	}
}

// RequirePermAPI seperti RequirePerm tetapi selalu mengembalikan JSON 403.
func RequirePermAPI(perm string) fiber.Handler {
	return func(c *fiber.Ctx) error {
		if !Can(c, perm) {
			return c.Status(fiber.StatusForbidden).JSON(fiber.Map{
				"error": "kamu tidak diizinkan mengakses menu ini",
			})
		}
		return c.Next()
	}
}

// CSRF memvalidasi token CSRF untuk method yang mengubah data.
func CSRF() fiber.Handler {
	return func(c *fiber.Ctx) error {
		switch c.Method() {
		case fiber.MethodGet, fiber.MethodHead, fiber.MethodOptions:
			return c.Next()
		}

		if !sameOriginRequest(c) {
			return fiber.NewError(fiber.StatusForbidden, "permintaan lintas situs ditolak")
		}
		sess, ok := SessionFrom(c)
		if !ok {
			return fiber.NewError(fiber.StatusForbidden, "sesi tidak ditemukan")
		}

		token := c.Get(CSRFHeader)
		if token == "" {
			token = c.FormValue(CSRFFormField)
		}
		if token == "" || token != sess.CSRFToken {
			return fiber.NewError(fiber.StatusForbidden, "token CSRF tidak valid")
		}
		return c.Next()
	}
}

// sameOriginRequest menolak permintaan yang jelas berasal dari situs lain
// berdasarkan Sec-Fetch-Site atau Origin. Klien tanpa kedua header (curl,
// browser lama) tetap diperiksa lewat token CSRF.
func sameOriginRequest(c *fiber.Ctx) bool {
	switch c.Get("Sec-Fetch-Site") {
	case "cross-site", "same-site":
		return false
	}
	origin := c.Get(fiber.HeaderOrigin)
	if origin == "" || origin == "null" {
		return origin == ""
	}
	// Bandingkan host saja: di balik proxy TLS skema internal bisa http.
	host := origin
	if i := strings.Index(host, "://"); i >= 0 {
		host = host[i+3:]
	}
	return strings.EqualFold(host, c.Hostname())
}

func redirectLogin(c *fiber.Ctx) error {
	if strings.HasPrefix(c.Path(), "/api/") || c.Get("Accept") == "application/json" {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "belum login"})
	}
	return c.Redirect(LoginPath, fiber.StatusFound)
}

// ContextWithSession mengembalikan context dengan sesi (untuk service layer).
func ContextWithSession(ctx context.Context, s auth.Session) context.Context {
	return context.WithValue(ctx, ctxSession, s)
}
