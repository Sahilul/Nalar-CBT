package server

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"nalar/internal/domain/attempt"
	"nalar/internal/domain/question"
	"nalar/internal/exam"
	"nalar/internal/service"
)

// pesertaCookie menyimpan token sesi peserta ujian.
const pesertaCookie = "nalar_peserta"

// paketTTL adalah masa simpan paket soal di Redis.
const paketTTL = 6 * time.Hour

// invalidatePaket menghapus cache paket soal untuk bank yang berubah.
func (a *App) invalidatePaket(c *fiber.Ctx, bankID uuid.UUID) {
	if err := a.exams.InvalidatePaketByBank(c.UserContext(), bankID); err != nil {
		a.log.Warn("invalidasi paket gagal", "err", err, "bank", bankID)
	}
}

// registerPesertaRoutes mendaftarkan API aplikasi peserta.
func (a *App) registerPesertaRoutes(f *fiber.App) {
	g := f.Group("/api/peserta", sesiTakTerbaca)

	g.Get("/config", a.handleExamConfig)
	g.Post("/login", a.handlePesertaLogin)
	g.Post("/antrean", a.handlePesertaLoginTurn)
	g.Post("/logout", a.handlePesertaLogout)
	g.Get("/jadwal", a.handlePesertaSchedules)
	g.Get("/hasil", a.handlePesertaResults)
	g.Post("/token", a.handlePesertaValidateToken)
	g.Post("/mulai", a.handlePesertaStart)
	g.Post("/ulang", a.handlePesertaRetake)
	g.Get("/soal", a.handlePesertaPaket)
	g.Post("/jawab", a.handlePesertaAnswer)
	g.Get("/jawaban", a.handlePesertaAnswers)
	g.Post("/ragu", a.handlePesertaDoubtful)
	g.Post("/part", a.handlePesertaNextPart)
	g.Post("/blur", a.handlePesertaBlur)
	g.Post("/selesai", a.handlePesertaFinish)
	g.Get("/status", a.handlePesertaStatus)
	g.Get("/media/:id", a.handlePesertaMedia)
	g.Post("/upload", a.handlePesertaUpload)
}

// pesertaSession adalah sesi peserta yang tersimpan di Redis.
type pesertaSession struct {
	AttemptID  string `json:"attempt_id"`
	ScheduleID string `json:"schedule_id"`
	StudentID  string `json:"student_id"`
	ExamNo     string `json:"exam_no"`
	Name       string `json:"name"`
}

func (a *App) pesertaFromCookie(c *fiber.Ctx) (pesertaSession, bool) {
	token := c.Cookies(pesertaCookie)
	if token == "" {
		return pesertaSession{}, false
	}
	sess, err := a.examStore.GetSession(c.UserContext(), token)
	if err != nil {
		if !errors.Is(err, exam.ErrNotFound) {
			a.log.Error("sesi peserta tidak terbaca", "err", err)
			c.Locals(localSesiGalat, true)
		}
		return pesertaSession{}, false
	}
	return pesertaSession{
		AttemptID:  sess.AttemptID,
		ScheduleID: sess.ScheduleID,
		StudentID:  sess.StudentID,
		ExamNo:     sess.ExamNo,
		Name:       sess.Name,
	}, true
}

const localSesiGalat = "peserta_sesi_galat"

const pesanTidakSiap = "Server sedang tidak siap. Tunggu sebentar, lalu coba lagi."

// gagalData membalas kegagalan membaca atau mengubah data ujian. Kode dan pesan
// dari pemanggil hanya dipakai bila penolakannya pasti. Database yang tidak
// menjawab dibalas 503 supaya halaman ujian mencoba lagi.
func (a *App) gagalData(c *fiber.Ctx, err error, status int, code, msg string) error {
	if errors.Is(err, pgx.ErrNoRows) || errors.Is(err, attempt.ErrInvalidTransition) || errors.Is(err, service.ErrAttemptBusy) {
		return apiErr(c, status, code, msg)
	}
	a.log.Error("data ujian tidak terbaca", "err", err, "path", c.Path())
	return apiErr(c, fiber.StatusServiceUnavailable, "SERVER", pesanTidakSiap)
}

// sesiTakTerbaca mengganti 401 menjadi 503 bila sesi gagal dibaca karena Redis
// tidak menjawab. Halaman ujian mencoba lagi, tidak menyuruh siswa login ulang.
func sesiTakTerbaca(c *fiber.Ctx) error {
	err := c.Next()
	if err == nil && c.Locals(localSesiGalat) != nil && c.Response().StatusCode() == fiber.StatusUnauthorized {
		return apiErr(c, fiber.StatusServiceUnavailable, "SERVER", pesanTidakSiap)
	}
	return err
}

func (a *App) setPesertaCookie(c *fiber.Ctx, token string) {
	c.Cookie(&fiber.Cookie{
		Name:     pesertaCookie,
		Value:    token,
		HTTPOnly: true,
		Secure:   a.cfg.HTTPSOnly(),
		SameSite: fiber.CookieSameSiteLaxMode,
		Path:     "/",
		MaxAge:   int((8 * time.Hour).Seconds()),
	})
}

func apiErr(c *fiber.Ctx, status int, code, msg string) error {
	return c.Status(status).JSON(fiber.Map{"ok": false, "code": code, "error": msg})
}

func apiOK(c *fiber.Ctx, data fiber.Map) error {
	if data == nil {
		data = fiber.Map{}
	}
	data["ok"] = true
	return c.JSON(data)
}

// Antrean mengumpulkan: laju per inti CPU, dan jumlah yang boleh disimpan
// bersamaan per inti sebelum antrean ditahan.
const (
	finishPerCore     = 50
	finishBusyPerCore = 8
)

// loginPerSlot adalah laju antrean login per slot hash. Satu login sekitar
// 110 ms CPU saat ramai, jadi antrean memakai sekitar separuh kemampuan slot.
const loginPerSlot = 5

