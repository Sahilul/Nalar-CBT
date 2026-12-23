package server

import (
	"io"
	"strings"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
)

const (
	maxLogoBytes  = 2 << 20
	logoURLPrefix = "/pub/logo?v="
)

// handleSettingLogo mengunggah logo instansi ke media lalu mengisi school.logo.
func (a *App) handleSettingLogo(c *fiber.Ctx) error {
	fh, err := c.FormFile("file")
	if err != nil {
		return apiErr(c, fiber.StatusBadRequest, "BAD_REQUEST", "Berkas belum dipilih")
	}
	if fh.Size > maxLogoBytes {
		return apiErr(c, fiber.StatusBadRequest, "BAD_REQUEST", "Ukuran logo maksimal 2 MB")
	}
	f, err := fh.Open()
	if err != nil {
		return apiErr(c, fiber.StatusBadRequest, "BAD_REQUEST", "Berkas tidak dapat dibaca")
	}
	defer f.Close()
	mime := sniffMime(f)
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return apiErr(c, fiber.StatusBadRequest, "BAD_REQUEST", "Berkas tidak dapat dibaca")
	}
	if !strings.HasPrefix(mime, "image/") {
		return apiErr(c, fiber.StatusBadRequest, "BAD_REQUEST", "Logo harus berupa gambar (PNG/JPG/GIF/WEBP)")
	}
	uid, err := uuid.Parse(currentUserID(c))
	if err != nil {
		uid = uuid.Nil
	}
	id, err := a.media.Upload(c.UserContext(), "", "logo-"+fh.Filename, mime, f, fh.Size, uid)
	if err != nil {
		return apiErr(c, fiber.StatusBadRequest, "BAD_REQUEST", mediaErrMsg(err))
	}
	val := logoURLPrefix + id.String()
	if err := a.settings.SaveMany(c.UserContext(), map[string]string{"school.logo": val}, uid); err != nil {
		return apiErr(c, fiber.StatusBadRequest, "BAD_REQUEST", validationMsg(err))
	}
	a.audit(c, "setting.logo", id.String(), nil)
	return apiOK(c, fiber.Map{"summary": "Logo diperbarui.", "url": val})
}

// handlePublicLogo menyajikan logo instansi tanpa login (halaman login peserta, cetak).
// Hanya media yang sedang dipakai sebagai school.logo yang dapat diakses.
func (a *App) handlePublicLogo(c *fiber.Ctx) error {
	v, _ := a.settings.Get(c.UserContext(), "school.logo")
	if !strings.HasPrefix(v, logoURLPrefix) {
		return fiber.NewError(fiber.StatusNotFound, "logo belum diatur")
	}
	id, err := uuid.Parse(strings.TrimPrefix(v, logoURLPrefix))
	if err != nil {
		return fiber.NewError(fiber.StatusNotFound, "logo belum diatur")
	}
	rc, m, err := a.media.Open(c.UserContext(), id)
	if err != nil {
		return fiber.NewError(fiber.StatusNotFound, "logo tidak ditemukan")
	}
	c.Set(fiber.HeaderContentType, m.Mime)
	c.Set(fiber.HeaderCacheControl, "public, max-age=3600")
	// Dialirkan dari penyimpanan, bukan dibaca utuh ke memori: semua siswa
	// memuat logo saat membuka halaman login. SendStream menutup rc.
	return c.SendStream(rc, int(m.SizeBytes))
}
