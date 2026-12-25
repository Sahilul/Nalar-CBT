package server

import (
	"errors"
	"io"
	"strings"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"

	"nalar/internal/domain/attempt"
	"nalar/internal/service"
)

// maxAnswerImageBytes membatasi ukuran gambar jawaban peserta.
const maxAnswerImageBytes = 5 << 20

// handlePesertaUpload menyimpan gambar lampiran jawaban uraian peserta ke media.
// Mengembalikan id media yang lalu disimpan klien di field answer.images.
func (a *App) handlePesertaUpload(c *fiber.Ctx) error {
	sess, ok := a.pesertaFromCookie(c)
	if !ok {
		return apiErr(c, fiber.StatusUnauthorized, "UNAUTHORIZED", "Silakan masuk dulu")
	}
	ctx := c.UserContext()
	if !a.settings.GetBool(ctx, "security.answer_upload") {
		return apiErr(c, fiber.StatusForbidden, "FORBIDDEN", "Unggah gambar jawaban tidak diizinkan")
	}
	attemptID, err := uuid.Parse(sess.AttemptID)
	if err != nil {
		return apiErr(c, fiber.StatusBadRequest, "BAD_REQUEST", "Data login tidak lengkap. Masuk lagi")
	}
	att, err := a.exams.GetAttempt(ctx, attemptID)
	if err != nil {
		return a.gagalData(c, err, fiber.StatusNotFound, "NOT_FOUND", "Data ujianmu tidak ditemukan")
	}
	if att.Status != attempt.StatusInProgress {
		return apiErr(c, fiber.StatusConflict, "INVALID_STATE", "Ujian tidak sedang berlangsung")
	}
	fh, err := c.FormFile("file")
	if err != nil {
		return apiErr(c, fiber.StatusBadRequest, "BAD_REQUEST", "Berkas belum dipilih")
	}
	if fh.Size > maxAnswerImageBytes {
		return apiErr(c, fiber.StatusRequestEntityTooLarge, "TOO_LARGE", "Ukuran gambar maksimal 5 MB")
	}
	f, err := fh.Open()
	if err != nil {
		return apiErr(c, fiber.StatusBadRequest, "BAD_REQUEST", "Berkas tidak dapat dibaca")
	}
	defer f.Close()
	// MIME ditentukan dari isi berkas, bukan header klien.
	mime := sniffMime(f)
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return apiErr(c, fiber.StatusBadRequest, "BAD_REQUEST", "Berkas tidak dapat dibaca")
	}
	if !strings.HasPrefix(mime, "image/") || mime == "image/svg+xml" {
		return apiErr(c, fiber.StatusUnsupportedMediaType, "BAD_TYPE", "Hanya gambar JPG, PNG, GIF, atau WEBP")
	}
	folderID, err := a.answerUploadFolder(c)
	if err != nil {
		a.log.Error("folder jawaban peserta gagal", "err", err)
		return apiErr(c, fiber.StatusInternalServerError, "SERVER", "Gagal menyimpan gambar")
	}
	name := "jawaban-" + sess.ExamNo + "-" + uuid.NewString()[:8] + strings.ToLower(extOf(fh.Filename))
	id, err := a.media.Upload(ctx, folderID, name, mime, f, fh.Size, uuid.Nil)
	if err != nil {
		if errors.Is(err, service.ErrMediaTooLarge) {
			return apiErr(c, fiber.StatusRequestEntityTooLarge, "TOO_LARGE", "Ukuran gambar terlalu besar")
		}
		a.log.Error("unggah jawaban peserta gagal", "err", err)
		return apiErr(c, fiber.StatusInternalServerError, "SERVER", "Gagal menyimpan gambar")
	}
	return apiOK(c, fiber.Map{"id": id.String()})
}

// answerUploadFolder mencari/membuat folder media "Jawaban Peserta".
func (a *App) answerUploadFolder(c *fiber.Ctx) (string, error) {
	const name = "Jawaban Peserta"
	ctx := c.UserContext()
	folders, err := a.media.Folders(ctx)
	if err != nil {
		return "", err
	}
	for _, f := range folders {
		if f.ParentID == "" && f.Name == name {
			return f.ID.String(), nil
		}
	}
	id, err := a.media.CreateFolder(ctx, "", name)
	if err != nil {
		return "", err
	}
	return id.String(), nil
}

func extOf(name string) string {
	if i := strings.LastIndexByte(name, '.'); i >= 0 && len(name)-i <= 6 {
		return name[i:]
	}
	return ""
}
