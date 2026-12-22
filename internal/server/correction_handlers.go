package server

import (
	"errors"
	"strconv"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"

	"nalar/internal/db/gen"
	"nalar/internal/http/authmw"
	"nalar/internal/paths"
	"nalar/internal/service"
	"nalar/internal/web"
)

// registerCorrectionRoutes mendaftarkan rute koreksi esai.
func (a *App) registerCorrectionRoutes(admin fiber.Router) {
	admin.Get("/koreksi/banks", a.requirePerm("koreksi.view"), a.handleCorrectionBanks)
	admin.Get("/koreksi/schedules", a.requirePerm("koreksi.view"), a.handleCorrectionSchedules)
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

// correctorScope mengembalikan id pengguna bila ia guru (aksesnya dibatasi
// ke jadwal mapel yang ia koreksi), atau nil untuk admin/operator.
func correctorScope(c *fiber.Ctx) (*uuid.UUID, bool) {
	sess, ok := authmw.SessionFrom(c)
	if !ok {
		return nil, false
	}
	if sess.RoleCode != "guru" {
		return nil, true
	}
	uid, err := uuid.Parse(sess.UserID)
	if err != nil {
		return nil, false
	}
	return &uid, true
}

// canCorrect memeriksa akses guru ke satu jadwal; admin/operator selalu boleh.
func (a *App) canCorrect(c *fiber.Ctx, scheduleID uuid.UUID) bool {
	uid, ok := correctorScope(c)
	if !ok {
		return false
	}
	if uid == nil {
		return true
	}
	yes, err := a.corrections.CanCorrect(c.UserContext(), scheduleID, *uid)
	return err == nil && yes
}

// canSeeAttempt memeriksa akses ke hasil satu attempt: guru hanya untuk
// jadwal yang boleh ia koreksi (lihat canCorrect).
func (a *App) canSeeAttempt(c *fiber.Ctx, attemptID uuid.UUID) bool {
	uid, ok := correctorScope(c)
	if !ok {
		return false
	}
	if uid == nil {
		return true
	}
	att, err := a.exams.GetAttempt(c.UserContext(), attemptID)
	if err != nil {
		return false
	}
	yes, err := a.corrections.CanCorrect(c.UserContext(), att.ScheduleID, *uid)
	return err == nil && yes
}

// handleCorrectionSchedules mengembalikan jadwal yang punya jawaban koreksi
// manual beserta progresnya.
func (a *App) handleCorrectionSchedules(c *fiber.Ctx) error {
	uid, ok := correctorScope(c)
	if !ok {
		return apiErr(c, fiber.StatusUnauthorized, "UNAUTHORIZED", "Sesi tidak valid")
	}
	rows, err := a.corrections.Schedules(c.UserContext(), uid)
	if err != nil {
		return apiErr(c, fiber.StatusInternalServerError, "SERVER", "Gagal memuat jadwal")
	}
	return apiOK(c, fiber.Map{"schedules": rows})
}

func optUUID(c *fiber.Ctx, key string) *uuid.UUID {
	if v := c.Query(key); v != "" {
		if id, err := uuid.Parse(v); err == nil {
			return &id
		}
	}
	return nil
}

// handleCorrectionAnswers mengembalikan isi halaman koreksi satu jadwal:
// soal dan peserta beserta progres, lalu jawaban yang tersaring per soal,
// per peserta, dan keadaan (state=pending|done|ai|check|ai_failed).
func (a *App) handleCorrectionAnswers(c *fiber.Ctx) error {
	sid, err := uuid.Parse(c.Query("schedule_id"))
	if err != nil {
		return apiErr(c, fiber.StatusBadRequest, "BAD_REQUEST", "Jadwal tidak valid")
	}
	if !a.canCorrect(c, sid) {
		return apiErr(c, fiber.StatusForbidden, "FORBIDDEN", "Jadwal ini bukan mapel yang Anda koreksi")
	}
	page, _ := strconv.Atoi(c.Query("page", "1"))
	if page < 1 {
		page = 1
	}
	perPage := web.ParsePerPage(c.Query("per"), 25)
	state := c.Query("state")
	switch state {
	case "pending", "done", "ai", "check", "ai_failed":
	default:
		state = ""
	}
	v, err := a.corrections.View(c.UserContext(), sid, service.CorrectionFilter{
		QuestionID: optUUID(c, "question_id"),
		StudentID:  optUUID(c, "student_id"),
		State:      state,
		Limit:      perPage,
		Offset:     (page - 1) * perPage,
	})
	if err != nil {
		return apiErr(c, fiber.StatusInternalServerError, "SERVER", "Gagal memuat jawaban")
	}
	return apiOK(c, fiber.Map{"view": v, "page": page, "per_page": perPage})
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
	if err != nil || score < 0 || score > 100 {
		return apiErr(c, fiber.StatusBadRequest, "BAD_REQUEST", "Nilai harus 0 sampai 100")
	}
	att, err := a.exams.GetAttempt(c.UserContext(), attemptID)
	if err != nil {
		return apiErr(c, fiber.StatusNotFound, "NOT_FOUND", "Attempt tidak ditemukan")
	}
	if !a.canCorrect(c, att.ScheduleID) {
		return apiErr(c, fiber.StatusForbidden, "FORBIDDEN", "Jadwal ini bukan mapel yang Anda koreksi")
	}
	submittedAt, terr := time.Parse(time.RFC3339Nano, c.FormValue("submitted_at"))
	if terr != nil {
		return staleReview(c)
	}
	note := c.FormValue("note")
	agreed := c.FormValue("agreed") != "false"
	// Simpan koreksi dan hitung ulang nilai di bawah kunci per attempt, supaya
	// dua korektor yang menyimpan bersamaan tidak menimpa nilai akhir dengan
	// hitungan dari koreksi lama.
	var row service.EssayReviewRow
	err = a.exams.WithAttemptLock(c.UserContext(), attemptID, func(ex *service.ExamService, q *gen.Queries) error {
		cs := a.corrections.WithQueries(q)
		if err := cs.LockSubmission(c.UserContext(), attemptID, submittedAt); err != nil {
			return err
		}
		var serr error
		row, serr = cs.SaveReview(c.UserContext(), attemptID, questionID, uid, score, note, agreed)
		if serr != nil {
			return serr
		}
		_, _, gerr := ex.Grade(c.UserContext(), attemptID)
		return gerr
	})
	if errors.Is(err, service.ErrStaleReview) {
		return staleReview(c)
	}
	if err != nil {
		a.log.Warn("simpan koreksi gagal", "attempt_id", attemptID, "err", err)
		return apiErr(c, fiber.StatusInternalServerError, "SERVER", "Gagal menyimpan nilai")
	}
	a.forgetPendingCorrections(c)
	a.audit(c, "koreksi.save", attemptID.String(), map[string]any{
		"question_id": questionID.String(),
		"score":       score,
	})
	return apiOK(c, fiber.Map{"review": row})
}

func staleReview(c *fiber.Ctx) error {
	return apiErr(c, fiber.StatusConflict, "STALE_ATTEMPT",
		"Nilai tidak disimpan: peserta di-reset atau sudah mengerjakan ulang. Muat ulang halaman untuk melihat jawaban terbarunya.")
}

// handleCorrectionReviews menampilkan log koreksi satu attempt.
func (a *App) handleCorrectionReviews(c *fiber.Ctx) error {
	attemptID, err := uuid.Parse(c.Query("attempt_id"))
	if err != nil {
		return apiErr(c, fiber.StatusBadRequest, "BAD_REQUEST", "Attempt tidak valid")
	}
	if !a.canSeeAttempt(c, attemptID) {
		return apiErr(c, fiber.StatusForbidden, "FORBIDDEN", "Jadwal ini bukan mapel yang Anda koreksi")
	}
	rows, err := a.corrections.ListReviews(c.UserContext(), attemptID)
	if err != nil {
		return apiErr(c, fiber.StatusInternalServerError, "SERVER", "Gagal memuat log koreksi")
	}
	return apiOK(c, fiber.Map{"reviews": rows})
}

// menuGroups menyusun menu admin beserta lencana: jumlah jawaban yang belum
// dikoreksi tampil di menu Koreksi dan grup Evaluasi.
func (a *App) menuGroups(c *fiber.Ctx, active string) []web.NavGroup {
	groups := web.MenuGroups(active)
	if !authmw.Can(c, "koreksi.view") {
		return groups
	}
	n := a.pendingCorrections(c)
	if n == 0 {
		return groups
	}
	for gi := range groups {
		for ii := range groups[gi].Items {
			if groups[gi].Items[ii].Href == paths.Admin+"/koreksi" {
				groups[gi].Items[ii].Badge = n
				groups[gi].Badge += n
			}
		}
	}
	return groups
}

func pendingKey(uid *uuid.UUID) string {
	if uid == nil {
		return "koreksi:pending:all"
	}
	return "koreksi:pending:" + uid.String()
}

// pendingCorrections menghitung jawaban yang belum dikoreksi (sesuai cakupan
// guru), disimpan di Redis 60 detik supaya tidak dihitung tiap muat halaman.
func (a *App) pendingCorrections(c *fiber.Ctx) int {
	uid, ok := correctorScope(c)
	if !ok {
		return 0
	}
	ctx := c.UserContext()
	key := pendingKey(uid)
	if a.rdb != nil {
		if v, err := a.rdb.Get(ctx, key).Int(); err == nil {
			return v
		}
	}
	rows, err := a.corrections.Schedules(ctx, uid)
	if err != nil {
		return 0
	}
	n := 0
	for _, r := range rows {
		n += int(r.Total - r.Done)
	}
	if a.rdb != nil {
		_ = a.rdb.Set(ctx, key, n, time.Minute).Err()
	}
	return n
}

// forgetPendingCorrections membuang cache lencana setelah koreksi disimpan.
func (a *App) forgetPendingCorrections(c *fiber.Ctx) {
	if a.rdb == nil {
		return
	}
	uid, _ := correctorScope(c)
	_ = a.rdb.Del(c.UserContext(), pendingKey(nil), pendingKey(uid)).Err()
}