// handlePesertaLogin memproses login peserta. Saat ramai jawabannya QUEUED dan
// peserta mengirim ulang ketika gilirannya tiba.
func (a *App) handlePesertaLogin(c *fiber.Ctx) error {
	var in struct {
		ExamNo     string `json:"exam_no"`
		Password   string `json:"password"`
		DeviceID   string `json:"device_id"`
		DeviceOS   string `json:"device_os"`
		DeviceName string `json:"device_name"`
	}
	if err := c.BodyParser(&in); err != nil {
		return apiErr(c, fiber.StatusBadRequest, "BAD_REQUEST", "Permintaan tidak valid")
	}
	if !a.browserAllowed(c) {
		return apiErr(c, fiber.StatusForbidden, "BROWSER_DENIED", "Browser ini tidak diizinkan untuk ujian")
	}
	limKey := "peserta:" + strings.ToUpper(strings.TrimSpace(in.ExamNo))
	if ok, err := a.pesertaLimiter.Allowed(c.UserContext(), limKey); err == nil && !ok {
		return apiErr(c, fiber.StatusTooManyRequests, "TOO_MANY", "Terlalu banyak percobaan login. Coba lagi dalam 5 menit atau hubungi pengawas.")
	}
	var p service.ExamParticipant
	cand, err := a.exams.FindParticipant(c.UserContext(), in.ExamNo)
	if err == nil {
		if turn := a.loginQueue.Enter(c.UserContext(), cand.ExamNo); turn.Ahead > 0 {
			return c.Status(fiber.StatusAccepted).JSON(fiber.Map{
				"ok": false, "code": "QUEUED", "error": "Server sedang ramai. Tunggu sebentar, lalu tekan Masuk lagi.",
				"exam_no": cand.ExamNo, "ahead": turn.Ahead, "wait_ms": turn.Wait.Milliseconds(),
			})
		}
		p, err = cand.Verify(in.Password)
	}
	if err != nil {
		switch {
		case errors.Is(err, service.ErrInactive):
			return apiErr(c, fiber.StatusForbidden, "INACTIVE", "Peserta tidak aktif")
		default:
			if _, ferr := a.pesertaLimiter.Fail(c.UserContext(), limKey); ferr != nil {
				a.log.Warn("catat login peserta gagal", "err", ferr)
			}
			return apiErr(c, fiber.StatusUnauthorized, "LOGIN_FAILED", "Nomor ujian atau password salah")
		}
	}
	ctx := c.UserContext()
	_ = a.pesertaLimiter.Reset(ctx, limKey)
	in.DeviceID = strings.TrimSpace(in.DeviceID)
	if in.DeviceID != "" {
		if _, err := a.devices.Register(ctx, p.ID, in.DeviceID, in.DeviceOS, in.DeviceName, c.IP()); err != nil {
			a.log.Warn("registrasi perangkat gagal", "err", err)
		}
	}
	if a.settings.GetBool(ctx, "security.verify_device") {
		ok := false
		if in.DeviceID != "" {
			ok, _ = a.devices.IsVerified(ctx, p.ID, in.DeviceID)
		}
		if !ok {
			return apiErr(c, fiber.StatusForbidden, "DEVICE_UNVERIFIED", "Perangkat belum diverifikasi. Minta pengawas memverifikasi perangkat ini.")
		}
	}
	if a.settings.GetBool(ctx, "security.login_once") {
		if active, err := a.examStore.HasActiveSession(ctx, p.ID.String()); err == nil && active {
			return apiErr(c, fiber.StatusConflict, "ALREADY_LOGGED_IN", "Akun ini sedang login di perangkat lain. Minta pengawas melakukan reset login.")
		}
	}
	token, err := a.examStore.NewToken()
	if err != nil {
		return apiErr(c, fiber.StatusInternalServerError, "SERVER", "Gagal masuk. Coba lagi")
	}
	if err := a.examStore.SaveSession(ctx, token, exam.Session{
		StudentID: p.ID.String(),
		ExamNo:    p.ExamNo,
		Name:      p.Name,
		IssuedAt:  time.Now(),
	}, 8*time.Hour); err != nil {
		return apiErr(c, fiber.StatusInternalServerError, "SERVER", "Gagal masuk. Coba lagi")
	}
	if err := a.loginQueue.Leave(ctx, p.ExamNo); err != nil {
		a.log.Warn("hapus nomor antrean login gagal", "err", err)
	}
	a.setPesertaCookie(c, token)
	return apiOK(c, fiber.Map{
		"exam_no": p.ExamNo,
		"name":    p.Name,
	})
}

// handlePesertaLoginTurn memberi posisi antrean login. Dipanggil berulang oleh
// layar tunggu, jadi hanya membaca Redis.
func (a *App) handlePesertaLoginTurn(c *fiber.Ctx) error {
	var in struct {
		ExamNo string `json:"exam_no"`
	}
	if err := c.BodyParser(&in); err != nil || in.ExamNo == "" || len(in.ExamNo) > 64 {
		return apiErr(c, fiber.StatusBadRequest, "BAD_REQUEST", "Permintaan tidak valid")
	}
	turn := a.loginQueue.Position(c.UserContext(), in.ExamNo)
	return apiOK(c, fiber.Map{"ahead": turn.Ahead, "wait_ms": turn.Wait.Milliseconds()})
}

// handlePesertaLogout menghapus sesi peserta.
func (a *App) handlePesertaLogout(c *fiber.Ctx) error {
	var in struct {
		Code string `json:"code"`
	}
	_ = c.BodyParser(&in)
	token := c.Cookies(pesertaCookie)
	if code, _ := a.settings.Get(c.UserContext(), "security.logout_code"); code != "" && token != "" {
		if strings.TrimSpace(in.Code) != code {
			return apiErr(c, fiber.StatusForbidden, "LOGOUT_CODE", "Kode logout salah")
		}
	}
	if token != "" {
		_ = a.examStore.DeleteSession(c.UserContext(), token)
	}
	c.Cookie(&fiber.Cookie{Name: pesertaCookie, Value: "", MaxAge: -1, Path: "/"})
	return apiOK(c, nil)
}

