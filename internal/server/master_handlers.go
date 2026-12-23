package server

import (
	"errors"
	"nalar/internal/paths"
	"net/url"
	"strconv"
	"strings"

	"github.com/a-h/templ"
	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"

	"nalar/internal/http/authmw"
	"nalar/internal/service"
	"nalar/internal/web"
)

func (a *App) registerMasterRoutes(admin fiber.Router) {
	admin.Get("/agama", authmw.RequirePerm("agama.view"), a.handleReligionList)
	admin.Post("/agama/baru", authmw.RequirePerm("agama.view"), authmw.RequirePerm("agama.create"), a.handleReligionCreate)

	g := admin.Group("/jurusan", authmw.RequirePerm("jurusan.view"))
	g.Get("/", a.handleMajorList)
	g.Get("/baru", authmw.RequirePerm("jurusan.create"), a.handleMajorNew)
	g.Post("/baru", authmw.RequirePerm("jurusan.create"), a.handleMajorCreate)
	g.Get("/:id/edit", authmw.RequirePerm("jurusan.update"), a.handleMajorEdit)
	g.Post("/:id/edit", authmw.RequirePerm("jurusan.update"), a.handleMajorUpdate)
	g.Post("/hapus", authmw.RequirePerm("jurusan.delete"), a.handleMajorDelete)

	m := admin.Group("/matpel", authmw.RequirePerm("matpel.view"))
	m.Get("/", a.handleSubjectList)
	m.Get("/baru", authmw.RequirePerm("matpel.create"), a.handleSubjectNew)
	m.Post("/baru", authmw.RequirePerm("matpel.create"), a.handleSubjectCreate)
	m.Get("/:id/edit", authmw.RequirePerm("matpel.update"), a.handleSubjectEdit)
	m.Post("/:id/edit", authmw.RequirePerm("matpel.update"), a.handleSubjectUpdate)
	m.Post("/hapus", authmw.RequirePerm("matpel.delete"), a.handleSubjectDelete)
}

func (a *App) masterCtx(c *fiber.Ctx, active string) (web.SessionView, []web.NavGroup, web.CanFunc, string, bool) {
	sess, ok := authmw.SessionFrom(c)
	if !ok {
		return web.SessionView{}, nil, nil, "", false
	}
	view := web.SessionView{Name: sess.Name, Username: sess.Username, RoleCode: sess.RoleCode, RoleName: sess.RoleName, CSRF: sess.CSRFToken}
	can := func(p string) bool { return authmw.Can(c, p) }
	return view, a.menuGroups(c, active), can, sess.CSRFToken, true
}

func (a *App) handleReligionList(c *fiber.Ctx) error {
	view, groups, can, csrf, ok := a.masterCtx(c, "agama")
	if !ok {
		return fiber.ErrUnauthorized
	}
	rows, err := a.master.Religions(c.UserContext())
	if err != nil {
		return err
	}
	out := make([]web.TableRow, 0, len(rows))
	for _, r := range rows {
		out = append(out, web.TableRow{
			ID:    strconv.Itoa(int(r.ID)),
			Cells: map[string]string{"code": r.Code, "name": r.Name},
		})
	}
	paged, page, per := pageTableRows(c, out)
	cfg := web.TableConfig{
		Title:       "Agama",
		Subtitle:    "Hanya bisa ditambah.",
		BasePath:    paths.Admin + "/agama",
		CreateURL:   paths.Admin + "/agama/baru",
		CreatePerm:  "agama.create",
		CreateForm:  web.ReligionFields(),
		CreateTitle: "Tambah agama",
		Columns: []web.TableColumn{
			{Key: "code", Label: "Kode", Mono: true},
			{Key: "name", Label: "Nama"},
		},
		Rows:          paged,
		Total:         int64(len(out)),
		Page:          page,
		PerPage:       per,
		PerPageChoice: true,
		Flash:         c.Query("ok"),
		Error:         c.Query("err"),
		CSRF:          csrf,
		EmptyText:     "Belum ada agama",
	}
	c.Set(fiber.HeaderContentType, fiber.MIMETextHTMLCharsetUTF8)
	return renderHTML(c, web.MasterPage("Agama", view, groups, can, cfg))
}

