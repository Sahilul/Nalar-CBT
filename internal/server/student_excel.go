package server

import (
	"context"
	"io"
	"net/url"
	"time"

	"github.com/gofiber/fiber/v2"

	"nalar/internal/excel"
	"nalar/internal/http/authmw"
	"nalar/internal/importer"
	"nalar/internal/paths"
	"nalar/internal/service"
)

// studentImportColumns adalah kolom template import peserta.
var studentImportColumns = []excel.Column{
	{Key: "exam_no", Header: "No Ujian", Required: true, Example: "2025001"},
	{Key: "nama", Header: "Nama", Required: true, Example: "Budi Santoso"},
	{Key: "major", Header: "Kode Jurusan", Example: "IPA"},
	{Key: "agama", Header: "Kode Agama", Example: "islam"},
	{Key: "sesi", Header: "Kode Sesi", Required: true, Example: "1"},
	// Tanpa contoh password: kosong berarti dibuat sistem, dan daftar
	// password yang dibuat bisa diunduh setelah import.
	{Key: "password", Header: "Password"},
}

// registerStudentExcelRoutes mendaftarkan route template & export peserta.
func (a *App) registerStudentExcelRoutes(g fiber.Router) {
	g.Get("/template", authmw.RequirePerm("peserta.create"), a.handleStudentTemplate)
	g.Get("/export", authmw.RequirePerm("peserta.view"), a.handleStudentExport)
	g.Post("/import", authmw.RequirePerm("peserta.create"), a.handleStudentImport)
	g.Post("/import/cek", authmw.RequirePerm("peserta.create"), a.handleStudentImportCheck)
	g.Post("/import/mulai", authmw.RequirePerm("peserta.create"), a.handleStudentImportStart)
	g.Get("/import/progres", authmw.RequirePerm("peserta.create"), a.handleStudentImportProgress)
	g.Get("/import/password", authmw.RequirePerm("peserta.create"), a.handleStudentImportPasswords)
}

// credentialHeaders adalah kolom berkas daftar password peserta.
var credentialHeaders = []string{"No Ujian", "Nama", "Password"}

// credentialXLSX membuat berkas xlsx daftar password peserta.
func credentialXLSX(creds []service.StudentCredential) ([]byte, error) {
	rows := make([][]string, 0, len(creds))
	for _, cr := range creds {
		rows = append(rows, []string{cr.ExamNo, cr.Name, cr.Password})
	}
	return excel.Export("Password", credentialHeaders, rows)
}

// sendCredentials mengirim daftar password sebagai unduhan xlsx.
func sendCredentials(c *fiber.Ctx, creds []service.StudentCredential, base string) error {
	data, err := credentialXLSX(creds)
	if err != nil {
		return err
	}
	return sendPasswordFile(c, data, base)
}

func sendPasswordFile(c *fiber.Ctx, data []byte, base string) error {
	c.Set(fiber.HeaderContentType, "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	c.Set(fiber.HeaderContentDisposition, `attachment; filename="`+base+"-"+time.Now().Format("20060102-150405")+`.xlsx"`)
	c.Set(fiber.HeaderCacheControl, "no-store")
	return c.Send(data)
}

// stashCredentials menyimpan xlsx password hasil import di Redis untuk
// diunduh sekali lewat /peserta/import/password?job=<token>.
func (a *App) stashCredentials(ctx context.Context, key string, creds []service.StudentCredential) error {
	data, err := credentialXLSX(creds)
	if err != nil {
		return err
	}
	return a.rdb.Set(ctx, key, data, impFileTTL).Err()
}

// handleStudentImportPasswords mengunduh daftar password yang dibuat sistem
// saat import. Berkas dihapus setelah diunduh (sekali unduh).
func (a *App) handleStudentImportPasswords(c *fiber.Ctx) error {
	token := c.Query("job")
	if token == "" {
		return fiber.ErrNotFound
	}
	data, err := a.rdb.GetDel(c.UserContext(), impKey(c, "pw", token)).Bytes()
	if err != nil {
		return fiber.NewError(fiber.StatusGone, "daftar password sudah diunduh atau kedaluwarsa. Buat password baru lewat menu Peserta bila perlu")
	}
	a.audit(c, "peserta.import.password", "", nil)
	return sendPasswordFile(c, data, "password-peserta-import")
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
	out := fiber.Map{"created": res.Created, "errors": res.Errors, "summary": res.Summary()}
	if len(res.Credentials) > 0 {
		token := newImportToken()
		if err := a.stashCredentials(c.UserContext(), impKey(c, "pw", token), res.Credentials); err != nil {
			return err
		}
		out["passwords"] = len(res.Credentials)
		out["password_url"] = paths.Admin + "/peserta/import/password?job=" + token
	}
	return apiOK(c, out)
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
