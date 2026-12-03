package server

import (
	"errors"
	"io"
	"nalar/internal/paths"
	"net/url"
	"strconv"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"nalar/internal/excel"

	"nalar/internal/http/authmw"
	"nalar/internal/service"
	"nalar/internal/web"
)

const maxImportBytes = 5 << 20 // 5 MiB

func (a *App) registerUserRoutes(admin fiber.Router) {
	g := admin.Group("/pengguna", authmw.RequirePerm("user.view"))

	g.Get("/", a.handleUserList)
	g.Get("/baru", authmw.RequirePerm("user.create"), a.handleUserNew)
	g.Post("/baru", authmw.RequirePerm("user.create"), a.handleUserCreate)
	g.Get("/:id/edit", authmw.RequirePerm("user.update"), a.handleUserEdit)
	g.Post("/:id/edit", authmw.RequirePerm("user.update"), a.handleUserUpdate)
	g.Post("/hapus", authmw.RequirePerm("user.delete"), a.handleUserDelete)
	g.Get("/import", authmw.RequirePerm("user.create"), a.handleUserImportForm)
	g.Post("/import", authmw.RequirePerm("user.create"), a.handleUserImport)
	g.Get("/import/template", authmw.RequirePerm("user.create"), a.handleUserImportTemplate)
}

func (a *App) userPageCtx(c *fiber.Ctx) (web.SessionView, []web.NavGroup, web.CanFunc, string, bool) {
	sess, ok := authmw.SessionFrom(c)
	if !ok {
		return web.SessionView{}, nil, nil, "", false
	}
	view := web.SessionView{Name: sess.Name, Username: sess.Username, RoleCode: sess.RoleCode, RoleName: sess.RoleName, CSRF: sess.CSRFToken}
	groups := a.menuGroups(c, "pengguna")
	can := func(p string) bool { return authmw.Can(c, p) }
	return view, groups, can, sess.CSRFToken, true
}

func (a *App) roleOptions(c *fiber.Ctx) ([]web.RoleOption, error) {
	roles, err := a.users.Roles(c.UserContext())
	if err != nil {
		return nil, err
	}
	out := make([]web.RoleOption, 0, len(roles))
	for _, r := range roles {
		out = append(out, web.RoleOption{Code: r.Code, Name: r.Name})
	}
	return out, nil
}

func (a *App) handleUserList(c *fiber.Ctx) error {
	view, groups, can, csrf, ok := a.userPageCtx(c)
	if !ok {
		return fiber.ErrUnauthorized
	}
	q := c.Query("q")
	role := c.Query("role")
	page, _ := strconv.Atoi(c.Query("page", "1"))
	perPage := web.ParsePerPage(c.Query("per"), 25)

	rows, total, err := a.users.List(c.UserContext(), q, role, page, perPage)
	if err != nil {
		return err
	}
	roles, err := a.roleOptions(c)
	if err != nil {
		return err
	}
	out := make([]web.UserRow, 0, len(rows))
	for _, r := range rows {
		out = append(out, web.UserRow{
			ID: r.ID.String(), Username: r.Username, Email: r.Email, Name: r.Name,
			RoleCode: r.RoleCode, RoleName: r.RoleName, IsActive: r.IsActive, LastLoginAt: r.LastLoginAt,
		})
	}
	c.Set(fiber.HeaderContentType, fiber.MIMETextHTMLCharsetUTF8)
	return renderHTML(c, web.UserListPage(view, groups, can, out, roles, q, role, page, total, perPage, c.Query("ok"), csrf))
}

func (a *App) handleUserNew(c *fiber.Ctx) error {
	view, groups, can, csrf, ok := a.userPageCtx(c)
	if !ok {
		return fiber.ErrUnauthorized
	}
	roles, err := a.roleOptions(c)
	if err != nil {
		return err
	}
	c.Set(fiber.HeaderContentType, fiber.MIMETextHTMLCharsetUTF8)
	return renderHTML(c, web.UserFormPage(view, groups, can, nil, roles, "", csrf))
}

