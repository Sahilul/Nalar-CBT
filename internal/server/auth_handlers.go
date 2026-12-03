package server

import (
	"errors"
	"nalar/internal/paths"
	"strings"

	"github.com/gofiber/fiber/v2"

	"nalar/internal/auth"
	"nalar/internal/http/authmw"
	"nalar/internal/service"
	"nalar/internal/web"
)

// loginCSRFCookie menyimpan token CSRF untuk form login (belum ada sesi).
const loginCSRFCookie = "nalar_login_csrf"

func (a *App) registerAuthRoutes(f *fiber.App) {
	f.Get(authmw.LoginPath, a.handleLoginForm)
	f.Post(authmw.LoginPath, a.handleLoginSubmit)
	f.Post("/logout", a.handleLogout)
	// GET /logout tidak mengeluarkan siapa pun (bisa dipicu <img> dari situs
	// lain); keluar hanya lewat tombol Keluar (POST dengan token CSRF).
	f.Get("/logout", func(c *fiber.Ctx) error {
		return c.Redirect(authmw.LoginPath, fiber.StatusFound)
	})
}

func (a *App) handleLoginForm(c *fiber.Ctx) error {
	if a.needsSetup(c.UserContext()) {
		return c.Redirect(setupPath, fiber.StatusFound)
	}
	// Sudah login: alamat yang sama menampilkan Dashboard (rute "/" di grup
	// admin, dijalankan lewat c.Next bersama middleware grupnya).
	if id := c.Cookies(authmw.CookieName); id != "" {
		if _, err := a.auth.SessionStore().Get(c.UserContext(), id); err == nil {
			return c.Next()
		}
	}
	csrf, err := loginCSRF(c)
	if err != nil {
		return err
	}
	c.Set(fiber.HeaderContentType, fiber.MIMETextHTMLCharsetUTF8)
	return renderHTML(c, web.LoginPage(a.loginBrand(c), "", "", csrf))
}

// loginCSRF memakai token form login yang ada (atau membuat baru bila cookie
// sudah habis) dan selalu memperpanjang umur cookie-nya. Dipanggil setiap
// form login dirender, termasuk saat menampilkan pesan galat, supaya form
// yang tampil tidak pernah membawa token kosong.
func loginCSRF(c *fiber.Ctx) (string, error) {
	csrf := c.Cookies(loginCSRFCookie)
	if csrf == "" {
		id, err := auth.NewID()
		if err != nil {
			return "", err
		}
		csrf = id
	}
	c.Cookie(&fiber.Cookie{
		Name:     loginCSRFCookie,
		Value:    csrf,
		HTTPOnly: true,
		SameSite: fiber.CookieSameSiteLaxMode,
		Path:     "/",
		MaxAge:   2 * 60 * 60,
	})
	return csrf, nil
}

// loginBrand mengambil identitas instansi untuk kepala halaman login.
func (a *App) loginBrand(c *fiber.Ctx) web.LoginBrand {
	ctx := c.UserContext()
	var b web.LoginBrand
	b.Name, _ = a.settings.Get(ctx, "school.name")
	b.City, _ = a.settings.Get(ctx, "school.city")
	b.Logo, _ = a.settings.Get(ctx, "school.logo")
	return b
}

func (a *App) handleLoginSubmit(c *fiber.Ctx) error {
	csrfCookie := c.Cookies(loginCSRFCookie)
	csrfForm := c.FormValue(authmw.CSRFFormField)
	if csrfCookie == "" || csrfForm == "" || csrfCookie != csrfForm {
		return a.renderLoginError(c, "", "Sesi form kedaluwarsa, silakan coba lagi.")
	}

	username := strings.TrimSpace(c.FormValue("username"))
	password := c.FormValue("password")
	if username == "" || password == "" {
		return a.renderLoginError(c, username, "Username dan password wajib diisi.")
	}

	sessionID, sess, err := a.auth.Login(c.UserContext(), username, password, c.IP())
	if err != nil {
		switch {
		case errors.Is(err, service.ErrTooManyAttempts):
			return a.renderLoginError(c, username, "Terlalu banyak percobaan. Coba lagi beberapa menit lagi.")
		case errors.Is(err, service.ErrInvalidCredentials):
			return a.renderLoginError(c, username, "Username atau password salah.")
		case errors.Is(err, service.ErrUserInactive):
			return a.renderLoginError(c, username, "Akun ini dinonaktifkan.")
		default:
			a.log.Error("login gagal", "err", err)
			return a.renderLoginError(c, username, "Terjadi kesalahan pada server.")
		}
	}

	a.setSessionCookie(c, sessionID)

	a.log.Info("login berhasil", "username", sess.Username, "role", sess.RoleCode, "ip", c.IP())
	a.auditAs(c, sess.UserID, sess.Username, "auth.login", "users", sess.UserID, map[string]any{"role": sess.RoleCode})
	return c.Redirect(paths.Admin+"/", fiber.StatusFound)
}

// setSessionCookie memasang cookie sesi admin setelah login berhasil dan
// membuang token CSRF form login.
func (a *App) setSessionCookie(c *fiber.Ctx, sessionID string) {
	c.Cookie(&fiber.Cookie{
		Name:     authmw.CookieName,
		Value:    sessionID,
		HTTPOnly: true,
		Secure:   a.cfg.IsProduction(),
		SameSite: fiber.CookieSameSiteLaxMode,
		Path:     "/",
		MaxAge:   int(a.auth.SessionTTL().Seconds()),
	})
	c.Cookie(&fiber.Cookie{Name: loginCSRFCookie, Value: "", MaxAge: -1, Path: "/"})
}

func (a *App) renderLoginError(c *fiber.Ctx, username, msg string) error {
	csrf, err := loginCSRF(c)
	if err != nil {
		return err
	}
	c.Set(fiber.HeaderContentType, fiber.MIMETextHTMLCharsetUTF8)
	c.Status(fiber.StatusUnauthorized)
	return renderHTML(c, web.LoginPage(a.loginBrand(c), username, msg, csrf))
}

// handleLogout mengakhiri sesi. Token CSRF sesi wajib cocok supaya halaman
// lain tidak bisa mengeluarkan admin.
func (a *App) handleLogout(c *fiber.Ctx) error {
	id := c.Cookies(authmw.CookieName)
	if id != "" {
		sess, err := a.auth.SessionStore().Get(c.UserContext(), id)
		if err == nil {
			token := c.Get(authmw.CSRFHeader)
			if token == "" {
				token = c.FormValue(authmw.CSRFFormField)
			}
			if token == "" || token != sess.CSRFToken {
				return fiber.NewError(fiber.StatusForbidden, "token CSRF tidak valid")
			}
			authmw.WithSession(c, sess)
		}
		if err := a.auth.Logout(c.UserContext(), id); err != nil {
			a.log.Error("logout gagal", "err", err)
		}
	}
	a.audit(c, "auth.logout", "", nil)
	c.Cookie(&fiber.Cookie{Name: authmw.CookieName, Value: "", MaxAge: -1, Path: "/"})
	return c.Redirect(authmw.LoginPath, fiber.StatusFound)
}
