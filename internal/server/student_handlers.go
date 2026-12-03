package server

import (
	"errors"
	"nalar/internal/paths"
	"net/url"
	"strconv"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"

	"nalar/internal/http/authmw"
	"nalar/internal/service"
	"nalar/internal/web"
)

func (a *App) registerStudentRoutes(admin fiber.Router) {
	g := admin.Group("/peserta", authmw.RequirePerm("peserta.view"))
	g.Get("/", a.handleStudentList)
	g.Get("/baru", authmw.RequirePerm("peserta.create"), a.handleStudentNew)
	g.Post("/baru", authmw.RequirePerm("peserta.create"), a.handleStudentCreate)
	g.Get("/:id/edit", authmw.RequirePerm("peserta.update"), a.handleStudentEdit)
	g.Post("/:id/edit", authmw.RequirePerm("peserta.update"), a.handleStudentUpdate)
	g.Post("/hapus", authmw.RequirePerm("peserta.delete"), a.handleStudentDelete)
	g.Post("/aktif", authmw.RequirePerm("peserta.update"), a.handleStudentActivate)
	g.Post("/nonaktif", authmw.RequirePerm("peserta.update"), a.handleStudentDeactivate)
	g.Post("/regenerate", authmw.RequirePerm("peserta.update"), a.handleStudentRegenerate)
	a.registerStudentExcelRoutes(g)
}

func (a *App) handleStudentList(c *fiber.Ctx) error {
	view, groups, can, csrf, ok := a.masterCtx(c, "peserta")
	if !ok {
		return fiber.ErrUnauthorized
	}
	f := studentFilterFromQuery(c)
	q := f.Q
	page, _ := strconv.Atoi(c.Query("page", "1"))
	perPage := web.ParsePerPage(c.Query("per"), 25)

	rows, total, err := a.students.List(c.UserContext(), f, page, perPage)
	if err != nil {
		return err
	}
	out := make([]web.TableRow, 0, len(rows))
	for _, r := range rows {
		status := "Nonaktif"
		if r.IsActive {
			status = "Aktif"
		}
		out = append(out, web.TableRow{
			ID: r.ID.String(),
			Cells: map[string]string{
				"exam_no":  r.ExamNo,
				"name":     r.Name,
				"major":    r.MajorName,
				"religion": r.ReligionName,
				"session":  r.SessionName,
				"status":   status,
			},
			Badge: map[string]string{"status": status},
		})
	}
	cfg := web.TableConfig{
		Title:       "Peserta",
		BasePath:    paths.Admin + "/peserta",
		CreateURL:   paths.Admin + "/peserta/baru",
		CreatePerm:  "peserta.create",
		CreateTitle: "Tambah peserta",
		Columns: []web.TableColumn{
			{Key: "exam_no", Label: "No Ujian", Mono: true, Nowrap: true},
			{Key: "name", Label: "Nama"},
			{Key: "major", Label: "Jurusan"},
			{Key: "religion", Label: "Agama"},
			{Key: "session", Label: "Sesi", Nowrap: true},
			{Key: "status", Label: "Status", Align: "center"},
		},
		Rows:       out,
		Selectable: true,
		Actions: []web.TableAction{
			{Label: "Ubah", Href: paths.Admin + "/peserta/{id}/edit", Perm: "peserta.update", Modal: true},
		},
		BulkActions: []web.TableAction{
			{Label: "Aktifkan", Method: "post", Href: paths.Admin + "/peserta/aktif", Perm: "peserta.update"},
			{Label: "Nonaktifkan", Method: "post", Href: paths.Admin + "/peserta/nonaktif", Perm: "peserta.update",
				Confirm: "Nonaktifkan peserta terpilih? Peserta ini tidak bisa login sampai diaktifkan lagi."},
			{Label: "Buat password baru (.xlsx)", Method: "post", Href: paths.Admin + "/peserta/regenerate", Perm: "peserta.update",
				Confirm: "Buat password baru untuk peserta terpilih? Password lama dan kartu yang sudah dicetak tidak berlaku lagi."},
			{Label: "Hapus terpilih", Method: "delete", Perm: "peserta.delete", Danger: true},
		},
		Query:             q,
		Page:              page,
		PerPage:           perPage,
		PerPageChoice:     true,
		Total:             total,
		Flash:             a.takeFlash(c, c.Query("ok")),
		Error:             c.Query("err"),
		CSRF:              csrf,
		SearchPlaceholder: "Cari no ujian atau nama",
		Links: []web.TableAction{
			{Label: "Export Excel", Href: paths.Admin + "/peserta/export?" + url.Values{"q": {q}, "major_id": {f.MajorID}, "group_id": {f.GroupID}, "room_id": {f.RoomID}, "event_id": {f.EventID}, "session_id": {f.SessionID}}.Encode(), Perm: "peserta.view"},
		},
		Uploads: []web.TableUpload{
			{Label: "Upload foto", Title: "Upload foto peserta", URL: paths.Admin + "/peserta/foto-upload", Perm: "peserta.update", Accept: ".zip", Dialog: true, Submit: "Upload",
				Note: "Berkas .zip berisi foto jpg, jpeg, atau png, maksimal 100 MB. Nama tiap foto sama dengan no ujian, mis. 2024001.jpg."},
			{Label: "Import Excel", Title: "Import peserta", URL: paths.Admin + "/peserta/import", Template: paths.Admin + "/peserta/template", Perm: "peserta.create", Accept: ".xlsx", Note: "No Ujian, Nama, dan Kode Sesi wajib diisi. No Ujian harus unik; Kode Sesi sesuai Master > Sesi.", Staged: true},
		},
		Filters: []web.TableFilter{
			{Name: "major_id", Label: "jurusan", Value: f.MajorID, Options: a.majorFilterOpts(c)},
			{Name: "group_id", Label: "group", Value: f.GroupID, Options: a.groupFilterOpts(c)},
			{Name: "event_id", Label: "event", Value: f.EventID, Options: a.eventFilterOpts(c)},
			{Name: "room_id", Label: "ruang", Value: f.RoomID, Options: a.roomFilterOpts(c, f.EventID)},
			{Name: "session_id", Label: "sesi", Value: f.SessionID, Options: a.sessionFilterOpts(c)},
		},
	}
	if can("peserta.create") {
		majOpts, relOpts, err := a.studentOptions(c, nil)
		if err != nil {
			return err
		}
		cfg.CreateForm = web.StudentFields("new", nil, majOpts, relOpts, a.sessionOptions(c, ""))
	}
	c.Set(fiber.HeaderContentType, fiber.MIMETextHTMLCharsetUTF8)
	return renderHTML(c, web.MasterPage("Peserta", view, groups, can, cfg))
}