func (a *App) handleUserCreate(c *fiber.Ctx) error {
	view, groups, can, csrf, ok := a.userPageCtx(c)
	if !ok {
		return fiber.ErrUnauthorized
	}
	in := service.UserInput{
		Username: c.FormValue("username"),
		Email:    c.FormValue("email"),
		Name:     c.FormValue("name"),
		Password: c.FormValue("password"),
		RoleCode: c.FormValue("role"),
		IsActive: c.FormValue("is_active") == "1",
	}
	roles, err := a.roleOptions(c)
	if err != nil {
		return err
	}
	if _, err := a.users.Create(c.UserContext(), in); err != nil {
		if fromModal(c) {
			return modalFail(c, userErrMsg(err))
		}
		c.Status(fiber.StatusBadRequest)
		c.Set(fiber.HeaderContentType, fiber.MIMETextHTMLCharsetUTF8)
		return renderHTML(c, web.UserFormPage(view, groups, can, userFormView("", in), roles, userErrMsg(err), csrf))
	}
	a.audit(c, "user.create", in.Username, map[string]any{"role": in.RoleCode})
	return createDone(c, paths.Admin+"/pengguna?ok="+url.QueryEscape("Pengguna dibuat"))
}

func (a *App) handleUserEdit(c *fiber.Ctx) error {
	view, groups, can, csrf, ok := a.userPageCtx(c)
	if !ok {
		return fiber.ErrUnauthorized
	}
	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return fiber.ErrNotFound
	}
	u, err := a.users.Get(c.UserContext(), id)
	if err != nil {
		if errors.Is(err, service.ErrUserNotFound) {
			return fiber.ErrNotFound
		}
		return err
	}
	roles, err := a.roleOptions(c)
	if err != nil {
		return err
	}
	fv := &web.UserFormView{ID: u.ID.String(), Username: u.Username, Email: u.Email, Name: u.Name, RoleCode: u.RoleCode, IsActive: u.IsActive}
	if fromModal(c) {
		return modalForm(c, web.UserEditDialog(fv, roles, csrf))
	}
	c.Set(fiber.HeaderContentType, fiber.MIMETextHTMLCharsetUTF8)
	return renderHTML(c, web.UserFormPage(view, groups, can, fv, roles, "", csrf))
}

// userFormView mengisi ulang form pengguna dari input yang ditolak.
func userFormView(id string, in service.UserInput) *web.UserFormView {
	return &web.UserFormView{ID: id, Username: in.Username, Email: in.Email, Name: in.Name, RoleCode: in.RoleCode, IsActive: in.IsActive}
}

func (a *App) handleUserUpdate(c *fiber.Ctx) error {
	view, groups, can, csrf, ok := a.userPageCtx(c)
	if !ok {
		return fiber.ErrUnauthorized
	}
	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return fiber.ErrNotFound
	}
	in := service.UserInput{
		Username: c.FormValue("username"),
		Email:    c.FormValue("email"),
		Name:     c.FormValue("name"),
		Password: c.FormValue("password"),
		RoleCode: c.FormValue("role"),
		IsActive: c.FormValue("is_active") == "1",
	}
	roles, err := a.roleOptions(c)
	if err != nil {
		return err
	}
	if err := a.users.Update(c.UserContext(), id, in); err != nil {
		if fromModal(c) {
			return modalFail(c, userErrMsg(err))
		}
		c.Status(fiber.StatusBadRequest)
		c.Set(fiber.HeaderContentType, fiber.MIMETextHTMLCharsetUTF8)
		return renderHTML(c, web.UserFormPage(view, groups, can, userFormView(id.String(), in), roles, userErrMsg(err), csrf))
	}
	a.audit(c, "user.update", in.Username, nil)
	return editDone(c, paths.Admin+"/pengguna", "Pengguna diperbarui")
}

func (a *App) handleUserDelete(c *fiber.Ctx) error {
	raw := c.FormValue("ids")
	_ = raw
	ids := make([]uuid.UUID, 0, 8)
	c.Request().PostArgs().VisitAll(func(k, v []byte) {
		if string(k) != "ids" {
			return
		}
		if id, err := uuid.Parse(string(v)); err == nil {
			ids = append(ids, id)
		}
	})
	n, err := a.users.Delete(c.UserContext(), ids)
	if err != nil {
		return err
	}
	a.audit(c, "user.delete", "", map[string]any{"count": n})
	return c.Redirect(paths.Admin+"/pengguna?ok="+url.QueryEscape("Pengguna dihapus"), fiber.StatusSeeOther)
}

