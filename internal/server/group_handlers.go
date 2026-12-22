package server

import (
	"errors"
	"nalar/internal/paths"
	"net/url"
	"sort"
	"strconv"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"

	"nalar/internal/http/authmw"
	"nalar/internal/service"
	"nalar/internal/web"
)

func (a *App) registerGroupRoutes(admin fiber.Router) {
	g := admin.Group("/group", authmw.RequirePerm("group.view"))
	g.Get("/", a.handleGroupList)
	g.Post("/baru", authmw.RequirePerm("group.create"), a.handleGroupCreate)
	g.Get("/:id/edit", authmw.RequirePerm("group.update"), a.handleGroupEdit)
	g.Post("/:id/edit", authmw.RequirePerm("group.update"), a.handleGroupUpdate)
	g.Post("/hapus", authmw.RequirePerm("group.delete"), a.handleGroupDelete)
	g.Get("/:id/anggota", a.handleGroupMembers)
	g.Post("/:id/anggota", authmw.RequirePerm("group.update"), a.handleGroupMemberAdd)
	g.Post("/:id/anggota/hapus", authmw.RequirePerm("group.update"), a.handleGroupMemberRemove)
	g.Get("/:id/anggota/calon", authmw.RequirePerm("group.update"), a.handleGroupCandidates)
	g.Post("/:id/anggota/impor/cek", authmw.RequirePerm("group.update"), a.handleGroupImportCheck)
}

func (a *App) handleGroupList(c *fiber.Ctx) error {
	view, groups, can, csrf, ok := a.masterCtx(c, "group")
	if !ok {
		return fiber.ErrUnauthorized
	}
	rows, err := a.master.Groups(c.UserContext())
	if err != nil {
		return err
	}
	nodes := buildGroupTree(rows)
	parents := make([]web.SelectOption, 0, len(rows))
	for _, r := range rows {
		parents = append(parents, web.SelectOption{Value: r.ID.String(), Label: r.Name})
	}
	c.Set(fiber.HeaderContentType, fiber.MIMETextHTMLCharsetUTF8)
	return renderHTML(c, web.GroupListPage(view, groups, can, nodes, parents, c.Query("ok"), c.Query("err"), csrf))
}

func (a *App) handleGroupCreate(c *fiber.Ctx) error {
	if _, err := a.master.CreateGroup(c.UserContext(), c.FormValue("parent_id"), c.FormValue("name")); err != nil {
		if fromModal(c) {
			return modalFail(c, masterErrMsg(err))
		}
		return c.Redirect(paths.Admin+"/group?err="+url.QueryEscape(masterErrMsg(err)), fiber.StatusSeeOther)
	}
	a.audit(c, "group.create", "", map[string]any{"name": c.FormValue("name")})
	return createDone(c, paths.Admin+"/group?ok="+url.QueryEscape("Group ditambahkan"))
}

func (a *App) handleGroupEdit(c *fiber.Ctx) error {
	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return fiber.ErrBadRequest
	}
	rows, err := a.master.Groups(c.UserContext())
	if err != nil {
		return err
	}
	var cur *service.Group
	for i := range rows {
		if rows[i].ID == id {
			cur = &rows[i]
			break
		}
	}
	if cur == nil {
		return fiber.ErrNotFound
	}
	view, groups, can, csrf, ok := a.masterCtx(c, "group")
	if !ok {
		return fiber.ErrUnauthorized
	}
	parents := make([]web.SelectOption, 0, len(rows))
	for _, r := range rows {
		if r.ID == id {
			continue
		}
		parents = append(parents, web.SelectOption{
			Value:    r.ID.String(),
			Label:    r.Name,
			Selected: r.ID.String() == cur.ParentID,
		})
	}
	fv := &web.GroupFormView{ID: cur.ID.String(), Name: cur.Name, ParentID: cur.ParentID}
	if fromModal(c) {
		return modalForm(c, web.GroupEditDialog(fv, parents, csrf))
	}
	c.Set(fiber.HeaderContentType, fiber.MIMETextHTMLCharsetUTF8)
	return renderHTML(c, web.GroupFormPage(view, groups, can, fv, parents, "", csrf))
}

func (a *App) handleGroupUpdate(c *fiber.Ctx) error {
	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return fiber.ErrBadRequest
	}
	if err := a.master.UpdateGroup(c.UserContext(), id, c.FormValue("parent_id"), c.FormValue("name")); err != nil {
		if fromModal(c) {
			return modalFail(c, masterErrMsg(err))
		}
		return c.Redirect(paths.Admin+"/group?err="+url.QueryEscape(masterErrMsg(err)), fiber.StatusSeeOther)
	}
	a.audit(c, "group.update", id.String(), nil)
	return editDone(c, paths.Admin+"/group", "Group diperbarui")
}

