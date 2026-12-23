package server

import (
	"github.com/gofiber/fiber/v2"

	"nalar/internal/http/authmw"
	"nalar/internal/web"
)

// adminPage membungkus handler halaman admin: render 403 bila izin kurang.
func (a *App) adminPage(perm, active string, render func(c *fiber.Ctx, sess web.SessionView, groups []web.NavGroup, can web.CanFunc) error) fiber.Handler {
	return func(c *fiber.Ctx) error {
		sess, ok := authmw.SessionFrom(c)
		if !ok {
			return fiber.ErrUnauthorized
		}
		view := web.SessionView{
			Name:     sess.Name,
			Username: sess.Username,
			RoleCode: sess.RoleCode,
			RoleName: sess.RoleName,
			CSRF:     sess.CSRFToken,
		}
		groups := a.menuGroups(c, active)
		can := func(p string) bool { return authmw.Can(c, p) }

		if perm != "" && !can(perm) {
			c.Set(fiber.HeaderContentType, fiber.MIMETextHTMLCharsetUTF8)
			c.Status(fiber.StatusForbidden)
			return renderHTML(c, web.ForbiddenAdminPage(view, groups, can, "kamu tidak diizinkan mengakses menu ini"))
		}

		c.Set(fiber.HeaderContentType, fiber.MIMETextHTMLCharsetUTF8)
		return render(c, view, groups, can)
	}
}

func (a *App) registerAdminRoutes(admin fiber.Router) {
	admin.Get("/", a.adminPage("", "", func(c *fiber.Ctx, sess web.SessionView, groups []web.NavGroup, can web.CanFunc) error {
		ctx := c.UserContext()
		var shortcuts []web.DashShortcut
		if a.settings != nil {
			rows, err := a.settings.Shortcuts(ctx, sess.RoleCode)
			if err != nil {
				a.log.Error("muat shortcut dashboard gagal", "err", err)
			}
			for _, s := range rows {
				icon := s.Icon
				if icon == "" {
					icon = "bolt"
				}
				shortcuts = append(shortcuts, web.DashShortcut{Label: s.Label, Href: s.Href, Icon: icon})
			}
		}
		sess.Home = true
		v := a.dashboardView(c, can)
		v.Shortcuts, v.Guide = shortcuts, a.dashboardGuide(ctx, can)
		return renderHTML(c, web.DashboardPage(sess, groups, can, v))
	}))

	a.registerOpsPages(admin)
}
