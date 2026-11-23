package server

import (
	"net/url"

	"github.com/gofiber/fiber/v2"

	"nalar/internal/http/authmw"
	"nalar/internal/web"
)

// registerEditorRoutes mendaftarkan halaman uji komponen editor rich text.
// Halaman ini menjadi acuan pemakaian RichTextEditor untuk form soal (F3.7).
func (a *App) registerEditorRoutes(admin fiber.Router) {
	g := admin.Group("/editor", authmw.RequirePerm("bank.view"))
	g.Get("/", a.handleEditorDemo)
	g.Post("/", a.handleEditorDemoSave)
}

func (a *App) handleEditorDemo(c *fiber.Ctx) error {
	sess, groups, can, csrf, ok := a.masterCtx(c, "editor")
	if !ok {
		return fiber.ErrUnauthorized
	}
	return renderHTML(c, web.EditorDemoPage(sess, groups, can, csrf, c.Query("v"), c.Query("ok"), c.Query("err")))
}

func (a *App) handleEditorDemoSave(c *fiber.Ctx) error {
	content := c.FormValue("content")
	return c.Redirect("/adm/editor?v="+url.QueryEscape(content)+"&ok="+url.QueryEscape("Konten disimpan."), fiber.StatusSeeOther)
}