// handlePesertaSchedules mengembalikan jadwal peserta hari ini.
func (a *App) handlePesertaSchedules(c *fiber.Ctx) error {
	sess, ok := a.pesertaFromCookie(c)
	if !ok {
		return apiErr(c, fiber.StatusUnauthorized, "UNAUTHORIZED", "Silakan masuk dulu")
	}
	studentID, err := uuid.Parse(sess.StudentID)
	if err != nil {
		return apiErr(c, fiber.StatusUnauthorized, "UNAUTHORIZED", "Login tidak berlaku. Masuk lagi")
	}
	rows, err := a.exams.ListTodaySchedules(c.UserContext(), studentID)
	if err != nil {
		a.log.Error("daftar jadwal peserta gagal", "err", err)
		return apiErr(c, fiber.StatusInternalServerError, "SERVER", "Gagal memuat jadwal")
	}
	// Jadwal yang masih harus diulang mengunci jadwal lain (ulang otomatis).
	pending, err := a.pendingRetakes(c, studentID)
	if err != nil {
		a.log.Error("cek ulang otomatis gagal", "err", err)
		return apiErr(c, fiber.StatusInternalServerError, "SERVER", "Gagal memuat jadwal")
	}
	items := make([]fiber.Map, 0, len(rows))
	for _, r := range rows {
		item := fiber.Map{
			"id":             r.ID.String(),
			"name":           r.Name,
			"event_name":     r.EventName,
			"session_name":   r.MySessionName,
			"open_session":   r.OpenSessionName,
			"session_open":   r.SessionOpen,
			"room_name":      r.RoomName,
			"start_time":     r.StartTime,
			"duration_min":   r.DurationMin,
			"min_submit_min": r.MinSubmitMin,
			"use_token":      r.UseToken,
			"show_result":    r.ShowResult,
			"part_count":     r.PartCount,
			"status":         "not_started",
		}
		if r.Attempt != nil {
			item["status"] = string(r.Attempt.Status)
			item["attempt_id"] = r.Attempt.ID.String()
			if r.RetakeEnabled {
				cfg := service.ScheduleConfig{ID: r.ID, RetakeEnabled: true, KKM: r.KKM, MaxRetakes: r.MaxRetakes, AIGrading: r.AIGrading}
				if info := a.retakeInfo(c, cfg, *r.Attempt); info != nil {
					item["retake"] = info
				}
			}
		}
		for _, p := range pending {
			if p.ScheduleID == r.ID {
				// Bisa diulang sekarang: sesi dibuka dan tidak dijeda.
				item["retake_open"] = true
			}
		}
		if len(pending) > 0 && item["retake_open"] == nil && (r.Attempt == nil || r.Attempt.Status == attempt.StatusNotStarted) {
			item["locked_by"] = remedialMessage(pending[0])
		}
		items = append(items, item)
	}
	return apiOK(c, fiber.Map{"schedules": items, "server_time": time.Now()})
}

// handlePesertaResults mengembalikan riwayat hasil ujian milik peserta.
// Nilai hanya dikirim bila jadwal mengizinkan (show_result); selain itu null.
func (a *App) handlePesertaResults(c *fiber.Ctx) error {
	sess, ok := a.pesertaFromCookie(c)
	if !ok {
		return apiErr(c, fiber.StatusUnauthorized, "UNAUTHORIZED", "Silakan masuk dulu")
	}
	studentID, err := uuid.Parse(sess.StudentID)
	if err != nil {
		return apiErr(c, fiber.StatusUnauthorized, "UNAUTHORIZED", "Login tidak berlaku. Masuk lagi")
	}
	rows, err := a.exams.ListStudentResults(c.UserContext(), studentID)
	if err != nil {
		a.log.Error("daftar hasil peserta gagal", "err", err)
		return apiErr(c, fiber.StatusInternalServerError, "SERVER", "Gagal memuat hasil ujian")
	}
	items := make([]fiber.Map, 0, len(rows))
	for _, r := range rows {
		var score *float64
		if r.ShowResult {
			score = r.Score
		}
		items = append(items, fiber.Map{
			"attempt_id":   r.AttemptID.String(),
			"schedule_id":  r.ScheduleID.String(),
			"name":         r.ScheduleName,
			"event_name":   r.EventName,
			"duration_min": r.DurationMin,
			"status":       r.Status,
			"show_result":  r.ShowResult,
			"score":        score,
			"started_at":   r.StartedAt,
			"submitted_at": r.SubmittedAt,
		})
	}
	return apiOK(c, fiber.Map{"results": items})
}

// handlePesertaValidateToken memvalidasi token jadwal.
func (a *App) handlePesertaValidateToken(c *fiber.Ctx) error {
	sess, ok := a.pesertaFromCookie(c)
	if !ok {
		return apiErr(c, fiber.StatusUnauthorized, "UNAUTHORIZED", "Silakan masuk dulu")
	}
	var in struct {
		ScheduleID string `json:"schedule_id"`
		Token      string `json:"token"`
	}
	if err := c.BodyParser(&in); err != nil {
		return apiErr(c, fiber.StatusBadRequest, "BAD_REQUEST", "Permintaan tidak valid")
	}
	scheduleID, err := uuid.Parse(in.ScheduleID)
	if err != nil {
		return apiErr(c, fiber.StatusBadRequest, "BAD_REQUEST", "Jadwal tidak valid")
	}
	studentID, err := uuid.Parse(sess.StudentID)
	if err != nil {
		return apiErr(c, fiber.StatusUnauthorized, "UNAUTHORIZED", "Login tidak berlaku. Masuk lagi")
	}
	if ok, err := a.requireEnrolled(c, scheduleID, studentID); !ok {
		return err
	}
	place, err := a.exams.StudentPlacement(c.UserContext(), scheduleID, studentID)
	if err != nil {
		a.log.Error("sesi peserta gagal dibaca", "err", err)
		return apiErr(c, fiber.StatusInternalServerError, "SERVER", "Gagal memeriksa token")
	}
	att, err := a.exams.EnsureAttempt(c.UserContext(), scheduleID, studentID, place)
	if err != nil {
		a.log.Error("buat attempt gagal", "err", err)
		return apiErr(c, fiber.StatusInternalServerError, "SERVER", "Gagal memeriksa token")
	}
	if _, ok, err := a.checkExamToken(c, scheduleID, att, in.Token); !ok {
		return err
	}
	return apiOK(c, nil)
}

// checkExamToken memeriksa token ujian global.
// Lolos tanpa token bila jadwal tidak wajib token atau peserta sudah mulai
// (melanjutkan ujian). ok=false berarti respons penolakan sudah ditulis.
func (a *App) checkExamToken(c *fiber.Ctx, scheduleID uuid.UUID, att service.Attempt, token string) (uuid.UUID, bool, error) {
	// Percobaan ulang tidak meminta token lagi (ulang otomatis, keputusan E).
	if att.Status != attempt.StatusNotStarted || att.TryNo > 1 {
		return uuid.Nil, true, nil
	}
	uses, err := a.exams.ScheduleUsesToken(c.UserContext(), scheduleID)
	if err != nil {
		return uuid.Nil, false, a.gagalData(c, err, fiber.StatusNotFound, "NOT_FOUND", "Jadwal tidak ditemukan")
	}
	if !uses {
		return uuid.Nil, true, nil
	}
	id, err := a.tokens.Accept(c.UserContext(), token)
	switch {
	case err == nil:
		return id, true, nil
	case errors.Is(err, service.ErrTokenExpired):
		return uuid.Nil, false, apiErr(c, fiber.StatusForbidden, "TOKEN_EXPIRED", "Token sudah berganti. Minta token terbaru ke pengawas")
	case errors.Is(err, service.ErrTokenInvalid):
		return uuid.Nil, false, apiErr(c, fiber.StatusForbidden, "TOKEN_INVALID", "Token tidak valid")
	}
	a.log.Error("cek token gagal", "err", err)
	return uuid.Nil, false, apiErr(c, fiber.StatusInternalServerError, "SERVER", "Gagal memeriksa token")
}

