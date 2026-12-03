package server

import (
	"nalar/internal/paths"
	"net/url"
	"strconv"
	"strings"

	"github.com/gofiber/fiber/v2"

	"nalar/internal/http/authmw"
	"nalar/internal/service"
	"nalar/internal/web"
)

func (a *App) registerHakAksesRoutes(admin fiber.Router) {
	g := admin.Group("/hak-akses", authmw.RequirePerm("setting.menu"))
	g.Get("/", a.handleHakAkses)
	g.Post("/", a.handleHakAksesSave)
}

func (a *App) handleHakAkses(c *fiber.Ctx) error {
	sess, ok := authmw.SessionFrom(c)
	if !ok {
		return fiber.ErrUnauthorized
	}
	view := web.SessionView{Name: sess.Name, Username: sess.Username, RoleCode: sess.RoleCode, RoleName: sess.RoleName, CSRF: sess.CSRFToken}
	groups := a.menuGroups(c, "hak-akses")
	can := func(p string) bool { return authmw.Can(c, p) }

	roles, err := a.users.Roles(c.UserContext())
	if err != nil {
		return err
	}
	cols := make([]web.RoleCol, 0, len(roles))
	var adminID int16
	for _, r := range roles {
		cols = append(cols, web.RoleCol{ID: r.ID, Code: r.Code, Name: r.Name})
		if r.Code == service.AdminRole {
			adminID = r.ID
		}
	}
	perms, err := a.perms.Matrix(c.UserContext())
	if err != nil {
		return err
	}
	rows := make([]web.PermRowView, 0, len(perms))
	for _, p := range perms {
		if p.Module == "kompetensi" {
			continue // fitur kompetensi tidak lagi ditampilkan
		}
		// Role admin selalu memegang semua izin (lihat AuthService.Permissions).
		ids := p.RoleIDs
		if adminID != 0 && !hasRoleID(ids, adminID) {
			ids = append(ids, adminID)
		}
		rows = append(rows, web.PermRowView{
			ID: p.ID, Code: p.Code, Module: p.Module, Action: p.Action,
			Description: p.Description, RoleIDs: ids,
		})
	}
	c.Set(fiber.HeaderContentType, fiber.MIMETextHTMLCharsetUTF8)
	return renderHTML(c, web.HakAksesPage(view, groups, can, cols, rows, c.Query("ok"), sess.CSRFToken))
}

func (a *App) handleHakAksesSave(c *fiber.Ctx) error {
	roles, err := a.users.Roles(c.UserContext())
	if err != nil {
		return err
	}
	// Kumpulkan nilai per role dari body.
	byRole := make(map[string][]int32, len(roles))
	present := make(map[string]bool, len(roles))
	c.Request().PostArgs().VisitAll(func(k, v []byte) {
		key := string(k)
		if strings.HasPrefix(key, "role_") {
			present[key] = true
			return
		}
		if !strings.HasPrefix(key, "perm_") {
			return
		}
		if n, cerr := strconv.Atoi(strings.TrimSpace(string(v))); cerr == nil {
			byRole[key] = append(byRole[key], int32(n)) //nolint:gosec // id izin kecil
		}
	})
	// Role yang tidak ditandai di body tidak diubah (form parsial). Izin role
	// admin tidak bisa diubah: admin selalu memegang semua izin.
	for _, r := range roles {
		key := "perm_" + strconv.Itoa(int(r.ID))
		if r.Code == service.AdminRole || !present["role_"+strconv.Itoa(int(r.ID))] {
			continue
		}
		if err := a.perms.SaveRolePermissions(c.UserContext(), r.ID, byRole[key]); err != nil {
			return err
		}
	}
	a.audit(c, "setting.hak_akses", "", nil)
	return c.Redirect(paths.Admin+"/hak-akses?ok="+url.QueryEscape("Hak akses disimpan"), fiber.StatusSeeOther)
}

func hasRoleID(ids []int16, id int16) bool {
	for _, v := range ids {
		if v == id {
			return true
		}
	}
	return false
}