func (a *App) handleStudentNew(c *fiber.Ctx) error {
	return a.renderStudentForm(c, nil, "")
}

func (a *App) handleStudentCreate(c *fiber.Ctx) error {
	in := studentInputFrom(c)
	_, plain, err := a.students.Create(c.UserContext(), in)
	if err != nil {
		if fromModal(c) {
			return modalFail(c, masterErrMsg(err))
		}
		return a.renderStudentForm(c, studentViewFrom(in), masterErrMsg(err))
	}
	a.audit(c, "student.create", "", map[string]any{"exam_no": in.ExamNo})
	a.setFlash(c, "Peserta ditambahkan. Password: "+plain)
	return createDone(c, paths.Admin+"/peserta")
}

func (a *App) handleStudentEdit(c *fiber.Ctx) error {
	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return fiber.ErrBadRequest
	}
	s, err := a.students.Get(c.UserContext(), id)
	if err != nil {
		if errors.Is(err, service.ErrNotFound) {
			return fiber.ErrNotFound
		}
		return err
	}
	return a.renderStudentForm(c, &web.StudentFormView{
		ID:         s.ID.String(),
		ExamNo:     s.ExamNo,
		Name:       s.Name,
		MajorID:    s.MajorID,
		ReligionID: s.ReligionID,
		IsActive:   s.IsActive,
		SessionID:  s.SessionID,
	}, "")
}

func (a *App) handleStudentUpdate(c *fiber.Ctx) error {
	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return fiber.ErrBadRequest
	}
	in := studentInputFrom(c)
	if err := a.students.Update(c.UserContext(), id, in); err != nil {
		if fromModal(c) {
			return modalFail(c, masterErrMsg(err))
		}
		v := studentViewFrom(in)
		v.ID = id.String()
		return a.renderStudentForm(c, v, masterErrMsg(err))
	}
	a.audit(c, "student.update", id.String(), map[string]any{"exam_no": in.ExamNo})
	return editDone(c, paths.Admin+"/peserta", "Peserta diperbarui")
}

func (a *App) handleStudentDelete(c *fiber.Ctx) error {
	ids := collectIDs(c)
	if err := a.students.Delete(c.UserContext(), ids); err != nil {
		return err
	}
	a.audit(c, "student.delete", "", map[string]any{"count": len(ids)})
	return c.Redirect(paths.Admin+"/peserta?ok="+url.QueryEscape("Peserta dihapus"), fiber.StatusSeeOther)
}