func (a *App) handleGroupDelete(c *fiber.Ctx) error {
	ids := collectIDs(c)
	if err := a.master.DeleteGroups(c.UserContext(), ids); err != nil {
		msg := "Gagal menghapus group"
		if errors.Is(err, service.ErrValidation) {
			msg = eventErrMsg(err)
		}
		return c.Redirect(paths.Admin+"/group?err="+url.QueryEscape(msg), fiber.StatusSeeOther)
	}
	a.audit(c, "group.delete", "", map[string]any{"count": len(ids)})
	return c.Redirect(paths.Admin+"/group?ok="+url.QueryEscape("Group dihapus"), fiber.StatusSeeOther)
}

func (a *App) handleGroupMembers(c *fiber.Ctx) error {
	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return fiber.ErrBadRequest
	}
	view, groups, can, csrf, ok := a.masterCtx(c, "group")
	if !ok {
		return fiber.ErrUnauthorized
	}
	rows, err := a.master.Groups(c.UserContext())
	if err != nil {
		return err
	}
	var name string
	for _, r := range rows {
		if r.ID == id {
			name = r.Name
			break
		}
	}
	if name == "" {
		return fiber.ErrNotFound
	}
	members, err := a.master.GroupMembers(c.UserContext(), id)
	if err != nil {
		return err
	}
	out := make([]web.GroupMemberView, 0, len(members))
	for _, m := range members {
		out = append(out, web.GroupMemberView{ID: m.ID.String(), ExamNo: m.ExamNo, Name: m.Name, MajorName: m.MajorName})
	}
	majors, _, err := a.master.Majors(c.UserContext(), "", 1, 200)
	if err != nil {
		return err
	}
	majorOpts := make([]web.SelectOption, 0, len(majors))
	for _, m := range majors {
		majorOpts = append(majorOpts, web.SelectOption{Value: m.ID.String(), Label: m.Name})
	}
	c.Set(fiber.HeaderContentType, fiber.MIMETextHTMLCharsetUTF8)
	return renderHTML(c, web.GroupMemberPage(view, groups, can, name, id.String(), out, majorOpts, c.Query("ok"), c.Query("err"), csrf))
}

// handleGroupMemberAdd menambahkan peserta tercentang (ids) dari modal Tambah
// atau modal Impor.
func (a *App) handleGroupMemberAdd(c *fiber.Ctx) error {
	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return fiber.ErrBadRequest
	}
	back := paths.Admin + "/group/" + id.String() + "/anggota"
	ids := collectIDs(c)
	if len(ids) == 0 {
		return c.Redirect(back+"?err="+url.QueryEscape("Tidak ada peserta yang dicentang, tidak ada yang ditambahkan."), fiber.StatusSeeOther)
	}
	if err := a.master.AddGroupMembers(c.UserContext(), id, ids); err != nil {
		return c.Redirect(back+"?err="+url.QueryEscape("Gagal menambah anggota"), fiber.StatusSeeOther)
	}
	a.audit(c, "group.member_add", id.String(), map[string]any{"count": len(ids)})
	return c.Redirect(back+"?ok="+url.QueryEscape(strconv.Itoa(len(ids))+" peserta ditambahkan ke group."), fiber.StatusSeeOther)
}

func (a *App) handleGroupMemberRemove(c *fiber.Ctx) error {
	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return fiber.ErrBadRequest
	}
	ids := collectIDs(c)
	if err := a.master.RemoveGroupMembers(c.UserContext(), id, ids); err != nil {
		return c.Redirect(paths.Admin+"/group/"+id.String()+"/anggota?err="+url.QueryEscape("Gagal mengeluarkan anggota"), fiber.StatusSeeOther)
	}
	a.audit(c, "group.member_remove", id.String(), map[string]any{"count": len(ids)})
	return c.Redirect(paths.Admin+"/group/"+id.String()+"/anggota?ok="+url.QueryEscape("Anggota dikeluarkan"), fiber.StatusSeeOther)
}

// buildGroupTree menyusun group menjadi urutan depth-first.
func buildGroupTree(rows []service.Group) []web.GroupNode {
	children := make(map[string][]service.Group, len(rows))
	byID := make(map[string]service.Group, len(rows))
	for _, r := range rows {
		byID[r.ID.String()] = r
		children[r.ParentID] = append(children[r.ParentID], r)
	}
	for k := range children {
		sort.Slice(children[k], func(i, j int) bool { return children[k][i].Name < children[k][j].Name })
	}
	out := make([]web.GroupNode, 0, len(rows))
	var walk func(parent string, depth int)
	walk = func(parent string, depth int) {
		for _, g := range children[parent] {
			node := web.GroupNode{
				ID:          g.ID.String(),
				Name:        g.Name,
				ParentID:    g.ParentID,
				Depth:       depth,
				MemberCount: g.MemberCount,
			}
			if p, ok := byID[g.ParentID]; ok {
				node.ParentName = p.Name
			}
			out = append(out, node)
			walk(g.ID.String(), depth+1)
		}
	}
	walk("", 0)
	return out
}
