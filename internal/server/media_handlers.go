package server

import (
	"errors"
	"io"
	"nalar/internal/paths"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"

	"nalar/internal/http/authmw"
	"nalar/internal/service"
)

// maxMediaUploadBytes adalah batas keras body upload media (video 200MB + margin).
const maxMediaUploadBytes = 220 << 20

// registerMediaRoutes: halaman Media dihapus (2026-12-03). Yang tersisa
// dipakai soal: berkas gambar/audio dan pemilih media di editor soal
// (daftar + unggah).
func (a *App) registerMediaRoutes(admin fiber.Router) {
	g := admin.Group("/media", authmw.RequirePerm("media.view"))
	g.Post("/upload.json", authmw.RequirePerm("media.upload"), a.handleMediaUploadJSON)
	g.Get("/pick.json", a.handleMediaPickJSON)
	g.Get("/:id/file", a.handleMediaFile)
}

func (a *App) handleMediaFile(c *fiber.Ctx) error {
	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return fiber.NewError(fiber.StatusNotFound, "media tidak ditemukan")
	}
	rc, m, err := a.media.Open(c.UserContext(), id)
	if err != nil {
		return fiber.NewError(fiber.StatusNotFound, "media tidak ditemukan")
	}
	defer rc.Close()
	data, err := io.ReadAll(rc)
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError, "gagal membaca media")
	}
	c.Set(fiber.HeaderContentType, m.Mime)
	c.Set(fiber.HeaderCacheControl, "private, max-age=300")
	c.Set(fiber.HeaderContentDisposition, "inline; filename=\""+url.PathEscape(m.Name)+"\"")
	return c.Send(data)
}

func mediaErrMsg(err error) string {
	switch {
	case errors.Is(err, service.ErrMediaTooLarge):
		return "Ukuran berkas melebihi batas."
	case errors.Is(err, service.ErrMediaType):
		return "Tipe berkas tidak diizinkan."
	case errors.Is(err, service.ErrFolderNotEmpty):
		return "Folder masih berisi berkas."
	case errors.Is(err, service.ErrValidation):
		return strings.TrimPrefix(err.Error(), service.ErrValidation.Error()+": ")
	case errors.Is(err, service.ErrNotFound):
		return "Data tidak ditemukan."
	}
	return "Terjadi kesalahan: " + err.Error()
}

// sniffMime menebak MIME dari 512 byte pertama.
func sniffMime(r io.Reader) string {
	buf := make([]byte, 512)
	n, err := r.Read(buf)
	if err != nil && n == 0 {
		return "application/octet-stream"
	}
	return http.DetectContentType(buf[:n])
}

// handlePesertaMedia menyajikan media soal untuk peserta yang sedang login ujian.
func (a *App) handlePesertaMedia(c *fiber.Ctx) error {
	if _, ok := a.pesertaFromCookie(c); !ok {
		return fiber.NewError(fiber.StatusUnauthorized, "silakan login")
	}
	return a.handleMediaFile(c)
}

// mediaJSON adalah ringkasan media untuk pemilih media di editor soal.
type mediaJSON struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Mime string `json:"mime"`
	Kind string `json:"kind"`
	URL  string `json:"url"`
}

func toMediaJSON(id, name, mime, kind string) mediaJSON {
	return mediaJSON{ID: id, Name: name, Mime: mime, Kind: kind, URL: paths.Admin + "/media/" + id + "/file"}
}

// handleMediaUploadJSON mengunggah satu berkas dari editor soal dan
// mengembalikan JSON {ok, media} alih-alih redirect.
func (a *App) handleMediaUploadJSON(c *fiber.Ctx) error {
	fail := func(msg string) error {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"ok": false, "error": msg})
	}
	fh, err := c.FormFile("file")
	if err != nil {
		return fail("Berkas belum dipilih.")
	}
	if fh.Size > maxMediaUploadBytes {
		return fail("Ukuran berkas terlalu besar.")
	}
	f, err := fh.Open()
	if err != nil {
		return fail("Berkas tidak dapat dibaca.")
	}
	defer f.Close()
	mime := fh.Header.Get("Content-Type")
	if mime == "" || mime == "application/octet-stream" {
		mime = sniffMime(f)
		if _, err := f.Seek(0, io.SeekStart); err != nil {
			return fail("Berkas tidak dapat dibaca.")
		}
	}
	if kind := c.FormValue("kind"); kind != "" && !strings.HasPrefix(mime, kind+"/") {
		if kind == "audio" {
			return fail("Berkas harus berupa audio.")
		}
		return fail("Berkas harus berupa gambar.")
	}
	uid, err := uuid.Parse(currentUserID(c))
	if err != nil {
		uid = uuid.Nil
	}
	id, err := a.media.Upload(c.UserContext(), c.FormValue("folder_id"), fh.Filename, mime, f, fh.Size, uid)
	if err != nil {
		return fail(mediaErrMsg(err))
	}
	m, err := a.media.Get(c.UserContext(), id)
	if err != nil {
		return fail(mediaErrMsg(err))
	}
	return c.JSON(fiber.Map{"ok": true, "media": toMediaJSON(m.ID.String(), m.Name, m.Mime, m.Kind)})
}

// handleMediaPickJSON mendaftar media aktif untuk dialog pemilih (filter kind & q).
func (a *App) handleMediaPickJSON(c *fiber.Ctx) error {
	f := false
	page := 1
	if v, err := strconv.Atoi(c.Query("page")); err == nil && v > 0 {
		page = v
	}
	items, total, err := a.media.List(c.UserContext(), service.MediaFilter{Q: c.Query("q"), Trashed: &f, Page: page, PerPage: 60})
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"ok": false, "error": mediaErrMsg(err)})
	}
	kind := c.Query("kind")
	out := make([]mediaJSON, 0, len(items))
	for _, m := range items {
		if kind != "" && m.Kind != kind {
			continue
		}
		out = append(out, toMediaJSON(m.ID.String(), m.Name, m.Mime, m.Kind))
	}
	return c.JSON(fiber.Map{"ok": true, "items": out, "total": total, "page": page})
}
