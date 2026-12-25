package server

import (
	"context"
	"errors"
	"strings"

	"github.com/gofiber/fiber/v2"

	"nalar/internal/http/authmw"
	"nalar/internal/paths"
	"nalar/internal/service"
	"nalar/internal/web"
)

// setupPath adalah alamat halaman setup awal. Halaman ini hanya terbuka
// selama database belum punya pengguna dan tanda setup.done belum ada.
const setupPath = "/setup"

func (a *App) registerSetupRoutes(f *fiber.App) {
	f.Get(setupPath, a.handleSetupForm)
	f.Post(setupPath, a.handleSetupSubmit)
	f.Get(setupPath+"/selesai", a.handleSetupDone)
}

// needsSetup melaporkan apakah setup awal belum pernah dilakukan (belum ada
// pengguna dan tanda setup.done di settings belum ada). Setelah selesai
// hasilnya disimpan di memori, jadi database tidak ditanya lagi. Bila database
// galat, setup dianggap tidak perlu supaya halaman lain tetap jalan.
func (a *App) needsSetup(ctx context.Context) bool {
	if a.setupDone.Load() {
		return false
	}
	needed, err := a.users.SetupNeeded(ctx)
	if err != nil {
		a.log.Error("cek setup awal", "err", err)
		return false
	}
	if !needed {
		a.setupDone.Store(true)
	}
	return needed
}

func (a *App) handleSetupForm(c *fiber.Ctx) error {
	if !a.needsSetup(c.UserContext()) {
		return c.Redirect(paths.Admin, fiber.StatusFound)
	}
	return a.renderSetup(c, web.SetupView{}, "")
}

func (a *App) renderSetup(c *fiber.Ctx, v web.SetupView, errMsg string) error {
	csrf, err := loginCSRF(c)
	if err != nil {
		return err
	}
	if errMsg != "" {
		c.Status(fiber.StatusUnprocessableEntity)
	}
	c.Set(fiber.HeaderContentType, fiber.MIMETextHTMLCharsetUTF8)
	return renderHTML(c, web.SetupPage(v, errMsg, csrf))
}

func (a *App) handleSetupSubmit(c *fiber.Ctx) error {
	if !a.needsSetup(c.UserContext()) {
		return c.Redirect(paths.Admin, fiber.StatusFound)
	}
	v := web.SetupView{
		SchoolName:    strings.TrimSpace(c.FormValue("school_name")),
		SchoolCity:    strings.TrimSpace(c.FormValue("school_city")),
		SchoolAddress: strings.TrimSpace(c.FormValue("school_address")),
		AdminName:     strings.TrimSpace(c.FormValue("admin_name")),
		Username:      strings.TrimSpace(c.FormValue("username")),
	}
	csrfCookie, csrfForm := c.Cookies(loginCSRFCookie), c.FormValue(authmw.CSRFFormField)
	if csrfCookie == "" || csrfCookie != csrfForm {
		return a.renderSetup(c, v, "Form kedaluwarsa. Isi lagi lalu simpan.")
	}
	password := c.FormValue("password")
	switch {
	case v.SchoolName == "":
		return a.renderSetup(c, v, "Nama sekolah wajib diisi.")
	case v.AdminName == "" || v.Username == "":
		return a.renderSetup(c, v, "Nama dan username admin wajib diisi.")
	case strings.ContainsAny(v.Username, " \t"):
		return a.renderSetup(c, v, "Username tidak boleh berisi spasi.")
	case len(password) < 8:
		return a.renderSetup(c, v, "Password minimal 8 karakter.")
	case password != c.FormValue("password_confirm"):
		return a.renderSetup(c, v, "Ulangi password tidak sama dengan password.")
	}

	ctx := c.UserContext()
	id, err := a.users.CreateFirstAdmin(ctx, service.UserInput{Username: v.Username, Name: v.AdminName, Password: password})
	switch {
	case errors.Is(err, service.ErrSetupDone):
		a.setupDone.Store(true)
		return c.Redirect(paths.Admin, fiber.StatusFound)
	case errors.Is(err, service.ErrValidation):
		return a.renderSetup(c, v, eventErrMsg(err))
	case err != nil:
		a.log.Error("setup awal gagal", "err", err)
		return a.renderSetup(c, v, "Gagal menyimpan. Coba lagi.")
	}
	a.setupDone.Store(true)

	if err := a.settings.SaveMany(ctx, map[string]string{
		"school.name":    v.SchoolName,
		"school.city":    v.SchoolCity,
		"school.address": v.SchoolAddress,
	}, id); err != nil {
		// Akun sudah dibuat; data sekolah bisa diisi ulang di menu Sekolah.
		a.log.Error("setup awal: simpan data sekolah", "err", err)
	}

	sessionID, sess, err := a.auth.Login(ctx, v.Username, password, c.IP())
	if err != nil {
		a.log.Error("setup awal: login", "err", err)
		return c.Redirect(paths.Admin, fiber.StatusFound)
	}
	a.setSessionCookie(c, sessionID)
	a.auditAs(c, sess.UserID, sess.Username, "setup.done", "users", sess.UserID, map[string]any{"school": v.SchoolName})
	return c.Redirect(setupPath+"/selesai", fiber.StatusFound)
}

// handleSetupDone menampilkan alamat login siswa dan admin setelah setup.
// Hanya untuk pengguna yang sudah login.
func (a *App) handleSetupDone(c *fiber.Ctx) error {
	id := c.Cookies(authmw.CookieName)
	if id == "" {
		return c.Redirect(paths.Admin, fiber.StatusFound)
	}
	if _, err := a.auth.SessionStore().Get(c.UserContext(), id); err != nil {
		return c.Redirect(paths.Admin, fiber.StatusFound)
	}
	scheme := c.Protocol()
	if a.cfg.HTTPSOnly() {
		scheme = "https"
	}
	v := web.SetupDoneView{
		StudentURL: scheme + "://" + a.examHost(c) + "/",
		AdminURL:   scheme + "://" + c.Hostname() + paths.Admin,
		Brand:      a.loginBrand(c),
	}
	c.Set(fiber.HeaderContentType, fiber.MIMETextHTMLCharsetUTF8)
	return renderHTML(c, web.SetupDonePage(v))
}
