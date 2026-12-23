package server

import (
	"fmt"
	"io"
	"strings"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"

	"nalar/internal/excel"
	"nalar/internal/http/authmw"
	"nalar/internal/service"
)

// groupImportColumns adalah kolom template import group dan anggota.
var groupImportColumns = []excel.Column{
	{Key: "group", Header: "Group", Required: true, Example: "XII IPA 1"},
	{Key: "parent", Header: "Induk", Example: "Kelas XII"},
	{Key: "exam_no", Header: "No Ujian Anggota", Example: "2025001"},
}

// subjectImportColumns adalah kolom template import mapel.
var subjectImportColumns = []excel.Column{
	{Key: "code", Header: "Kode", Required: true, Example: "MTK"},
	{Key: "name", Header: "Nama", Required: true, Example: "Matematika"},
	{Key: "religions", Header: "Kode Agama (pisah koma)", Width: 26, Example: ""},
	{Key: "majors", Header: "Kode Jurusan (pisah koma)", Width: 26, Example: "IPA"},
	{Key: "correctors", Header: "Username Pengoreksi (pisah koma)", Width: 32, Example: "guru1"},
}

func (a *App) registerMasterExcelRoutes(admin fiber.Router) {
	admin.Get("/group/template", authmw.RequirePerm("group.create"), a.handleGroupTemplate)
	admin.Post("/group/import", authmw.RequirePerm("group.create"), a.handleGroupImport)
	admin.Get("/matpel/template", authmw.RequirePerm("matpel.create"), a.handleSubjectTemplate)
	admin.Post("/matpel/import", authmw.RequirePerm("matpel.create"), a.handleSubjectImport)
}

