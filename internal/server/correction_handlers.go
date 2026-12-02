package server

import (
	"strconv"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"

	"nalar/internal/domain/attempt"
	"nalar/internal/http/authmw"
	"nalar/internal/web"
)

// registerCorrectionRoutes mendaftarkan rute koreksi esai.
func (a *App) registerCorrectionRoutes(admin fiber.Router) {
	admin.Get("/koreksi/banks", a.requirePerm("koreksi.view"), a.handleCorrectionBanks)
	admin.Get("/koreksi/answers", a.requirePerm("koreksi.view"), a.handleCorrectionAnswers)
	admin.Post("/koreksi/save", a.requirePerm("koreksi.save"), a.handleCorrectionSave)
	admin.Get("/koreksi/reviews", a.requirePerm("koreksi.view"), a.handleCorrectionReviews)
}

// handleCorrectionBanks menampilkan bank soal yang bisa dikoreksi.
func (a *App) handleCorrectionBanks(c *fiber.Ctx) error {
	sess, ok := authmw.SessionFrom(c)
	if !ok {
		return apiErr(c, fiber.StatusUnauthorized, "UNAUTHORIZED", "Sesi tidak valid")
	}
	uid, err := uuid.Parse(sess.UserID)
	if err != nil {
		return apiErr(c, fiber.StatusUnauthorized, "UNAUTHORIZED", "Sesi tidak valid")
	}
	banks, err := a.corrections.ListBanks(c.UserContext(), uid)
	if err != nil {
		return apiErr(c, fiber.StatusInternalServerError, "SERVER", "Gagal memuat bank soal")
	}
	return apiOK(c, fiber.Map{"banks": banks})
}

// handleCorrectionAnswers menampilkan jawaban esai pada satu jadwal.
func (a *App) handleCorrectionAnswers(c *fiber.Ctx) error {
	sid, err := uuid.Parse(c.Query("schedule_id"))
	if err != nil {
		return apiErr(c, fiber.StatusBadRequest, "BAD_REQUEST", "Jadwal tidak valid")
	}
	page, _ := strconv.Atoi(c.Query("page", "1"))
	if page < 1 {
		page = 1
	}
	perPage := web.ParsePerPage(c.Query("per"), 25)
	rows, total, err := a.corrections.ListAnswers(c.UserContext(), sid, int32(perPage), pageOffset(page, perPage)) //nolint:gosec // perPage dibatasi ParsePerPage
	if err != nil {
		return apiErr(c, fiber.StatusInternalServerError, "SERVER", "Gagal memuat jawaban")
	}
	return apiOK(c, fiber.Map{
		"answers":  rows,
		"total":    total,
		"page":     page,
		"per_page": perPage,
	})
}

// handleCorrectionSave menyimpan nilai manual satu jawaban esai.
func (a *App) handleCorrectionSave(c *fiber.Ctx) error {
	sess, ok := authmw.SessionFrom(c)
	if !ok {
		return apiErr(c, fiber.StatusUnauthorized, "UNAUTHORIZED", "Sesi tidak valid")
	}
	uid, err := uuid.Parse(sess.UserID)
	if err != nil {
		return apiErr(c, fiber.StatusUnauthorized, "UNAUTHORIZED", "Sesi tidak valid")
	}
	attemptID, err := uuid.Parse(c.FormValue("attempt_id"))
	if err != nil {
		return apiErr(c, fiber.StatusBadRequest, "BAD_REQUEST", "Attempt tidak valid")
	}
	questionID, err := uuid.Parse(c.FormValue("question_id"))
	if err != nil {
		return apiErr(c, fiber.StatusBadRequest, "BAD_REQUEST", "Soal tidak valid")
	}
	score, err := strconv.ParseFloat(c.FormValue("score"), 64)
	if err != nil || score < 0 {
		return apiErr(c, fiber.StatusBadRequest, "BAD_REQUEST", "Nilai tidak valid")
	}
	note := c.FormValue("note")
	agreed := c.FormValue("agreed") != "false"
	row, err := a.corrections.SaveReview(c.UserContext(), attemptID, questionID, uid, score, note, agreed)
	if err != nil {
		return apiErr(c, fiber.StatusInternalServerError, "SERVER", "Gagal menyimpan nilai")
	}
	// Hitung ulang nilai akhir bila ujian sudah dikumpulkan.
	if att, aerr := a.exams.GetAttempt(c.UserContext(), attemptID); aerr == nil &&
		(att.Status == attempt.StatusSubmitted || att.Status == attempt.StatusGraded) {
		if _, _, gerr := a.exams.Grade(c.UserContext(), attemptID); gerr != nil {
			a.log.Warn("regrade gagal", "attempt_id", attemptID, "err", gerr)
		}
	}
	a.audit(c, "koreksi.save", attemptID.String(), map[string]any{
		"question_id": questionID.String(),
		"score":       score,
	})
	return apiOK(c, fiber.Map{"review": row})
}

// handleCorrectionReviews menampilkan log koreksi satu attempt.
func (a *App) handleCorrectionReviews(c *fiber.Ctx) error {
	attemptID, err := uuid.Parse(c.Query("attempt_id"))
	if err != nil {
		return apiErr(c, fiber.StatusBadRequest, "BAD_REQUEST", "Attempt tidak valid")
	}
	rows, err := a.corrections.ListReviews(c.UserContext(), attemptID)
	if err != nil {
		return apiErr(c, fiber.StatusInternalServerError, "SERVER", "Gagal memuat log koreksi")
	}
	return apiOK(c, fiber.Map{"reviews": rows})
}