func (a *App) handleUserImportTemplate(c *fiber.Ctx) error {
	data, err := excel.Template("Pengguna", userImportColumns)
	if err != nil {
		return err
	}
	c.Set(fiber.HeaderContentType, "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	c.Set(fiber.HeaderContentDisposition, `attachment; filename="template-pengguna.xlsx"`)
	return c.Send(data)
}

func (a *App) handleUserImportForm(c *fiber.Ctx) error {
	view, groups, can, csrf, ok := a.userPageCtx(c)
	if !ok {
		return fiber.ErrUnauthorized
	}
	c.Set(fiber.HeaderContentType, fiber.MIMETextHTMLCharsetUTF8)
	return renderHTML(c, web.UserImportPage(view, groups, can, "", nil, csrf))
}

func (a *App) handleUserImport(c *fiber.Ctx) error {
	view, groups, can, csrf, ok := a.userPageCtx(c)
	if !ok {
		return fiber.ErrUnauthorized
	}
	// fail melaporkan galat: JSON untuk dialog import, halaman import untuk form biasa.
	fail := func(msg string) error {
		c.Status(fiber.StatusBadRequest)
		if fromModal(c) {
			return c.JSON(fiber.Map{"ok": false, "error": msg})
		}
		c.Set(fiber.HeaderContentType, fiber.MIMETextHTMLCharsetUTF8)
		return renderHTML(c, web.UserImportPage(view, groups, can, msg, nil, csrf))
	}
	fh, err := c.FormFile("file")
	if err != nil {
		return fail("File wajib diunggah")
	}
	if fh.Size > maxImportBytes {
		return fail("Ukuran file maksimal 5 MB")
	}
	f, err := fh.Open()
	if err != nil {
		return err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxImportBytes))
	if err != nil {
		return err
	}
	rows, report, err := parseUserSheet(data)
	if err != nil {
		return fail("File Excel tidak valid: " + err.Error())
	}
	created := 0
	for _, r := range rows {
		if _, cerr := a.users.Create(c.UserContext(), r.UserInput); cerr != nil {
			report = append(report, web.ImportError{Row: r.Row, Message: userErrMsg(cerr)})
			continue
		}
		created++
	}
	a.audit(c, "user.import", "", map[string]any{"created": created, "failed": len(report)})
	msg := "Import selesai: " + strconv.Itoa(created) + " dibuat, " + strconv.Itoa(len(report)) + " gagal"
	if fromModal(c) {
		return c.JSON(fiber.Map{"ok": true, "summary": msg, "errors": report})
	}
	c.Set(fiber.HeaderContentType, fiber.MIMETextHTMLCharsetUTF8)
	return renderHTML(c, web.UserImportPage(view, groups, can, msg, report, csrf))
}

// importRow adalah satu baris Excel pengguna.
type importRow struct {
	Row int
	service.UserInput
}

// userImportColumns adalah kolom template import pengguna.
var userImportColumns = []excel.Column{
	{Key: "username", Header: "Username", Required: true, Example: "budi"},
	{Key: "nama", Header: "Nama", Required: true, Example: "Budi Santoso"},
	{Key: "email", Header: "Email", Example: "budi@example.com"},
	{Key: "role", Header: "Role", Required: true, Example: "guru"},
	{Key: "password", Header: "Password", Example: "Rahasia#123"},
}

func parseUserSheet(data []byte) ([]importRow, []web.ImportError, error) {
	rep, err := excel.ParseBytes(data, userImportColumns)
	if err != nil {
		return nil, nil, err
	}
	rows := make([]importRow, 0, len(rep.Rows))
	for _, r := range rep.Rows {
		rows = append(rows, importRow{
			Row: r.Number,
			UserInput: service.UserInput{
				Username: r.Get("username"),
				Name:     r.Get("nama"),
				Email:    r.Get("email"),
				RoleCode: r.Get("role"),
				Password: r.Get("password"),
				IsActive: true,
			},
		})
	}
	report := make([]web.ImportError, 0, len(rep.Errors))
	for _, e := range rep.Errors {
		report = append(report, web.ImportError{Row: e.Row, Message: e.Message})
	}
	return rows, report, nil
}

func userErrMsg(err error) string {
	switch {
	case errors.Is(err, service.ErrUsernameTaken):
		return "Username atau email sudah dipakai"
	case errors.Is(err, service.ErrValidation):
		return err.Error()
	default:
		return "Gagal menyimpan: " + err.Error()
	}
}