// requireEnrolled menolak peserta yang tidak terdaftar di jadwal.
// Hasil pertama false berarti respons penolakan sudah ditulis dan
// handler wajib berhenti dengan mengembalikan error kedua (bisa nil,
// karena apiErr mengembalikan nil setelah JSON berhasil ditulis).
func (a *App) requireEnrolled(c *fiber.Ctx, scheduleID, studentID uuid.UUID) (bool, error) {
	ok, err := a.exams.IsEnrolled(c.UserContext(), scheduleID, studentID)
	if err != nil {
		a.log.Error("cek pendaftaran peserta gagal", "err", err)
		return false, apiErr(c, fiber.StatusInternalServerError, "SERVER", "Gagal memeriksa jadwal")
	}
	if !ok {
		return false, apiErr(c, fiber.StatusForbidden, "NOT_ENROLLED", "Kamu tidak terdaftar di jadwal ini")
	}
	return true, nil
}

// handlePesertaStart memulai attempt peserta.
func (a *App) handlePesertaStart(c *fiber.Ctx) error {
	sess, ok := a.pesertaFromCookie(c)
	if !ok {
		return apiErr(c, fiber.StatusUnauthorized, "UNAUTHORIZED", "Silakan masuk dulu")
	}
	var in struct {
		ScheduleID string `json:"schedule_id"`
		Token      string `json:"token"`
	}
	if err := c.BodyParser(&in); err != nil {
		return apiErr(c, fiber.StatusBadRequest, "BAD_REQUEST", "Permintaan tidak valid")
	}
	scheduleID, err := uuid.Parse(in.ScheduleID)
	if err != nil {
		return apiErr(c, fiber.StatusBadRequest, "BAD_REQUEST", "Jadwal tidak valid")
	}
	studentID, err := uuid.Parse(sess.StudentID)
	if err != nil {
		return apiErr(c, fiber.StatusUnauthorized, "UNAUTHORIZED", "Login tidak berlaku. Masuk lagi")
	}
	cfg, err := a.exams.GetScheduleConfig(c.UserContext(), scheduleID)
	if err != nil {
		return a.gagalData(c, err, fiber.StatusNotFound, "NOT_FOUND", "Jadwal tidak ditemukan")
	}
	if ok, err := a.requireEnrolled(c, scheduleID, studentID); !ok {
		return err
	}
	place, err := a.exams.StudentPlacement(c.UserContext(), scheduleID, studentID)
	if err != nil {
		a.log.Error("sesi peserta gagal dibaca", "err", err)
		return apiErr(c, fiber.StatusInternalServerError, "SERVER", "Gagal memulai ujian")
	}
	// Peserta baru hanya bisa mulai saat sesinya dibuka; yang sudah
	// mengerjakan tetap bisa melanjutkan walau sesinya ditutup.
	cur, err := a.exams.FindAttempt(c.UserContext(), scheduleID, studentID)
	if err != nil {
		a.log.Error("attempt gagal dibaca", "err", err)
		return apiErr(c, fiber.StatusInternalServerError, "SERVER", "Gagal memulai ujian")
	}
	if cur == nil || cur.Status == attempt.StatusNotStarted {
		block, berr := a.remedialBlock(c, studentID, scheduleID)
		if berr != nil {
			a.log.Error("cek ulang otomatis gagal", "err", berr)
			return apiErr(c, fiber.StatusInternalServerError, "SERVER", "Gagal memulai ujian")
		}
		if block != nil {
			return apiErr(c, fiber.StatusConflict, "REMEDIAL_PENDING", remedialMessage(*block))
		}
		if !place.CanStart() {
			if place.OpenSessionID == uuid.Nil {
				return apiErr(c, fiber.StatusConflict, "NOT_OPEN", "Ujian belum dibuka pengawas. Tunggu arahan pengawas.")
			}
			return apiErr(c, fiber.StatusConflict, "OTHER_SESSION",
				"Ujian sedang dibuka untuk "+place.OpenSessionName+". Sesimu "+place.SessionName+".")
		}
		if a.schedulePaused(c, scheduleID.String()) {
			return apiErr(c, fiber.StatusConflict, "PAUSED", "Ujian sedang dijeda pengawas. Tunggu sebentar.")
		}
	}
	att, err := a.exams.EnsureAttempt(c.UserContext(), scheduleID, studentID, place)
	if err != nil {
		a.log.Error("buat attempt gagal", "err", err)
		return apiErr(c, fiber.StatusInternalServerError, "SERVER", "Gagal memulai ujian")
	}
	// Token hanya diminta saat pertama mulai; peserta yang melanjutkan
	// ujian (login ulang, perangkat mati) tidak perlu token lagi.
	tokenID, ok, err := a.checkExamToken(c, scheduleID, att, in.Token)
	if !ok {
		return err
	}
	if att.Status == attempt.StatusSubmitted || att.Status == attempt.StatusGraded {
		// Sesi tidak diikat ke attempt yang sudah selesai agar peserta
		// tidak bisa kembali ke layar soal.
		return apiErr(c, fiber.StatusConflict, "ALREADY_SUBMITTED", "Kamu sudah menyelesaikan ujian ini")
	}
	if att.Status != attempt.StatusNotStarted {
		// Melanjutkan ujian, mungkin di perangkat lain yang jamnya berbeda:
		// nomor urut kiriman lama tidak boleh membuat jawaban baru ditolak.
		if err := a.exams.ResetAnswerSeq(c.UserContext(), att.ID); err != nil {
			a.log.Warn("reset nomor urut jawaban gagal", "err", err, "attempt", att.ID)
		}
	}
	if att.Status == attempt.StatusNotStarted {
		att, err = a.exams.StartAttempt(c.UserContext(), att.ID,
			time.Duration(cfg.DurationMin)*time.Minute,
			time.Duration(cfg.MinSubmitMin)*time.Minute)
		if err != nil {
			a.log.Error("mulai attempt gagal", "err", err)
			return apiErr(c, fiber.StatusInternalServerError, "SERVER", "Gagal memulai ujian")
		}
		a.tokens.CountUse(c.UserContext(), tokenID)
	}
	if err := a.examStore.SaveSession(c.UserContext(), c.Cookies(pesertaCookie), exam.Session{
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
	})
}