func (a *App) handleReligionCreate(c *fiber.Ctx) error {
	code, name := c.FormValue("code"), c.FormValue("name")
	if _, err := a.master.CreateReligion(c.UserContext(), code, name); err != nil {
		if fromModal(c) {
			return modalFail(c, masterErrMsg(err))
		}
		return c.Redirect(paths.Admin+"/agama?err="+url.QueryEscape(masterErrMsg(err)), fiber.StatusSeeOther)
	}
	a.audit(c, "religion.create", "", map[string]any{"code": code})
	return createDone(c, paths.Admin+"/agama?ok="+url.QueryEscape("Agama ditambahkan"))
}

func (a *App) handleMajorList(c *fiber.Ctx) error {
	view, groups, can, csrf, ok := a.masterCtx(c, "jurusan")
	if !ok {
		return fiber.ErrUnauthorized
	}
	q := c.Query("q")
	page, _ := strconv.Atoi(c.Query("page", "1"))
	perPage := web.ParsePerPage(c.Query("per"), 25)

	rows, total, err := a.master.Majors(c.UserContext(), q, page, perPage)
	if err != nil {
		return err
	}
	out := make([]web.TableRow, 0, len(rows))
	for _, r := range rows {
		out = append(out, web.TableRow{
			ID:    r.ID.String(),
			Cells: map[string]string{"code": r.Code, "name": r.Name},
		})
	}
	cfg := web.TableConfig{
		Title:       "Jurusan",
		BasePath:    paths.Admin + "/jurusan",
		CreateURL:   paths.Admin + "/jurusan/baru",
		CreatePerm:  "jurusan.create",
		CreateForm:  web.MajorFields("new", nil),
		CreateTitle: "Tambah jurusan",
		EmptyText:   "Belum ada jurusan",
		EmptyHint:   "Tambahkan satu per satu, atau impor sekaligus dari Excel.",
		Columns: []web.TableColumn{
			{Key: "code", Label: "Kode", Mono: true},
			{Key: "name", Label: "Nama"},
		},
		Rows:       out,
		Selectable: true,
		Actions: []web.TableAction{
			{Label: "Ubah", Href: paths.Admin + "/jurusan/{id}/edit", Perm: "jurusan.update", Modal: true},
		},
		BulkActions: []web.TableAction{
			{Label: "Hapus", Method: "delete", Perm: "jurusan.delete", Danger: true},
		},
		Query:             q,
		Page:              page,
		PerPage:           perPage,
		PerPageChoice:     true,
		Total:             total,
		Flash:             c.Query("ok"),
		Error:             c.Query("err"),
		CSRF:              csrf,
		SearchPlaceholder: "Cari kode atau nama",
	}
	c.Set(fiber.HeaderContentType, fiber.MIMETextHTMLCharsetUTF8)
	return renderHTML(c, web.MasterPage("Jurusan", view, groups, can, cfg))
}

func (a *App) handleMajorNew(c *fiber.Ctx) error {
	return a.renderMajorForm(c, nil, "")
}

func (a *App) handleMajorCreate(c *fiber.Ctx) error {
	code, name := c.FormValue("code"), c.FormValue("name")
	if _, err := a.master.CreateMajor(c.UserContext(), code, name); err != nil {
		if fromModal(c) {
			return modalFail(c, masterErrMsg(err))
		}
		return a.renderMajorForm(c, &service.Major{Code: code, Name: name}, masterErrMsg(err))
	}
	a.audit(c, "major.create", "", map[string]any{"code": code})
	return createDone(c, paths.Admin+"/jurusan?ok="+url.QueryEscape("Jurusan ditambahkan"))
}

func (a *App) handleMajorEdit(c *fiber.Ctx) error {
	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return fiber.ErrBadRequest
	}
	m, err := a.master.GetMajor(c.UserContext(), id)
	if err != nil {
		if errors.Is(err, service.ErrNotFound) {
			return fiber.ErrNotFound
		}
		return err
	}
	return a.renderMajorForm(c, &m, "")
}

func (a *App) handleMajorUpdate(c *fiber.Ctx) error {
	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return fiber.ErrBadRequest
	}
	code, name := c.FormValue("code"), c.FormValue("name")
	if err := a.master.UpdateMajor(c.UserContext(), id, code, name); err != nil {
		if fromModal(c) {
			return modalFail(c, masterErrMsg(err))
		}
		return a.renderMajorForm(c, &service.Major{ID: id, Code: code, Name: name}, masterErrMsg(err))
	}
	a.audit(c, "major.update", id.String(), map[string]any{"code": code})
	return editDone(c, paths.Admin+"/jurusan", "Jurusan diperbarui")
}