func sendXLSX(c *fiber.Ctx, name string, data []byte) error {
	c.Set(fiber.HeaderContentType, "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	c.Set(fiber.HeaderContentDisposition, `attachment; filename="`+name+`"`)
	return c.Send(data)
}

// readImportFile membaca berkas Excel dari field "file" lalu mem-parse kolom.
func readImportFile(c *fiber.Ctx, cols []excel.Column) (*excel.Report, error) {
	fh, err := c.FormFile("file")
	if err != nil {
		return nil, fmt.Errorf("Berkas wajib diunggah")
	}
	if fh.Size > maxImportBytes {
		return nil, fmt.Errorf("Ukuran file maksimal 5 MB")
	}
	f, err := fh.Open()
	if err != nil {
		return nil, fmt.Errorf("Berkas tidak dapat dibaca")
	}
	defer func() { _ = f.Close() }()
	data, err := io.ReadAll(io.LimitReader(f, maxImportBytes))
	if err != nil {
		return nil, fmt.Errorf("Berkas tidak dapat dibaca")
	}
	rep, err := excel.ParseBytes(data, cols)
	if err != nil {
		return nil, fmt.Errorf("Berkas Excel tidak valid")
	}
	return rep, nil
}

func (a *App) handleGroupTemplate(c *fiber.Ctx) error {
	data, err := excel.Template("Group", groupImportColumns)
	if err != nil {
		return err
	}
	return sendXLSX(c, "template-group.xlsx", data)
}

func (a *App) handleSubjectTemplate(c *fiber.Ctx) error {
	data, err := excel.Template("Mapel", subjectImportColumns)
	if err != nil {
		return err
	}
	return sendXLSX(c, "template-mapel.xlsx", data)
}

// handleGroupImport membuat group (dan induknya) bila belum ada, lalu
// menambahkan peserta berdasarkan No Ujian sebagai anggota.
func (a *App) handleGroupImport(c *fiber.Ctx) error {
	rep, err := readImportFile(c, groupImportColumns)
	if err != nil {
		return apiErr(c, fiber.StatusBadRequest, "IMPORT", err.Error())
	}
	ctx := c.UserContext()
	existing, err := a.master.Groups(ctx)
	if err != nil {
		return err
	}
	byName := make(map[string]uuid.UUID, len(existing))
	for _, g := range existing {
		k := strings.ToLower(strings.TrimSpace(g.Name))
		if _, ok := byName[k]; !ok {
			byName[k] = g.ID
		}
	}
	errs := append([]excel.RowError{}, rep.Errors...)
	created, members := 0, 0
	ensure := func(name, parent string) (uuid.UUID, error) {
		k := strings.ToLower(name)
		if id, ok := byName[k]; ok {
			return id, nil
		}
		id, err := a.master.CreateGroup(ctx, parent, name)
		if err != nil {
			return uuid.Nil, err
		}
		byName[k] = id
		created++
		return id, nil
	}
	for _, r := range rep.Rows {
		parentID := ""
		if p := r.Get("parent"); p != "" {
			pid, err := ensure(p, "")
			if err != nil {
				errs = append(errs, excel.RowError{Row: r.Number, Message: masterErrMsg(err)})
				continue
			}
			parentID = pid.String()
		}
		gid, err := ensure(r.Get("group"), parentID)
		if err != nil {
			errs = append(errs, excel.RowError{Row: r.Number, Message: masterErrMsg(err)})
			continue
		}
		no := r.Get("exam_no")
		if no == "" {
			continue
		}
		ids, err := a.students.IDsByExamNo(ctx, []string{no})
		if err != nil {
			return err
		}
		if len(ids) == 0 {
			errs = append(errs, excel.RowError{Row: r.Number, Message: "nomor ujian " + no + " tidak ditemukan"})
			continue
		}
		if err := a.master.AddGroupMembers(ctx, gid, ids); err != nil {
			errs = append(errs, excel.RowError{Row: r.Number, Message: "gagal menambah anggota"})
			continue
		}
		members++
	}
	a.audit(c, "group.import", "", map[string]any{"created": created, "members": members, "errors": len(errs)})
	return apiOK(c, fiber.Map{
		"summary": fmt.Sprintf("Import selesai: %d group baru, %d anggota ditambahkan, %d baris gagal.", created, members, len(errs)),
		"errors":  errs,
	})
}

// handleSubjectImport membuat mapel baru atau memperbarui mapel dengan kode sama.
func (a *App) handleSubjectImport(c *fiber.Ctx) error {
	rep, err := readImportFile(c, subjectImportColumns)
	if err != nil {
		return apiErr(c, fiber.StatusBadRequest, "IMPORT", err.Error())
	}
	ctx := c.UserContext()
	byCode := map[string]uuid.UUID{}
	for page := 1; ; page++ {
		rows, _, err := a.master.Subjects(ctx, "", page, 200)
		if err != nil {
			return err
		}
		for _, s := range rows {
			byCode[strings.ToUpper(s.Code)] = s.ID
		}
		if len(rows) < 200 {
			break
		}
	}
	majors, err := a.students.MajorLookup(ctx)
	if err != nil {
		return err
	}
	religions, err := a.students.ReligionLookup(ctx)
	if err != nil {
		return err
	}
	gurus, err := a.master.Gurus(ctx)
	if err != nil {
		return err
	}
	guruBy := make(map[string]uuid.UUID, len(gurus))
	for _, g := range gurus {
		guruBy[strings.ToLower(g.Username)] = g.ID
	}

	errs := append([]excel.RowError{}, rep.Errors...)
	created, updated := 0, 0
	for _, r := range rep.Rows {
		in := service.SubjectInput{Code: r.Get("code"), Name: r.Get("name")}
		var bad []string
		for _, v := range splitList(r.Get("religions")) {
			if id, ok := religions[strings.ToUpper(v)]; ok {
				in.ReligionIDs = append(in.ReligionIDs, id)
			} else {
				bad = append(bad, "agama "+v)
			}
		}
		for _, v := range splitList(r.Get("majors")) {
			if id, ok := majors[strings.ToUpper(v)]; ok {
				in.MajorIDs = append(in.MajorIDs, uuid.MustParse(id))
			} else {
				bad = append(bad, "jurusan "+v)
			}
		}
		for _, v := range splitList(r.Get("correctors")) {
			if id, ok := guruBy[strings.ToLower(v)]; ok {
				in.CorrectorIDs = append(in.CorrectorIDs, id)
			} else {
				bad = append(bad, "pengoreksi "+v)
			}
		}
		if len(bad) > 0 {
			errs = append(errs, excel.RowError{Row: r.Number, Message: "tidak dikenal: " + strings.Join(bad, ", ")})
			continue
		}
		if id, ok := byCode[strings.ToUpper(in.Code)]; ok {
			if err := a.master.UpdateSubject(ctx, id, in); err != nil {
				errs = append(errs, excel.RowError{Row: r.Number, Message: masterErrMsg(err)})
				continue
			}
			updated++
			continue
		}
		id, err := a.master.CreateSubject(ctx, in)
		if err != nil {
			errs = append(errs, excel.RowError{Row: r.Number, Message: masterErrMsg(err)})
			continue
		}
		byCode[strings.ToUpper(in.Code)] = id
		created++
	}
	a.audit(c, "matpel.import", "", map[string]any{"created": created, "updated": updated, "errors": len(errs)})
	return apiOK(c, fiber.Map{
		"summary": fmt.Sprintf("Import selesai: %d mapel baru, %d diperbarui, %d baris gagal.", created, updated, len(errs)),
		"errors":  errs,
	})
}

// splitList memecah daftar dipisah koma/titik koma, membuang yang kosong
// dan duplikat.
func splitList(s string) []string {
	seen := map[string]bool{}
	var out []string
	for _, p := range strings.FieldsFunc(s, func(r rune) bool { return r == ',' || r == ';' }) {
		p = strings.TrimSpace(p)
		k := strings.ToLower(p)
		if p == "" || seen[k] {
			continue
		}
		seen[k] = true
		out = append(out, p)
	}
	return out
}