// handlePesertaPaket mengembalikan soal per part.
func (a *App) handlePesertaPaket(c *fiber.Ctx) error {
	sess, ok := a.pesertaFromCookie(c)
	if !ok {
		return apiErr(c, fiber.StatusUnauthorized, "UNAUTHORIZED", "Silakan masuk dulu")
	}
	scheduleID, err := uuid.Parse(sess.ScheduleID)
	if err != nil {
		return apiErr(c, fiber.StatusBadRequest, "BAD_REQUEST", "Data login tidak lengkap. Masuk lagi")
	}
	paket, err := a.exams.GetPaket(c.UserContext(), scheduleID, paketTTL)
	if err != nil {
		a.log.Error("ambil paket gagal", "err", err)
		return apiErr(c, fiber.StatusInternalServerError, "SERVER", "Gagal memuat soal")
	}
	shuffleOpt, shuffleQ := false, false
	if cfg, cerr := a.exams.GetScheduleConfig(c.UserContext(), scheduleID); cerr == nil {
		shuffleOpt, shuffleQ = cfg.ShuffleOpt, cfg.ShuffleQ
	}
	// Percobaan ulang memakai urutan soal dan opsi baru (peserta_order.go).
	tryNo := a.sessionTryNo(c, sess)
	parts := make([]fiber.Map, 0, len(paket.Parts))
	for _, p := range paket.Parts {
		qs := make([]fiber.Map, 0, len(p.Questions))
		for _, q := range p.Questions {
			qs = append(qs, fiber.Map{
				"id":      q.ID,
				"type":    q.Type,
				"payload": sanitizePayloadTry(q.Payload, sess.AttemptID, tryNo, q.ID, shuffleOpt),
			})
		}
		if seed, shuffle := orderSeed(sess.AttemptID, tryNo, p.BankID, len(qs), shuffleQ); shuffle {
			seededShuffle(len(qs), seed, func(i, j int) { qs[i], qs[j] = qs[j], qs[i] })
		}
		parts = append(parts, fiber.Map{
			"index":     p.Index,
			"bank_id":   p.BankID,
			"bank_name": p.BankName,
			"weight":    p.Weight,
			"questions": qs,
		})
	}
	return apiOK(c, fiber.Map{"parts": parts, "try_no": tryNo})
}

// sessionTryNo adalah nomor percobaan attempt sesi peserta (1 bila belum ada).
func (a *App) sessionTryNo(c *fiber.Ctx, sess pesertaSession) int32 {
	id, err := uuid.Parse(sess.AttemptID)
	if err != nil {
		return 1
	}
	att, err := a.exams.GetAttempt(c.UserContext(), id)
	if err != nil {
		return 1
	}
	return max(att.TryNo, 1)
}

// maxAnswerBody adalah batas ukuran body simpan jawaban.
const maxAnswerBody = 64 << 10

// handlePesertaAnswer menyimpan satu jawaban.
func (a *App) handlePesertaAnswer(c *fiber.Ctx) error {
	return a.savePesertaAnswer(c, false)
}

// savePesertaAnswer memvalidasi dan menyimpan jawaban/ragu-ragu.
//
// Part soal, status attempt, dan tenggat diturunkan dari server; nilai
// part_index kiriman klien diabaikan.
func (a *App) savePesertaAnswer(c *fiber.Ctx, doubtfulOnly bool) error {
	sess, ok := a.pesertaFromCookie(c)
	if !ok {
		return apiErr(c, fiber.StatusUnauthorized, "UNAUTHORIZED", "Silakan masuk dulu")
	}
	if len(c.Body()) > maxAnswerBody {
		return apiErr(c, fiber.StatusRequestEntityTooLarge, "TOO_LARGE", "Jawaban terlalu besar")
	}
	var in struct {
		QuestionID string          `json:"question_id"`
		Answer     json.RawMessage `json:"answer"`
		Doubtful   bool            `json:"doubtful"`
		Version    int64           `json:"version"`
		// TryNo adalah percobaan tempat jawaban dibuat; kosong dianggap 1.
		TryNo int32 `json:"try_no"`
	}
	if err := c.BodyParser(&in); err != nil {
		return apiErr(c, fiber.StatusBadRequest, "BAD_REQUEST", "Permintaan tidak valid")
	}
	attemptID, err := uuid.Parse(sess.AttemptID)
	if err != nil {
		return apiErr(c, fiber.StatusBadRequest, "BAD_REQUEST", "Data login tidak lengkap. Masuk lagi")
	}
	questionID, err := uuid.Parse(in.QuestionID)
	if err != nil {
		return apiErr(c, fiber.StatusBadRequest, "BAD_REQUEST", "Soal tidak valid")
	}
	v, err := a.exams.SaveAnswerChecked(c.UserContext(), service.AnswerInput{
		AttemptID:  attemptID,
		QuestionID: questionID,
		Answer:     categorizeAnswerToKey(in.Answer, questionSeed(sess.AttemptID, max(in.TryNo, 1), questionID.String())),
		Doubtful:   in.Doubtful,
		ClientSeq:  in.Version,
		TryNo:      max(in.TryNo, 1),
	})
	switch {
	case err == nil:
	case errors.Is(err, service.ErrStaleTry):
		// Jawaban dari percobaan sebelumnya yang masih tertahan di perangkat.
		return apiErr(c, fiber.StatusConflict, "STALE_TRY", "Percobaan ini sudah berganti. Halaman memuat ulang soal.")
	case errors.Is(err, service.ErrStaleAnswer):
		// Kiriman ini lebih lama dari yang tersimpan. Bukan sukses: klien
		// memuat ulang jawaban dari server.
		return apiErr(c, fiber.StatusConflict, "STALE", "Jawaban di server lebih baru. Halaman memuat ulang jawabanmu.")
	case errors.Is(err, service.ErrAnswerClosed), errors.Is(err, service.ErrAttemptNotFound):
		return apiErr(c, fiber.StatusConflict, "INVALID_STATE", "Ujian sudah ditutup; jawaban tidak dapat diubah")
	case errors.Is(err, service.ErrQuestionNotInPart):
		return apiErr(c, fiber.StatusConflict, "WRONG_PART", "Soal ini tidak ada di part yang sedang dikerjakan")
	case errors.Is(err, question.ErrBadAnswer):
		return apiErr(c, fiber.StatusBadRequest, "BAD_ANSWER", "Format jawaban tidak valid")
	default:
		a.log.Error("simpan jawaban gagal", "err", err)
		return apiErr(c, fiber.StatusInternalServerError, "SERVER", "Gagal menyimpan jawaban")
	}
	if doubtfulOnly {
		return apiOK(c, fiber.Map{"doubtful": in.Doubtful, "version": v})
	}
	return apiOK(c, fiber.Map{"version": v})
}