func (a *App) handleMajorDelete(c *fiber.Ctx) error {
	ids := collectIDs(c)
	if err := a.master.DeleteMajors(c.UserContext(), ids); err != nil {
		return err
	}
	a.audit(c, "major.delete", "", map[string]any{"count": len(ids)})
	return c.Redirect(paths.Admin+"/jurusan?ok="+url.QueryEscape("Jurusan dihapus"), fiber.StatusSeeOther)
}

func (a *App) renderMajorForm(c *fiber.Ctx, m *service.Major, errMsg string) error {
	view, groups, can, csrf, ok := a.masterCtx(c, "jurusan")
	if !ok {
		return fiber.ErrUnauthorized
	}
	var fv *web.MajorFormView
	if m != nil {
		fv = &web.MajorFormView{ID: m.ID.String(), Code: m.Code, Name: m.Name}
	}
	if fromModal(c) {
		return modalForm(c, web.MajorEditDialog(fv, csrf))
	}
	c.Set(fiber.HeaderContentType, fiber.MIMETextHTMLCharsetUTF8)
	return renderHTML(c, web.MajorFormPage(view, groups, can, fv, errMsg, "", csrf))
}

func (a *App) handleSubjectList(c *fiber.Ctx) error {
	view, groups, can, csrf, ok := a.masterCtx(c, "matpel")
	if !ok {
		return fiber.ErrUnauthorized
	}
	q := c.Query("q")
	page, _ := strconv.Atoi(c.Query("page", "1"))
	perPage := web.ParsePerPage(c.Query("per"), 25)

	rows, total, err := a.master.Subjects(c.UserContext(), q, page, perPage)
	if err != nil {
		return err
	}
	relOpts, majOpts, guruOpts, err := a.subjectOptions(c, nil)
	if err != nil {
		return err
	}
	relName, majName := optionNames(relOpts), optionNames(majOpts)
	guruName := make(map[string]string, len(guruOpts))
	for _, o := range guruOpts {
		// Label pilihan memuat username dalam kurung; di tabel cukup namanya.
		guruName[o.Value], _, _ = strings.Cut(o.Label, " (")
	}
	out := make([]web.TableRow, 0, len(rows))
	for _, r := range rows {
		relIDs := make([]string, len(r.ReligionIDs))
		for i, id := range r.ReligionIDs {
			relIDs[i] = strconv.Itoa(int(id))
		}
		comps := map[string]templ.Component{}
		if len(r.CorrectorIDs) == 0 {
			comps["correctors"] = web.MissingText("Belum ada")
		}
		out = append(out, web.TableRow{
			ID: r.ID.String(),
			Cells: map[string]string{
				"code":       r.Code,
				"name":       r.Name,
				"religions":  joinNames(relIDs, relName, "Semua"),
				"majors":     joinNames(uuidStrings(r.MajorIDs), majName, "Semua"),
				"correctors": joinNames(uuidStrings(r.CorrectorIDs), guruName, ""),
			},
			Comps: comps,
		})
	}
	cfg := web.TableConfig{
		Title:       "Mata pelajaran",
		BasePath:    paths.Admin + "/matpel",
		CreateURL:   paths.Admin + "/matpel/baru",
		CreatePerm:  "matpel.create",
		CreateTitle: "Tambah matpel",
		Columns: []web.TableColumn{
			{Key: "code", Label: "Kode", Mono: true},
			{Key: "name", Label: "Nama"},
			{Key: "religions", Label: "Agama", Wide: true},
			{Key: "majors", Label: "Jurusan", Wide: true},
			{Key: "correctors", Label: "Korektor"},
		},
		Rows:       out,
		Selectable: true,
		EmptyText:  "Belum ada mata pelajaran",
		EmptyHint:  "Tambahkan satu per satu, atau impor sekaligus dari Excel.",
		Actions: []web.TableAction{
			{Label: "Ubah", Href: paths.Admin + "/matpel/{id}/edit", Perm: "matpel.update", Modal: true},
		},
		BulkActions: []web.TableAction{
			{Label: "Hapus", Method: "delete", Perm: "matpel.delete", Danger: true},
		},
		Query:             q,
		Page:              page,
		PerPage:           perPage,
		PerPageChoice:     true,
		Total:             total,
		Flash:             c.Query("ok"),
		Error:             c.Query("err"),
		CSRF:              csrf,
		SearchPlaceholder: "Cari kode atau nama",
		Uploads: []web.TableUpload{
			{Label: "Impor Excel", Title: "Impor mata pelajaran", URL: paths.Admin + "/matpel/import", Template: paths.Admin + "/matpel/template", Perm: "matpel.create", Accept: ".xlsx"},
		},
	}
	if can("matpel.create") {
		cfg.CreateForm = web.SubjectFields("new", nil, relOpts, majOpts, guruOpts)
	}
	c.Set(fiber.HeaderContentType, fiber.MIMETextHTMLCharsetUTF8)
	return renderHTML(c, web.MasterPage("Matpel", view, groups, can, cfg))
}

