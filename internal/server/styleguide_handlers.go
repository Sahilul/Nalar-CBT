package server

import (
	"github.com/gofiber/fiber/v2"
	"nalar/internal/paths"

	"nalar/internal/http/authmw"
	"nalar/internal/web"
)

// registerStyleguideRoutes mendaftarkan halaman acuan komponen UI.
// Halaman ini sumber aturan tampilan: halaman lain harus memakai kelas
// yang dicontohkan di sini, bukan kombinasi utilitas Tailwind sendiri.
func (a *App) registerStyleguideRoutes(admin fiber.Router) {
	admin.Get("/acuan-ui", authmw.RequirePerm("setting.menu"), a.handleStyleguide)
	admin.Post("/acuan-ui/contoh", authmw.RequirePerm("setting.menu"), a.handleStyleguideDemo)
}

// handleStyleguideDemo selalu menolak agar contoh galat di modal terlihat;
// tidak ada data yang disimpan.
func (a *App) handleStyleguideDemo(c *fiber.Ctx) error {
	msg := "Contoh galat: kode " + c.FormValue("code") + " sudah dipakai. Tidak ada data yang disimpan."
	if fromModal(c) {
		return modalFail(c, msg)
	}
	return c.Redirect(paths.Admin+"/acuan-ui?err=1#modal", fiber.StatusSeeOther)
}

func (a *App) handleStyleguide(c *fiber.Ctx) error {
	sess, groups, can, csrf, ok := a.masterCtx(c, "acuan-ui")
	if !ok {
		return fiber.ErrUnauthorized
	}
	page := c.QueryInt("page", 3)
	if page < 1 {
		page = 1
	}
	per := web.ParsePerPage(c.Query("per"), 25)
	return renderHTML(c, web.StyleguidePage(sess, groups, can, csrf, page, per))
}