// handlePesertaAnswers mengembalikan jawaban tersimpan.
func (a *App) handlePesertaAnswers(c *fiber.Ctx) error {
	sess, ok := a.pesertaFromCookie(c)
	if !ok {
		return apiErr(c, fiber.StatusUnauthorized, "UNAUTHORIZED", "Silakan masuk dulu")
	}
	attemptID, err := uuid.Parse(sess.AttemptID)
	if err != nil {
		return apiErr(c, fiber.StatusBadRequest, "BAD_REQUEST", "Data login tidak lengkap. Masuk lagi")
	}
	rows, err := a.exams.ListAnswers(c.UserContext(), attemptID)
	if err != nil {
		return apiErr(c, fiber.StatusInternalServerError, "SERVER", "Gagal memuat jawaban")
	}
	tryNo := a.sessionTryNo(c, sess)
	items := make([]fiber.Map, 0, len(rows))
	for _, r := range rows {
		items = append(items, fiber.Map{
			"question_id": r.QuestionID.String(),
			"part_index":  r.PartIndex,
			"answer":      categorizeAnswerToClient(r.Answer, questionSeed(sess.AttemptID, tryNo, r.QuestionID.String())),
			"doubtful":    r.Doubtful,
			"version":     r.Version,
		})
	}
	return apiOK(c, fiber.Map{"answers": items, "try_no": tryNo})
}

// handlePesertaDoubtful menandai ragu-ragu.
func (a *App) handlePesertaDoubtful(c *fiber.Ctx) error {
	return a.savePesertaAnswer(c, true)
}

// handlePesertaNextPart memindahkan attempt ke part berikutnya.
func (a *App) handlePesertaNextPart(c *fiber.Ctx) error {
	sess, ok := a.pesertaFromCookie(c)
	if !ok {
		return apiErr(c, fiber.StatusUnauthorized, "UNAUTHORIZED", "Silakan masuk dulu")
	}
	attemptID, err := uuid.Parse(sess.AttemptID)
	if err != nil {
		return apiErr(c, fiber.StatusBadRequest, "BAD_REQUEST", "Data login tidak lengkap. Masuk lagi")
	}
	scheduleID, _ := uuid.Parse(sess.ScheduleID)
	cfg, err := a.exams.GetScheduleConfig(c.UserContext(), scheduleID)
	if err != nil {
		return a.gagalData(c, err, fiber.StatusNotFound, "NOT_FOUND", "Jadwal tidak ditemukan")
	}
	// ?continue=1 menutup layar transisi dan melanjutkan ke part berikutnya.
	ev := attempt.EventPartDone
	if c.Query("continue") == "1" {
		ev = attempt.EventTransition
		if a.schedulePaused(c, sess.ScheduleID) {
			return apiErr(c, fiber.StatusConflict, "PAUSED", "Ujian sedang dijeda pengawas. Tunggu sebentar.")
		}
		if left := a.transitionLeft(c, sess.AttemptID, cfg.TransitionSec); left > 0 {
			return apiErr(c, fiber.StatusConflict, "TRANSITION_WAIT",
				fmt.Sprintf("Tunggu %d detik sebelum melanjutkan.", left))
		}
	} else if !cfg.AllowVoid {
		cur, gerr := a.exams.GetAttempt(c.UserContext(), attemptID)
		if gerr == nil {
			if empty, uerr := a.unansweredInPart(c, scheduleID, attemptID, cur.CurrentPart); uerr == nil && empty > 0 {
				return apiErr(c, fiber.StatusConflict, "VOID_NOT_ALLOWED",
					fmt.Sprintf("Masih ada %d soal belum dijawab. Semua soal wajib dijawab.", empty))
			}
		}
	}
	att, err := a.exams.ApplyEvent(c.UserContext(), attemptID, ev, 0)
	if err != nil {
		if errors.Is(err, attempt.ErrLastPart) {
			return apiErr(c, fiber.StatusConflict, "LAST_PART", "Ini part terakhir. Tekan Selesai untuk mengumpulkan ujian.")
		}
		return a.gagalData(c, err, fiber.StatusConflict, "INVALID_STATE", "Tidak dapat pindah part")
	}
	if ev == attempt.EventPartDone {
		a.rdb.Set(c.UserContext(), transitionKey(sess.AttemptID), time.Now().UnixMilli(), 24*time.Hour)
	}
	return apiOK(c, fiber.Map{"status": string(att.Status), "current_part": att.CurrentPart})
}

// handlePesertaBlur mencatat kehilangan fokus.
func (a *App) handlePesertaBlur(c *fiber.Ctx) error {
	sess, ok := a.pesertaFromCookie(c)
	if !ok {
		return apiErr(c, fiber.StatusUnauthorized, "UNAUTHORIZED", "Silakan masuk dulu")
	}
	attemptID, err := uuid.Parse(sess.AttemptID)
	if err != nil {
		return apiErr(c, fiber.StatusBadRequest, "BAD_REQUEST", "Data login tidak lengkap. Masuk lagi")
	}
	ctx := c.UserContext()
	att, err := a.exams.ApplyBlur(ctx, attemptID,
		a.settings.GetBool(ctx, "security.auto_block"), a.settings.GetInt(ctx, "security.max_blur"))
	if err != nil {
		return a.gagalData(c, err, fiber.StatusConflict, "INVALID_STATE", "Catatan keluar halaman tidak bisa disimpan")
	}
	// Terjemahan browser dihitung sebagai keluar layar (keputusan F) dan
	// dicatat terpisah supaya pengawas tahu sebabnya.
	kind := c.Query("jenis")
	switch kind {
	case "tersembunyi", "layar_penuh", "fokus":
	default:
		kind = ""
	}
	if c.Query("sebab") == "terjemah" {
		kind = "terjemah"
		if err := a.exams.LogTranslate(ctx, attemptID); err != nil {
			a.log.Warn("catat terjemahan gagal", "err", err, "attempt", attemptID)
		}
	}
	// Jenis dan browser dicatat di log supaya laporan salah deteksi dari HP
	// tertentu bisa ditelusuri.
	ua := c.Get(fiber.HeaderUserAgent)
	if len(ua) > 200 {
		ua = ua[:200]
	}
	a.log.Info("keluar halaman dicatat", "attempt", attemptID, "jenis", kind, "ua", ua, "jumlah", att.BlurCount)
	return apiOK(c, fiber.Map{"blur_count": att.BlurCount, "blocked": att.Blocked})
}