func uuidStrings(ids []uuid.UUID) []string {
	out := make([]string, len(ids))
	for i, id := range ids {
		out[i] = id.String()
	}
	return out
}

func optionNames(opts []web.CheckOption) map[string]string {
	m := make(map[string]string, len(opts))
	for _, o := range opts {
		m[o.Value] = o.Label
	}
	return m
}

// joinNames menggabungkan nama dari id; none dipakai bila tidak ada pilihan.
func joinNames(ids []string, names map[string]string, none string) string {
	var out []string
	for _, id := range ids {
		if n := names[id]; n != "" {
			out = append(out, n)
		}
	}
	if len(out) == 0 {
		return none
	}
	return strings.Join(out, ", ")
}

func (a *App) handleSubjectNew(c *fiber.Ctx) error {
	return a.renderSubjectForm(c, nil, "")
}

func (a *App) handleSubjectCreate(c *fiber.Ctx) error {
	in := subjectInputFrom(c)
	if _, err := a.master.CreateSubject(c.UserContext(), in); err != nil {
		if fromModal(c) {
			return modalFail(c, masterErrMsg(err))
		}
		return a.renderSubjectForm(c, subjectViewFrom(in), masterErrMsg(err))
	}
	a.audit(c, "subject.create", "", map[string]any{"code": in.Code})
	return createDone(c, paths.Admin+"/matpel?ok="+url.QueryEscape("Mapel ditambahkan"))
}

func (a *App) handleSubjectEdit(c *fiber.Ctx) error {
	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return fiber.ErrBadRequest
	}
	s, err := a.master.GetSubject(c.UserContext(), id)
	if err != nil {
		if errors.Is(err, service.ErrNotFound) {
			return fiber.ErrNotFound
		}
		return err
	}
	fv := subjectViewFrom(service.SubjectInput{
		Code:         s.Code,
		Name:         s.Name,
		ReligionIDs:  s.ReligionIDs,
		MajorIDs:     s.MajorIDs,
		CorrectorIDs: s.CorrectorIDs,
	})
	fv.ID = s.ID.String()
	return a.renderSubjectForm(c, fv, "")
}

func (a *App) handleSubjectUpdate(c *fiber.Ctx) error {
	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return fiber.ErrBadRequest
	}
	in := subjectInputFrom(c)
	if err := a.master.UpdateSubject(c.UserContext(), id, in); err != nil {
		if fromModal(c) {
			return modalFail(c, masterErrMsg(err))
		}
		v := subjectViewFrom(in)
		v.ID = id.String()
		return a.renderSubjectForm(c, v, masterErrMsg(err))
	}
	a.audit(c, "subject.update", id.String(), map[string]any{"code": in.Code})
	return editDone(c, paths.Admin+"/matpel", "Mapel diperbarui")
}

func (a *App) handleSubjectDelete(c *fiber.Ctx) error {
	ids := collectIDs(c)
	if err := a.master.DeleteSubjects(c.UserContext(), ids); err != nil {
		return err
	}
	a.audit(c, "subject.delete", "", map[string]any{"count": len(ids)})
	return c.Redirect(paths.Admin+"/matpel?ok="+url.QueryEscape("Mapel dihapus"), fiber.StatusSeeOther)
}

