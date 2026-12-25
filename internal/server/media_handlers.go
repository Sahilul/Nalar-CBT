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
	// Hanya gambar raster, audio, dan video yang disajikan inline. Data lama
	// bertipe lain (mis. SVG) diunduh sebagai berkas biasa supaya script di
	// dalamnya tidak jalan dengan sesi admin.
	ctype, disp := m.Mime, "inline"
	if !service.InlineMediaMime(m.Mime) {
		ctype, disp = "application/octet-stream", "attachment"
	}
	c.Set(fiber.HeaderContentType, ctype)
	c.Set(fiber.HeaderXContentTypeOptions, "nosniff")
	c.Set(fiber.HeaderContentSecurityPolicy, "sandbox")
	c.Set(fiber.HeaderCacheControl, "private, max-age=300")
	c.Set(fiber.HeaderContentDisposition, disp+"; filename=\""+url.PathEscape(m.Name)+"\"")
	rs, ok := rc.(io.ReadSeeker)
	if !ok {
		return c.SendStream(rc, -1)
	}
	size, err := rs.Seek(0, io.SeekEnd)
	if err == nil {
		_, err = rs.Seek(0, io.SeekStart)
	}
	if err != nil {
		_ = rc.Close()
		return fiber.NewError(fiber.StatusInternalServerError, "gagal membaca media")
	}
	c.Set(fiber.HeaderAcceptRanges, "bytes")
	// Range dibutuhkan pemutar audio/video (Safari iOS menolak memutar tanpanya).
	if h := c.Get(fiber.HeaderRange); h != "" {
		start, end, ok := parseByteRange(h, size)
		if !ok {
			_ = rc.Close()
			c.Set(fiber.HeaderContentRange, "bytes */"+strconv.FormatInt(size, 10))
			return c.SendStatus(fiber.StatusRequestedRangeNotSatisfiable)
		}
		if start > 0 || end < size-1 {
			if _, err := rs.Seek(start, io.SeekStart); err != nil {
				_ = rc.Close()
				return fiber.NewError(fiber.StatusInternalServerError, "gagal membaca media")
			}
			n := end - start + 1
			c.Set(fiber.HeaderContentRange, "bytes "+strconv.FormatInt(start, 10)+"-"+strconv.FormatInt(end, 10)+"/"+strconv.FormatInt(size, 10))
			c.Status(fiber.StatusPartialContent)
			return c.SendStream(readCloser{io.LimitReader(rc, n), rc}, int(n))
		}
	}
	// SendStream menutup rc setelah selesai dikirim.
	return c.SendStream(rc, int(size))
}

// readCloser memasangkan reader terbatas dengan Close milik sumbernya.
type readCloser struct {
	io.Reader
	io.Closer
}

// parseByteRange membaca header Range satu rentang ("bytes=a-b", "bytes=a-",
// "bytes=-n"). Rentang ganda diabaikan (seluruh berkas dikirim) dengan
// mengembalikan rentang penuh.
func parseByteRange(h string, size int64) (int64, int64, bool) {
	spec, ok := strings.CutPrefix(h, "bytes=")
	if !ok || size <= 0 {
		return 0, 0, false
	}
	if strings.Contains(spec, ",") {
		return 0, size - 1, true
	}
	a, b, ok := strings.Cut(strings.TrimSpace(spec), "-")
	if !ok {
		return 0, 0, false
	}
	if a == "" {
		n, err := strconv.ParseInt(b, 10, 64)
		if err != nil || n <= 0 {
			return 0, 0, false
		}
		if n > size {
			n = size
		}
		return size - n, size - 1, true
	}
	start, err := strconv.ParseInt(a, 10, 64)
	if err != nil || start < 0 || start >= size {
		return 0, 0, false
	}
	end := size - 1
	if b != "" {
		e, err := strconv.ParseInt(b, 10, 64)
		if err != nil || e < start {
			return 0, 0, false
		}
		if e < end {
			end = e
		}
	}
	return start, end, true
}

func mediaErrMsg(err error) string {
	switch {
	case errors.Is(err, service.ErrMediaTooLarge):
		return "Ukuran berkas melebihi batas."
	case errors.Is(err, service.ErrMediaType):
		return "Tipe berkas tidak didukung. Gunakan gambar JPG, PNG, GIF, atau WEBP, audio MP3, WAV, OGG, atau M4A, atau video MP4 atau WEBM."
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
	// Tipe ditentukan dari isi berkas, bukan header Content-Type kiriman.
	head := make([]byte, 512)
	n, _ := io.ReadFull(f, head)
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return fail("Berkas tidak dapat dibaca.")
	}
	mime, err := service.DetectMedia(head[:n], fh.Filename)
	if err != nil {
		return fail("Tipe berkas tidak didukung. Gunakan gambar JPG, PNG, GIF, atau WEBP, audio MP3, WAV, OGG, atau M4A, atau video MP4 atau WEBM.")
	}
	if kind := c.FormValue("kind"); kind != "" && !strings.HasPrefix(mime, kind+"/") {
		if kind == "audio" {
			return fail("Berkas harus berupa audio (MP3, WAV, OGG, atau M4A).")
		}
		return fail("Berkas harus berupa gambar (JPG, PNG, GIF, atau WEBP).")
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

// mediaPickPerPage adalah jumlah berkas per halaman di dialog pemilih.
const mediaPickPerPage = 60

// handleMediaPickJSON mendaftar media aktif untuk dialog pemilih (filter kind & q).
func (a *App) handleMediaPickJSON(c *fiber.Ctx) error {
	f := false
	page := 1
	if v, err := strconv.Atoi(c.Query("page")); err == nil && v > 0 {
		page = v
	}
	// Jenis disaring di query (bukan setelah mengambil satu halaman) dan unggahan
	// jawaban peserta tidak ikut tampil.
	items, total, err := a.media.List(c.UserContext(), service.MediaFilter{
		Q: c.Query("q"), Trashed: &f, Kind: c.Query("kind"), HideAnswers: true, Page: page, PerPage: mediaPickPerPage,
	})
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"ok": false, "error": mediaErrMsg(err)})
	}
	out := make([]mediaJSON, 0, len(items))
	for _, m := range items {
		out = append(out, toMediaJSON(m.ID.String(), m.Name, m.Mime, m.Kind))
	}
	return c.JSON(fiber.Map{"ok": true, "items": out, "total": total, "page": page, "per_page": mediaPickPerPage})
}
