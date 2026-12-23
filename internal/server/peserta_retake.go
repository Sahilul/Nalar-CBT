package server

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"

	"nalar/internal/domain/attempt"
	"nalar/internal/exam"
	"nalar/internal/service"
)

// Ulang otomatis bila nilai di bawah KKM (docs/spec/ulang-otomatis.md).

// retakeApplies melaporkan apakah ulang otomatis berlaku untuk jadwal
// (lihat ExamService.RetakeApplies).
func (a *App) retakeApplies(c *fiber.Ctx, cfg service.ScheduleConfig) bool {
	ok, err := a.exams.RetakeApplies(c.UserContext(), cfg)
	if err != nil {
		a.log.Warn("cek soal manual gagal", "schedule", cfg.ID, "err", err)
		return false
	}
	return ok
}

// retakeInfo adalah data ulang otomatis untuk klien; nil bila tidak berlaku.
// state kosong berarti attempt belum bernilai.
func (a *App) retakeInfo(c *fiber.Ctx, cfg service.ScheduleConfig, att service.Attempt) fiber.Map {
	if !a.retakeApplies(c, cfg) {
		return nil
	}
	return retakeData(cfg, att)
}

func retakeData(cfg service.ScheduleConfig, att service.Attempt) fiber.Map {
	m := fiber.Map{
		"kkm":         cfg.KKM,
		"max_retakes": cfg.MaxRetakes,
		"try_no":      max(att.TryNo, 1),
		"state":       "",
		"score":       att.Score, // nilai akhir (tertinggi)
	}
	if st, ok := service.RetakeFor(cfg, att); ok {
		m["state"] = string(st.Status)
		m["tries_left"] = st.TriesLeft
	}
	return m
}

// fmtScore menulis nilai tanpa desimal nol berlebih, mis. 75 atau 72,5.
func fmtScore(v float64) string {
	return strings.ReplaceAll(strconv.FormatFloat(v, 'f', -1, 64), ".", ",")
}

// remedialMessage adalah alasan jadwal lain terkunci.
func remedialMessage(p service.PendingRetake) string {
	return fmt.Sprintf("Selesaikan ulang %s dulu (nilai %s, KKM %s).", p.ScheduleName, fmtScore(p.Score), fmtScore(p.KKM))
}

// pendingRetakes mengambil jadwal yang masih harus diulang peserta dan
// tidak sedang dijeda pengawas.
func (a *App) pendingRetakes(c *fiber.Ctx, studentID uuid.UUID) ([]service.PendingRetake, error) {
	rows, err := a.exams.PendingRetakes(c.UserContext(), studentID)
	if err != nil {
		return nil, err
	}
	out := rows[:0]
	for _, p := range rows {
		if !a.schedulePaused(c, p.ScheduleID.String()) {
			out = append(out, p)
		}
	}
	return out, nil
}

// remedialBlock mencari jadwal lain yang masih harus diulang sebelum
// peserta boleh memulai scheduleID; nil bila tidak ada.
func (a *App) remedialBlock(c *fiber.Ctx, studentID, scheduleID uuid.UUID) (*service.PendingRetake, error) {
	rows, err := a.pendingRetakes(c, studentID)
	if err != nil {
		return nil, err
	}
	for i := range rows {
		if rows[i].ScheduleID != scheduleID {
			return &rows[i], nil
		}
	}
	return nil, nil
}