func (a *App) renderSubjectForm(c *fiber.Ctx, fv *web.SubjectFormView, errMsg string) error {
	view, groups, can, csrf, ok := a.masterCtx(c, "matpel")
	if !ok {
		return fiber.ErrUnauthorized
	}
	relOpts, majOpts, guruOpts, err := a.subjectOptions(c, fv)
	if err != nil {
		return err
	}
	if fromModal(c) {
		return modalForm(c, web.SubjectEditDialog(fv, relOpts, majOpts, guruOpts, csrf))
	}
	c.Set(fiber.HeaderContentType, fiber.MIMETextHTMLCharsetUTF8)
	return renderHTML(c, web.SubjectFormPage(view, groups, can, fv, relOpts, majOpts, guruOpts, errMsg, csrf))
}

// subjectOptions menyusun pilihan checkbox agama, jurusan, dan korektor.
func (a *App) subjectOptions(c *fiber.Ctx, fv *web.SubjectFormView) (relOpts, majOpts, guruOpts []web.CheckOption, err error) {
	religions, err := a.master.Religions(c.UserContext())
	if err != nil {
		return nil, nil, nil, err
	}
	majors, _, err := a.master.Majors(c.UserContext(), "", 1, 200)
	if err != nil {
		return nil, nil, nil, err
	}
	gurus, err := a.master.Gurus(c.UserContext())
	if err != nil {
		return nil, nil, nil, err
	}

	relOpts = make([]web.CheckOption, 0, len(religions))
	for _, r := range religions {
		relOpts = append(relOpts, web.CheckOption{
			Value:   strconv.Itoa(int(r.ID)),
			Label:   r.Name,
			Checked: fv != nil && containsInt16(fv.ReligionIDs, r.ID),
		})
	}
	majOpts = make([]web.CheckOption, 0, len(majors))
	for _, m := range majors {
		majOpts = append(majOpts, web.CheckOption{
			Value:   m.ID.String(),
			Label:   m.Name,
			Checked: fv != nil && containsString(fv.MajorIDs, m.ID.String()),
		})
	}
	guruOpts = make([]web.CheckOption, 0, len(gurus))
	for _, g := range gurus {
		guruOpts = append(guruOpts, web.CheckOption{
			Value:   g.ID.String(),
			Label:   g.Name + " (" + g.Username + ")",
			Checked: fv != nil && containsString(fv.CorrectorIDs, g.ID.String()),
		})
	}
	return relOpts, majOpts, guruOpts, nil
}

func subjectInputFrom(c *fiber.Ctx) service.SubjectInput {
	in := service.SubjectInput{Code: c.FormValue("code"), Name: c.FormValue("name")}
	c.Request().PostArgs().VisitAll(func(k, v []byte) {
		val := string(v)
		switch string(k) {
		case "religion_ids":
			if n, err := strconv.Atoi(val); err == nil {
				in.ReligionIDs = append(in.ReligionIDs, int16(n)) //nolint:gosec // id kecil
			}
		case "major_ids":
			if id, err := uuid.Parse(val); err == nil {
				in.MajorIDs = append(in.MajorIDs, id)
			}
		case "corrector_ids":
			if id, err := uuid.Parse(val); err == nil {
				in.CorrectorIDs = append(in.CorrectorIDs, id)
			}
		}
	})
	return in
}

func subjectViewFrom(in service.SubjectInput) *web.SubjectFormView {
	v := &web.SubjectFormView{Code: in.Code, Name: in.Name, ReligionIDs: in.ReligionIDs}
	for _, id := range in.MajorIDs {
		v.MajorIDs = append(v.MajorIDs, id.String())
	}
	for _, id := range in.CorrectorIDs {
		v.CorrectorIDs = append(v.CorrectorIDs, id.String())
	}
	return v
}

func containsInt16(list []int16, v int16) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

func containsString(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

func collectIDs(c *fiber.Ctx) []uuid.UUID {
	out := make([]uuid.UUID, 0, 16)
	c.Request().PostArgs().VisitAll(func(k, v []byte) {
		if string(k) != "ids" {
			return
		}
		if id, err := uuid.Parse(string(v)); err == nil {
			out = append(out, id)
		}
	})
	return out
}

func masterErrMsg(err error) string {
	if errors.Is(err, service.ErrValidation) {
		return validationMsg(err)
	}
	return "Gagal menyimpan data"
}

// validationMsg mengambil alasan dari galat validasi service, tanpa awalan
// "input tidak valid".
func validationMsg(err error) string {
	return upperFirst(strings.TrimPrefix(err.Error(), service.ErrValidation.Error()+": "))
}
