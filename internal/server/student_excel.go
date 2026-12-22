package server

import (
	"io"
	"net/url"

	"github.com/gofiber/fiber/v2"

	"nalar/internal/excel"
	"nalar/internal/http/authmw"
	"nalar/internal/importer"
	"nalar/internal/service"
)

// studentImportColumns adalah kolom template import peserta.
var studentImportColumns = []excel.Column{
	{Key: "exam_no", Header: "No Ujian", Required: true, Example: "2025001"},
	{Key: "nama", Header: "Nama", Required: true, Example: "Budi Santoso"},
	{Key: "major", Header: "Kode Jurusan", Example: "IPA"},
	{Key: "agama", Header: "Kode Agama", Example: "islam"},
	{Key: "sesi", Header: "Kode Sesi", Required: true, Example: "1"},
	// Kosong berarti service.DefaultStudentPassword.
	{Key: "password", Header: "Password", Example: service.DefaultStudentPassword},
}

// registerStudentExcelRoutes mendaftarkan route template & export peserta.
func (a *App) registerStudentExcelRoutes(g fiber.Router) {
	g.Get("/template", authmw.RequirePerm("peserta.create"), a.handleStudentTemplate)
	g.Get("/export", authmw.RequirePerm("peserta.view"), a.handleStudentExport)
	g.Post("/import", authmw.RequirePerm("peserta.create"), a.handleStudentImport)
	g.Post("/import/cek", authmw.RequirePerm("peserta.create"), a.handleStudentImportCheck)
	g.Post("/import/mulai", authmw.RequirePerm("peserta.create"), a.handleStudentImportStart)
	g.Get("/import/progres", authmw.RequirePerm("peserta.create"), a.handleStudentImportProgress)
}

// handleStudentImport mengimpor peserta dari berkas Excel.
func (a *App) handleStudentImport(c *fiber.Ctx) error {
	fh, err := c.FormFile("file")
	if err != nil {
		return apiErr(c, fiber.StatusBadRequest, "BAD_REQUEST", "Berkas wajib diunggah")
	}
	f, err := fh.Open()
	if err != nil {
		return apiErr(c, fiber.StatusBadRequest, "BAD_REQUEST", "Berkas tidak dapat dibaca")
	}
	defer func() { _ = f.Close() }()
	data, err := io.ReadAll(io.LimitReader(f, 10<<20))
	if err != nil {
		return apiErr(c, fiber.StatusBadRequest, "BAD_REQUEST", "Berkas tidak dapat dibaca")
	}
	imp := importer.NewStudentImporter(a.students)
	res, err := imp.Import(c.UserContext(), data, studentImportColumns)
	if err != nil {
		a.log.Error("impor peserta gagal", "err", err)
		return apiErr(c, fiber.StatusBadRequest, "IMPORT", "Berkas tidak valid")
	}
	a.audit(c, "peserta.import", "", map[string]any{"created": res.Created, "errors": len(res.Errors)})
	return apiOK(c, fiber.Map{"created": res.Created, "errors": res.Errors, "summary": res.Summary()})
}

func (a *App) handleStudentTemplate(c *fiber.Ctx) error {
	data, err := excel.Template("Peserta", studentImportColumns)
	if err != nil {
		return err
	}
	c.Set(fiber.HeaderContentType, "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	c.Set(fiber.HeaderContentDisposition, `attachment; filename="template-peserta.xlsx"`)
	return c.Send(data)
}

func (a *App) handleStudentExport(c *fiber.Ctx) error {
	f := studentFilterFromQuery(c)
	var students []service.Student
	for page := 1; ; page++ {
		batch, _, err := a.students.List(c.UserContext(), f, page, 200)
		if err != nil {
			return err
		}
		students = append(students, batch...)
		if len(batch) < 200 {
			break
		}
	}
	rows := make([][]string, 0, len(students))
	for _, s := range students {
		status := "Nonaktif"
		if s.IsActive {
			status = "Aktif"
		}
		rows = append(rows, []string{s.ExamNo, s.Name, s.MajorName, s.ReligionName, s.SessionName, status})
	}
	data, err := excel.Export("Peserta", []string{"No Ujian", "Nama", "Jurusan", "Agama", "Sesi", "Status"}, rows)
	if err != nil {
		return err
	}
	a.audit(c, "student.export", "", map[string]any{"count": len(rows)})
	c.Set(fiber.HeaderContentType, "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	c.Set(fiber.HeaderContentDisposition, `attachment; filename="`+url.PathEscape("peserta.xlsx")+`"`)
	return c.Send(data)
}