func (a *App) handleStudentActivate(c *fiber.Ctx) error {
	return a.setStudentsActive(c, true)
}

func (a *App) handleStudentDeactivate(c *fiber.Ctx) error {
	return a.setStudentsActive(c, false)
}

func (a *App) setStudentsActive(c *fiber.Ctx, active bool) error {
	ids := collectIDs(c)
	if err := a.students.SetActive(c.UserContext(), ids, active); err != nil {
		return err
	}
	msg := "Peserta dinonaktifkan"
	if active {
		msg = "Peserta diaktifkan"
	}
	a.audit(c, "student.set_active", "", map[string]any{"count": len(ids), "active": active})
	return c.Redirect(paths.Admin+"/peserta?ok="+url.QueryEscape(msg), fiber.StatusSeeOther)
}

// handleStudentRegenerate membuat password baru untuk peserta terpilih dan
// langsung mengunduhkan daftarnya (No Ujian, Nama, Password) sebagai xlsx.
// Password tidak disimpan dalam bentuk terbaca, jadi berkas ini satu-satunya
// salinan.
func (a *App) handleStudentRegenerate(c *fiber.Ctx) error {
	ids := collectIDs(c)
	if len(ids) == 0 {
		return c.Redirect(paths.Admin+"/peserta?err="+url.QueryEscape("Pilih peserta yang passwordnya mau dibuat ulang."), fiber.StatusSeeOther)
	}
	creds, err := a.students.RegeneratePasswords(c.UserContext(), ids)
	if err != nil {
		return err
	}
	a.audit(c, "student.regenerate_password", "", map[string]any{"count": len(creds)})
	return sendCredentials(c, creds, "password-peserta")
}

func (a *App) renderStudentForm(c *fiber.Ctx, s *web.StudentFormView, errMsg string) error {
	view, groups, can, csrf, ok := a.masterCtx(c, "peserta")
	if !ok {
		return fiber.ErrUnauthorized
	}
	majOpts, relOpts, err := a.studentOptions(c, s)
	if err != nil {
		return err
	}
	sel := ""
	if s != nil {
		sel = s.SessionID
	}
	sessOpts := a.sessionOptions(c, sel)
	if fromModal(c) {
		return modalForm(c, web.StudentEditDialog(s, majOpts, relOpts, sessOpts, csrf))
	}
	c.Set(fiber.HeaderContentType, fiber.MIMETextHTMLCharsetUTF8)
	return renderHTML(c, web.StudentFormPage(view, groups, can, s, majOpts, relOpts, sessOpts, errMsg, csrf))
}

// studentOptions menyusun pilihan dropdown jurusan dan agama.
func (a *App) studentOptions(c *fiber.Ctx, s *web.StudentFormView) (majOpts, relOpts []web.SelectOption, err error) {
	majors, _, err := a.master.Majors(c.UserContext(), "", 1, 200)
	if err != nil {
		return nil, nil, err
	}
	religions, err := a.master.Religions(c.UserContext())
	if err != nil {
		return nil, nil, err
	}
	majOpts = make([]web.SelectOption, 0, len(majors))
	for _, m := range majors {
		majOpts = append(majOpts, web.SelectOption{
			Value:    m.ID.String(),
			Label:    m.Name,
			Selected: s != nil && s.MajorID == m.ID.String(),
		})
	}
	relOpts = make([]web.SelectOption, 0, len(religions))
	for _, r := range religions {
		relOpts = append(relOpts, web.SelectOption{
			Value:    strconv.Itoa(int(r.ID)),
			Label:    r.Name,
			Selected: s != nil && s.ReligionID == r.ID,
		})
	}
	return majOpts, relOpts, nil
}

func studentInputFrom(c *fiber.Ctx) service.StudentInput {
	in := service.StudentInput{
		ExamNo:    c.FormValue("exam_no"),
		Name:      c.FormValue("name"),
		MajorID:   c.FormValue("major_id"),
		Password:  c.FormValue("password"),
		IsActive:  c.FormValue("is_active") == "1",
		SessionID: c.FormValue("session_id"),
	}
	if n, err := strconv.Atoi(c.FormValue("religion_id")); err == nil {
		in.ReligionID = int16(n) //nolint:gosec // id kecil
	}
	return in
}

func studentViewFrom(in service.StudentInput) *web.StudentFormView {
	return &web.StudentFormView{
		ExamNo:     in.ExamNo,
		Name:       in.Name,
		MajorID:    in.MajorID,
		ReligionID: in.ReligionID,
		IsActive:   in.IsActive,
		SessionID:  in.SessionID,
	}
}