// handlePesertaRetake memulai percobaan ulang (POST /api/peserta/ulang).
// Token tidak diminta lagi (keputusan E).
func (a *App) handlePesertaRetake(c *fiber.Ctx) error {
	sess, ok := a.pesertaFromCookie(c)
	if !ok {
		return apiErr(c, fiber.StatusUnauthorized, "UNAUTHORIZED", "Silakan masuk dulu")
	}
	var in struct {
		ScheduleID string `json:"schedule_id"`
	}
	if err := c.BodyParser(&in); err != nil {
		return apiErr(c, fiber.StatusBadRequest, "BAD_REQUEST", "Permintaan tidak valid")
	}
	// Tanpa schedule_id (layar selesai setelah halaman dimuat ulang):
	// jadwal sesi login.
	if in.ScheduleID == "" {
		in.ScheduleID = sess.ScheduleID
	}
	scheduleID, err := uuid.Parse(in.ScheduleID)
	if err != nil {
		return apiErr(c, fiber.StatusBadRequest, "BAD_REQUEST", "Jadwal tidak valid")
	}
	studentID, err := uuid.Parse(sess.StudentID)
	if err != nil {
		return apiErr(c, fiber.StatusUnauthorized, "UNAUTHORIZED", "Login tidak berlaku. Masuk lagi")
	}
	ctx := c.UserContext()
	cfg, err := a.exams.GetScheduleConfig(ctx, scheduleID)
	if err != nil {
		return apiErr(c, fiber.StatusNotFound, "NOT_FOUND", "Jadwal tidak ditemukan")
	}
	if ok, err := a.requireEnrolled(c, scheduleID, studentID); !ok {
		return err
	}
	if !a.retakeApplies(c, cfg) {
		return apiErr(c, fiber.StatusConflict, "RETAKE_NOT_ALLOWED", "Jadwal ini tidak memakai ulang otomatis")
	}
	cur, err := a.exams.FindAttempt(ctx, scheduleID, studentID)
	if err != nil {
		a.log.Error("attempt gagal dibaca", "err", err)
		return apiErr(c, fiber.StatusInternalServerError, "SERVER", "Gagal memulai ulang")
	}
	if cur == nil {
		return apiErr(c, fiber.StatusConflict, "RETAKE_NOT_ALLOWED", "Kamu belum mengerjakan ujian ini")
	}
	place, err := a.exams.StudentPlacement(ctx, scheduleID, studentID)
	if err != nil {
		a.log.Error("sesi peserta gagal dibaca", "err", err)
		return apiErr(c, fiber.StatusInternalServerError, "SERVER", "Gagal memulai ulang")
	}
	if !place.CanStart() {
		return apiErr(c, fiber.StatusConflict, "NOT_OPEN", "Sesi ujian ini sudah ditutup, jadi tidak bisa diulang sekarang.")
	}
	if a.schedulePaused(c, scheduleID.String()) {
		return apiErr(c, fiber.StatusConflict, "PAUSED", "Ujian sedang dijeda pengawas. Tunggu sebentar.")
	}
	if cur.Status != attempt.StatusGraded {
		return apiErr(c, fiber.StatusConflict, "INVALID_STATE", "Ujian ini belum selesai dinilai atau sedang dikerjakan")
	}
	att, err := a.exams.Retake(ctx, cur.ID, cfg)
	switch {
	case err == nil:
	case errors.Is(err, service.ErrRetakeNotAllowed):
		return apiErr(c, fiber.StatusConflict, "RETAKE_NOT_ALLOWED", "Kesempatan mengulang sudah tidak ada")
	case errors.Is(err, service.ErrRetakeBlocked):
		return apiErr(c, fiber.StatusConflict, "BLOCKED", "Kamu terblokir. Hubungi pengawas untuk membuka blokir.")
	case errors.Is(err, service.ErrAttemptBusy):
		return apiErr(c, fiber.StatusConflict, "BUSY", "Sedang diproses. Coba lagi sebentar.")
	default:
		a.log.Error("mulai ulang gagal", "err", err, "attempt", cur.ID)
		return apiErr(c, fiber.StatusInternalServerError, "SERVER", "Gagal memulai ulang")
	}
	if err := a.examStore.SaveSession(ctx, c.Cookies(pesertaCookie), exam.Session{
		AttemptID:  att.ID.String(),
		ScheduleID: scheduleID.String(),
		StudentID:  studentID.String(),
		ExamNo:     sess.ExamNo,
		Name:       sess.Name,
		IssuedAt:   time.Now(),
	}, 8*time.Hour); err != nil {
		a.log.Error("simpan sesi peserta gagal", "err", err)
	}
	return apiOK(c, fiber.Map{
		"attempt_id":     att.ID.String(),
		"status":         string(att.Status),
		"deadline_at":    att.DeadlineAt,
		"server_time":    time.Now(),
		"transition_sec": cfg.TransitionSec,
		"allow_void":     cfg.AllowVoid,
		"try_no":         att.TryNo,
	})
}