// handlePesertaFinish menyelesaikan ujian.
func (a *App) handlePesertaFinish(c *fiber.Ctx) error {
	sess, ok := a.pesertaFromCookie(c)
	if !ok {
		return apiErr(c, fiber.StatusUnauthorized, "UNAUTHORIZED", "Silakan masuk dulu")
	}
	attemptID, err := uuid.Parse(sess.AttemptID)
	if err != nil {
		return apiErr(c, fiber.StatusBadRequest, "BAD_REQUEST", "Data login tidak lengkap. Masuk lagi")
	}
	scheduleID, err := uuid.Parse(sess.ScheduleID)
	if err != nil {
		return apiErr(c, fiber.StatusBadRequest, "BAD_REQUEST", "Data login tidak lengkap. Masuk lagi")
	}
	// Nomor antrean tidak dihapus setelah berhasil, supaya kiriman ulang karena
	// balasannya hilang tidak mengantre lagi.
	if turn := a.finishQueue.Enter(c.UserContext(), sess.AttemptID); turn.Ahead > 0 {
		return c.Status(fiber.StatusAccepted).JSON(fiber.Map{
			"ok": false, "code": "QUEUED", "error": "Server sedang ramai. Jawabanmu tetap tersimpan. Tunggu sebentar, lalu kumpulkan lagi.",
			"ahead": turn.Ahead, "wait_ms": turn.Wait.Milliseconds(),
		})
	}
	a.finishing.Add(1)
	leave := sync.OnceFunc(func() { a.finishing.Add(-1) })
	defer leave()
	cfg, err := a.exams.GetScheduleConfig(c.UserContext(), scheduleID)
	if err != nil {
		return a.gagalData(c, err, fiber.StatusNotFound, "NOT_FOUND", "Jadwal tidak ditemukan")
	}
	var in struct {
		// Auto: dikirim halaman ujian karena hitung mundurnya habis.
		Auto bool `json:"auto"`
	}
	_ = c.BodyParser(&in)
	// Submit otomatis saat waktu habis tidak terkena aturan wajib jawab.
	if in.Auto || !cfg.AllowVoid {
		cur, gerr := a.exams.GetAttempt(c.UserContext(), attemptID)
		if gerr != nil {
			a.log.Error("attempt gagal dibaca", "err", gerr, "attempt", attemptID)
			return apiErr(c, fiber.StatusInternalServerError, "SERVER", "Gagal menyelesaikan ujian")
		}
		open := cur.Status != attempt.StatusSubmitted && cur.Status != attempt.StatusGraded && !timeUp(cur, time.Now())
		// Hitung mundur di HP bisa tertinggal bila pengawas menambah waktu
		// atau menjeda saat HP offline. Halaman mengambil tenggat baru.
		if open && in.Auto {
			return apiErr(c, fiber.StatusConflict, "NOT_YET", "Waktu ujian belum habis")
		}
		if open && !cfg.AllowVoid {
			if empty, uerr := a.unansweredInPart(c, scheduleID, attemptID, cur.CurrentPart); uerr == nil && empty > 0 {
				return apiErr(c, fiber.StatusConflict, "VOID_NOT_ALLOWED",
					fmt.Sprintf("Masih ada %d soal belum dijawab. Semua soal wajib dijawab.", empty))
			}
		}
	}
	resent := false
	att, err := a.exams.ApplyEvent(c.UserContext(), attemptID, attempt.EventSubmit,
		time.Duration(cfg.MinSubmitMin)*time.Minute)
	if err != nil {
		if errors.Is(err, attempt.ErrMinSubmit) {
			return a.minTimeError(c, attemptID, cfg.MinSubmitMin)
		}
		if !errors.Is(err, attempt.ErrInvalidTransition) {
			a.log.Error("submit gagal", "err", err, "attempt", attemptID)
			return apiErr(c, fiber.StatusInternalServerError, "SERVER", "Gagal menyelesaikan ujian")
		}
		// Sudah dikumpulkan (klik ganda, atau kirim ulang setelah koneksi
		// putus): balas seperti submit yang berhasil.
		cur, gerr := a.exams.GetAttempt(c.UserContext(), attemptID)
		if gerr != nil {
			return a.gagalData(c, gerr, fiber.StatusConflict, "INVALID_STATE", "Ujian tidak dapat diselesaikan")
		}
		if cur.Status != attempt.StatusSubmitted && cur.Status != attempt.StatusGraded {
			return apiErr(c, fiber.StatusConflict, "INVALID_STATE", "Ujian tidak dapat diselesaikan")
		}
		att, resent = cur, true
	}
	leave()
	// Attempt sudah tersimpan sebagai dikumpulkan. Nilainya dihitung Grader;
	// saat ramai siswa dibalas dulu dan nilainya diambil lewat /status. Bila
	// penilaian gagal, nilai tidak ditampilkan (bukan 0) dan worker mengulang.
	var scoreOut *float64
	grading := ""
	switch {
	case att.Status == attempt.StatusGraded && att.Score != nil:
		scoreOut = att.Score
	case !resent || a.gradingState(c, attemptID) == gradingWaiting:
		job := a.grader.Submit(attemptID)
		score, done := job.Wait(gradeWait)
		switch {
		case !done:
			grading = gradingWaiting
		case job.AIQueued():
			grading = gradingAIPending
		case score == nil:
			grading = a.gradingState(c, attemptID)
		default:
			scoreOut = score
		}
	default:
		grading = a.gradingState(c, attemptID)
	}
	// Ulang otomatis: nilai selalu ditampilkan (keputusan 4). score adalah
	// nilai percobaan ini; retake.score nilai akhir (tertinggi).
	var retake fiber.Map
	status := string(att.Status)
	if cfg.RetakeEnabled {
		if fresh, ferr := a.exams.GetAttempt(c.UserContext(), attemptID); ferr == nil {
			retake = a.retakeInfo(c, cfg, fresh)
			status = string(fresh.Status)
			if retake != nil {
				retake["final_score"] = fresh.Score
				// Kiriman ulang setelah dinilai: att.Score berisi nilai
				// tertinggi, jadi nilai percobaan ini dihitung lagi.
				if att.Status == attempt.StatusGraded {
					if res, eerr := a.exams.Evaluate(c.UserContext(), attemptID); eerr == nil && !res.NeedsManual {
						scoreOut = &res.Score
					}
				}
			}
		}
	}
	showResult := cfg.ShowResult || retake != nil
	if !showResult {
		scoreOut = nil
	}
	return apiOK(c, fiber.Map{
		"status":      status,
		"show_result": showResult,
		"score":       scoreOut,
		"retake":      retake,
		"grading":     grading,
	})
}

