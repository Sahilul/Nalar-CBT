package server

import (
	"strconv"

	"github.com/gofiber/fiber/v2"

	"nalar/internal/http/authmw"
	"nalar/internal/web"
)

func (a *App) registerAuditRoutes(admin fiber.Router) {
	g := admin.Group("/audit", authmw.RequirePerm("audit.view"))
	g.Get("/", a.handleAuditList)
}

func (a *App) handleAuditList(c *fiber.Ctx) error {
	sess, ok := authmw.SessionFrom(c)
	if !ok {
		return fiber.ErrUnauthorized
	}
	q := c.Query("q")
	page, _ := strconv.Atoi(c.Query("page", "1"))
	perPage := web.ParsePerPage(c.Query("per"), 50)

	rows, total, err := a.audits.List(c.UserContext(), q, page, perPage)
	if err != nil {
		return err
	}
	out := make([]web.AuditRow, 0, len(rows))
	for _, r := range rows {
		out = append(out, web.AuditRow{
			ID:        r.ID,
			Username:  r.Username,
			Action:    r.Action,
			Entity:    r.Entity,
			EntityID:  r.EntityID,
			IP:        r.IP,
			CreatedAt: web.WaktuRingkas(r.CreatedAt) + r.CreatedAt.Local().Format(".05"),
		})
	}
	view := web.SessionView{Name: sess.Name, Username: sess.Username, RoleCode: sess.RoleCode, RoleName: sess.RoleName, CSRF: sess.CSRFToken}
	can := func(p string) bool { return authmw.Can(c, p) }
	c.Set(fiber.HeaderContentType, fiber.MIMETextHTMLCharsetUTF8)
	return renderHTML(c, web.AuditPage(view, a.menuGroups(c, "audit"), can, out, q, page, total, perPage))
}
