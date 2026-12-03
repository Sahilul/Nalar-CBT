package server

import (
	"errors"
	"nalar/internal/paths"
	"net/url"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"

	"nalar/internal/auth"
	"nalar/internal/http/authmw"
	"nalar/internal/service"
	"nalar/internal/web"
)

func (a *App) registerProfileRoutes(admin fiber.Router) {
	admin.Get("/profil", a.handleProfileForm)
	admin.Post("/profil", a.handleProfileSave)
}

func (a *App) handleProfileForm(c *fiber.Ctx) error {
	sess, ok := authmw.SessionFrom(c)
	if !ok {
		return fiber.ErrUnauthorized
	}
	id, err := uuid.Parse(sess.UserID)
	if err != nil {
		return fiber.ErrUnauthorized
	}
	u, err := a.users.Get(c.UserContext(), id)
	if err != nil {
		return err
	}
	return a.renderProfile(c, sess, u, "", c.Query("ok"))
}

func (a *App) handleProfileSave(c *fiber.Ctx) error {
	sess, ok := authmw.SessionFrom(c)
	if !ok {
		return fiber.ErrUnauthorized
	}
	id, err := uuid.Parse(sess.UserID)
	if err != nil {
		return fiber.ErrUnauthorized
	}
	in := service.ProfileInput{
		Name:            c.FormValue("name"),
		Email:           c.FormValue("email"),
		CurrentPassword: c.FormValue("current_password"),
		NewPassword:     c.FormValue("new_password"),
	}
	if err := a.users.UpdateProfile(c.UserContext(), id, in); err != nil {
		if fromModal(c) {
			return modalFail(c, profileErrMsg(err))
		}
		u, gerr := a.users.Get(c.UserContext(), id)
		if gerr != nil {
			return gerr
		}
		return a.renderProfile(c, sess, u, profileErrMsg(err), "")
	}
	if in.NewPassword != "" {
		// Password diganti: sesi lain akun ini (mis. milik orang yang
		// mencuri password lama) berakhir, sesi ini tetap.
		if err := a.auth.RevokeUser(c.UserContext(), id, c.Cookies(authmw.CookieName)); err != nil {
			a.log.Error("cabut sesi lain", "err", err, "user", id)
		}
	}
	a.audit(c, "user.profile", sess.UserID, nil)
	if fromModal(c) {
		// Profil dibuka dari header di halaman mana pun; nama di header ikut
		// berubah, jadi ui.js menampilkan pesan lalu memuat ulang halaman itu.
		return c.JSON(fiber.Map{"notice": "Profil diperbarui"})
	}
	return c.Redirect(paths.Admin+"/profil?ok="+url.QueryEscape("Profil diperbarui"), fiber.StatusSeeOther)
}

func (a *App) renderProfile(c *fiber.Ctx, sess auth.Session, u service.UserView, errMsg, flash string) error {
	view := web.SessionView{
		Name:     sess.Name,
		Username: sess.Username,
		RoleCode: sess.RoleCode,
		RoleName: sess.RoleName,
		CSRF:     sess.CSRFToken,
	}
	can := func(p string) bool { return authmw.Can(c, p) }
	pv := web.ProfileView{
		Username: u.Username,
		Name:     u.Name,
		Email:    u.Email,
		RoleName: u.RoleName,
	}
	if fromModal(c) {
		return modalForm(c, web.ProfileEditDialog(pv, sess.CSRFToken))
	}
	c.Set(fiber.HeaderContentType, fiber.MIMETextHTMLCharsetUTF8)
	return renderHTML(c, web.ProfilePage(view, a.menuGroups(c, "profil"), can, pv, errMsg, flash, sess.CSRFToken))
}

func profileErrMsg(err error) string {
	switch {
	case errors.Is(err, service.ErrWrongPassword):
		return "Password lama salah"
	case errors.Is(err, service.ErrValidation):
		return err.Error()
	case errors.Is(err, service.ErrUsernameTaken):
		return "Email sudah dipakai"
	default:
		return "Gagal menyimpan profil"
	}
}