// timeUp melaporkan apakah waktu peserta habis menurut server, dengan
// kelonggaran 5 detik untuk selisih jam HP.
func timeUp(att service.Attempt, now time.Time) bool {
	return att.DeadlineAt != nil && att.PausedAt == nil && !now.Before(att.DeadlineAt.Add(-5*time.Second))
}

// minTimeError membalas penolakan MIN_TIME beserta jam ujian boleh
// dikumpulkan (submit_open_at) dan sisa menitnya.
func (a *App) minTimeError(c *fiber.Ctx, attemptID uuid.UUID, minSubmitMin int32) error {
	msg := "Waktu minimum pengerjaan belum terpenuhi"
	var openAt *time.Time
	if cur, err := a.exams.GetAttempt(c.UserContext(), attemptID); err == nil {
		openAt = submitOpenAt(cur.StartedAt, minSubmitMin)
	}
	if openAt != nil {
		msg = minTimeMessage(*openAt, time.Now())
	}
	return c.Status(fiber.StatusConflict).JSON(fiber.Map{
		"ok":             false,
		"code":           "MIN_TIME",
		"error":          msg,
		"submit_open_at": openAt,
	})
}

// handlePesertaStatus mengembalikan status attempt.
func (a *App) handlePesertaStatus(c *fiber.Ctx) error {
	sess, ok := a.pesertaFromCookie(c)
	if !ok {
		return apiErr(c, fiber.StatusUnauthorized, "UNAUTHORIZED", "Silakan masuk dulu")
	}
	if sess.AttemptID == "" {
		// Sudah login tapi belum memulai ujian.
		return apiOK(c, fiber.Map{"status": "none", "server_time": time.Now()})
	}
	attemptID, err := uuid.Parse(sess.AttemptID)
	if err != nil {
		return apiErr(c, fiber.StatusBadRequest, "BAD_REQUEST", "Data login tidak lengkap. Masuk lagi")
	}
	att, err := a.exams.GetAttempt(c.UserContext(), attemptID)
	if err != nil {
		return a.gagalData(c, err, fiber.StatusNotFound, "NOT_FOUND", "Data ujianmu tidak ditemukan")
	}
	remaining := int64(0)
	if att.DeadlineAt != nil {
		ref := time.Now()
		if att.PausedAt != nil {
			ref = *att.PausedAt
		}
		remaining = int64(att.DeadlineAt.Sub(ref).Seconds())
		if remaining < 0 {
			remaining = 0
		}
	}
	// Nilai hanya ditampilkan bila jadwal mengizinkan (view_result).
	showResult, allowVoid := false, true
	transitionLeft := int64(0)
	var openAt *time.Time
	var retake fiber.Map
	if cfg, cerr := a.exams.RecentScheduleView(c.UserContext(), att.ScheduleID); cerr != nil {
		a.log.Warn("setelan jadwal gagal dibaca", "err", cerr, "schedule", att.ScheduleID)
	} else {
		showResult, allowVoid = cfg.ShowResult, cfg.AllowVoid
		if cfg.Retake {
			retake = retakeData(cfg.ScheduleConfig, att)
			showResult = true // ulang otomatis selalu menampilkan nilai
		}
		openAt = submitOpenAt(att.StartedAt, cfg.MinSubmitMin)
		if att.Status == attempt.StatusTransition {
			transitionLeft = a.transitionLeft(c, sess.AttemptID, cfg.TransitionSec)
		}
	}
	var scoreOut *float64
	if showResult && att.Score != nil {
		scoreOut = att.Score
	}
	var broadcast json.RawMessage
	if b, berr := a.rdb.Get(c.UserContext(), broadcastKey(att.ScheduleID.String())).Bytes(); berr == nil {
		broadcast = b
	}
	grading := ""
	if att.Status == attempt.StatusSubmitted {
		grading = a.gradingState(c, attemptID)
		if grading == gradingAIPending && retake != nil {
			// Siswa menunggu nilai di layar Selesai: pekerjaannya didahulukan.
			_ = a.ai.Boost(c.UserContext(), attemptID)
		}
	}
	return apiOK(c, fiber.Map{
		"broadcast":       broadcast,
		"attempt_id":      sess.AttemptID,
		"status":          string(att.Status),
		"current_part":    att.CurrentPart,
		"blur_count":      att.BlurCount,
		"blocked":         att.Blocked,
		"remaining_sec":   remaining,
		"server_time":     time.Now(),
		"deadline_at":     att.DeadlineAt,
		"submitted_at":    att.SubmittedAt,
		"show_result":     showResult,
		"score":           scoreOut,
		"finish_text":     a.finishText(c),
		"submit_open_at":  openAt,
		"allow_void":      allowVoid,
		"transition_left": transitionLeft,
		"retake":          retake,
		"try_no":          max(att.TryNo, 1),
		"grading":         grading,
	})
}

// Isi field grading: kosong berarti nilainya sudah ada, atau menunggu guru.
const (
	gradingWaiting   = "pending"    // sudah dikumpulkan, nilainya belum dihitung
	gradingAIPending = "ai_pending" // jawaban uraian masih dinilai AI
)

// gradeWait adalah lama balasan kumpulkan menunggu nilai. Saat sepi nilai
// selesai jauh sebelum ini, jadi siswa langsung melihatnya.
const gradeWait = 1500 * time.Millisecond

func (a *App) gradingState(c *fiber.Ctx, attemptID uuid.UUID) string {
	aiOpen, waiting, err := a.ai.Progress(c.UserContext(), attemptID)
	switch {
	case err != nil:
		return ""
	case aiOpen:
		return gradingAIPending
	case waiting:
		return gradingWaiting
	}
	return ""
}

// browserAllowed mencocokkan User-Agent dengan daftar browser yang diizinkan.
// Daftar kosong berarti semua browser boleh.
func (a *App) browserAllowed(c *fiber.Ctx) bool {
	raw, _ := a.settings.Get(c.UserContext(), "security.browser_agents")
	var list []string
	if err := json.Unmarshal([]byte(raw), &list); err != nil {
		return true
	}
	ua := strings.ToLower(c.Get(fiber.HeaderUserAgent))
	allowed := false
	for _, s := range list {
		s = strings.ToLower(strings.TrimSpace(s))
		if s == "" {
			continue
		}
		allowed = true
		if strings.Contains(ua, s) {
			return true
		}
	}
	return !allowed
}
