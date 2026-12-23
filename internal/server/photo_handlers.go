package server

import (
	"archive/zip"
	"bytes"
	"errors"
	"fmt"
	"io"
	"nalar/internal/paths"
	"net/url"
	"path"
	"strings"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"

	"nalar/internal/http/authmw"
	"nalar/internal/service"
	"nalar/internal/storage"
	"nalar/internal/web"
)

const maxPhotoZipBytes = 100 << 20

// registerPhotoRoutes mendaftarkan route foto peserta.
func (a *App) registerPhotoRoutes(admin fiber.Router) {
	g := admin.Group("/peserta", authmw.RequirePerm("peserta.view"))
	g.Get("/foto/:id", a.handleStudentPhoto)
	g.Get("/foto-upload", authmw.RequirePerm("peserta.update"), a.handlePhotoUploadForm)
	g.Post("/foto-upload", authmw.RequirePerm("peserta.update"), a.handlePhotoUpload)
}

func (a *App) handleStudentPhoto(c *fiber.Ctx) error {
	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return fiber.ErrBadRequest
	}
	st, err := a.students.Get(c.UserContext(), id)
	if err != nil {
		if errors.Is(err, service.ErrNotFound) {
			return fiber.ErrNotFound
		}
		return err
	}
	if st.PhotoPath == "" {
		return fiber.ErrNotFound
	}
	rc, err := a.store.Get(c.UserContext(), st.PhotoPath)
	if err != nil {
		if errors.Is(err, storage.ErrNotFound) {
			return fiber.ErrNotFound
		}
		return err
	}
	defer rc.Close()
	data, err := io.ReadAll(io.LimitReader(rc, 8<<20))
	if err != nil {
		return err
	}
	ct := "image/jpeg"
	if strings.HasSuffix(strings.ToLower(st.PhotoPath), ".png") {
		ct = "image/png"
	}
	c.Set(fiber.HeaderContentType, ct)
	c.Set(fiber.HeaderCacheControl, "private, max-age=300")
	return c.Send(data)
}

func (a *App) handlePhotoUploadForm(c *fiber.Ctx) error {
	view, groups, can, csrf, ok := a.masterCtx(c, "peserta")
	if !ok {
		return fiber.ErrUnauthorized
	}
	c.Set(fiber.HeaderContentType, fiber.MIMETextHTMLCharsetUTF8)
	return renderHTML(c, web.PhotoUploadPage(view, groups, can, c.Query("ok"), c.Query("err"), csrf))
}

func (a *App) handlePhotoUpload(c *fiber.Ctx) error {
	fh, err := c.FormFile("file")
	if err != nil {
		return photoFail(c, "File zip wajib dipilih")
	}
	if fh.Size > maxPhotoZipBytes {
		return photoFail(c, "Ukuran zip melebihi 100 MB")
	}
	f, err := fh.Open()
	if err != nil {
		return err
	}
	defer f.Close()
	raw, err := io.ReadAll(io.LimitReader(f, maxPhotoZipBytes))
	if err != nil {
		return err
	}
	zr, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		return photoFail(c, "File bukan zip yang valid")
	}

	okCount, skipCount := 0, 0
	var errs []string
	for _, zf := range zr.File {
		if zf.FileInfo().IsDir() {
			continue
		}
		base := path.Base(zf.Name)
		ext := strings.ToLower(path.Ext(base))
		if ext != ".jpg" && ext != ".jpeg" && ext != ".png" {
			skipCount++
			continue
		}
		examNo := strings.TrimSuffix(base, path.Ext(base))
		ids, err := a.students.IDsByExamNo(c.UserContext(), []string{examNo})
		if err != nil {
			return err
		}
		if len(ids) == 0 {
			errs = append(errs, base+": nomor ujian tidak ditemukan")
			continue
		}
		rc, err := zf.Open()
		if err != nil {
			errs = append(errs, base+": gagal dibaca")
			continue
		}
		data, err := io.ReadAll(io.LimitReader(rc, 8<<20))
		_ = rc.Close()
		if err != nil {
			errs = append(errs, base+": gagal dibaca")
			continue
		}
		key := "students/" + ids[0].String() + ext
		ct := "image/jpeg"
		if ext == ".png" {
			ct = "image/png"
		}
		if err := a.store.Put(c.UserContext(), key, bytes.NewReader(data), int64(len(data)), ct); err != nil {
			errs = append(errs, base+": gagal simpan")
			continue
		}
		if err := a.students.SetPhoto(c.UserContext(), ids[0], key); err != nil {
			errs = append(errs, base+": gagal update data")
			continue
		}
		okCount++
	}
	a.audit(c, "student.photo_upload", "", map[string]any{"ok": okCount, "skip": skipCount, "err": len(errs)})

	msg := fmt.Sprintf("Upload selesai: %d foto tersimpan, %d dilewati, %d gagal", okCount, skipCount, len(errs))
	if fromModal(c) {
		return c.JSON(fiber.Map{"ok": true, "summary": msg, "detail": strings.Join(errs, "\n")})
	}
	if len(errs) > 0 {
		msg += ". " + strings.Join(errs[:min(len(errs), 5)], "; ")
	}
	return c.Redirect(paths.Admin+"/peserta/foto-upload?ok="+url.QueryEscape(msg), fiber.StatusSeeOther)
}

// photoFail melaporkan galat unggah foto: JSON untuk dialog, redirect untuk halaman cadangan.
func photoFail(c *fiber.Ctx, msg string) error {
	if fromModal(c) {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"ok": false, "error": msg})
	}
	return c.Redirect(paths.Admin+"/peserta/foto-upload?err="+url.QueryEscape(msg), fiber.StatusSeeOther)
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
