package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/gofiber/contrib/websocket"
	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"

	"nalar/internal/domain/attempt"
	"nalar/internal/http/authmw"
	"nalar/internal/monitor"
)

// registerMonitorRoutes mendaftarkan rute monitor realtime.
func (a *App) registerMonitorRoutes(admin fiber.Router) {
	admin.Get("/monitor/ws", a.requirePerm("monitor.view"), websocket.New(a.handleMonitorWS))
	admin.Get("/monitor/snapshot", a.requirePerm("monitor.view"), a.handleMonitorSnapshot)
	admin.Post("/monitor/reset", a.requirePerm("monitor.reset"), a.handleMonitorReset)
	admin.Post("/monitor/unblock", a.requirePerm("monitor.reset"), a.handleMonitorUnblock)
	admin.Post("/monitor/extend", a.requirePerm("monitor.reset"), a.handleMonitorExtend)
	admin.Post("/monitor/reset-login", a.requirePerm("monitor.reset"), a.handleMonitorResetLogin)
	admin.Post("/monitor/broadcast", a.requirePerm("monitor.view"), a.handleMonitorBroadcast)
	admin.Get("/monitor/not-started", a.requirePerm("monitor.view"), a.handleMonitorNotStarted)
	admin.Post("/monitor/reset-login-all", a.requirePerm("monitor.reset"), a.handleMonitorResetLoginAll)
	admin.Post("/monitor/force-finish", a.requirePerm("monitor.finish"), a.handleMonitorForceFinish)
	admin.Post("/monitor/pause", a.requirePerm("jadwal.pause"), a.handleMonitorPause(true))
	admin.Post("/monitor/resume", a.requirePerm("jadwal.pause"), a.handleMonitorPause(false))
}

// handleMonitorResetLoginAll menghapus sesi login seluruh peserta.
func (a *App) handleMonitorResetLoginAll(c *fiber.Ctx) error {
	n, err := a.examStore.DeleteAllStudentSessions(c.UserContext())
	if err != nil {
		a.log.Error("reset login semua gagal", "err", err)
		return apiErr(c, fiber.StatusInternalServerError, "SERVER", "Gagal reset login")
	}
	a.audit(c, "monitor.reset_login_all", "", map[string]any{"sessions": n})
	return apiOK(c, fiber.Map{"sessions": n})
}

// handleMonitorForceFinish menyelesaikan paksa attempt peserta lalu menilai.
func (a *App) handleMonitorForceFinish(c *fiber.Ctx) error {
	attemptID, err := uuid.Parse(c.FormValue("attempt_id"))
	if err != nil {
		return apiErr(c, fiber.StatusBadRequest, "BAD_REQUEST", "Attempt tidak valid")
	}
	ctx := c.UserContext()
	cur, err := a.exams.GetAttempt(ctx, attemptID)
	if err != nil {
		return apiErr(c, fiber.StatusNotFound, "NOT_FOUND", "Attempt tidak ditemukan")
	}
	// Attempt yang dijeda dilanjutkan dulu agar bisa diselesaikan.
	if cur.Status == attempt.StatusPaused {
		if _, err := a.exams.ApplyEvent(ctx, attemptID, attempt.EventResume, 0); err != nil {
			return apiErr(c, fiber.StatusConflict, "INVALID_STATE", "Ujian tidak dapat diselesaikan")
		}
	}
	if _, err := a.exams.ApplyEvent(ctx, attemptID, attempt.EventForceFinish, 0); err != nil {
		if errors.Is(err, attempt.ErrInvalidTransition) {
			return apiErr(c, fiber.StatusConflict, "INVALID_STATE", "Ujian peserta belum dimulai atau sudah selesai")
		}
		return apiErr(c, fiber.StatusInternalServerError, "SERVER", "Gagal menyelesaikan ujian")
	}
	if _, _, err := a.exams.Grade(ctx, attemptID); err != nil {
		a.log.Error("hitung nilai force finish gagal", "err", err, "attempt", attemptID)
	}
	a.audit(c, "monitor.force_finish", attemptID.String(), nil)
	a.broadcastMonitor(c, attemptID, "force_finish")
	return apiOK(c, nil)
}

// handleMonitorPause menjeda (pause=true) atau melanjutkan seluruh attempt aktif satu jadwal.
func (a *App) handleMonitorPause(pause bool) fiber.Handler {
	return func(c *fiber.Ctx) error {
		sid, err := uuid.Parse(c.FormValue("schedule_id"))
		if err != nil {
			return apiErr(c, fiber.StatusBadRequest, "BAD_REQUEST", "Jadwal tidak valid")
		}
		ctx := c.UserContext()
		snap, err := a.monitors.Snapshot(ctx, sid)
		if err != nil {
			return apiErr(c, fiber.StatusInternalServerError, "SERVER", "Gagal memuat peserta")
		}
		from, ev, action := string(attempt.StatusInProgress), attempt.EventPause, "pause"
		if !pause {
			from, ev, action = string(attempt.StatusPaused), attempt.EventResume, "resume"
		}
		if pause {
			_ = a.rdb.Set(ctx, pausedKey(sid.String()), "1", 12*time.Hour).Err()
		} else {
			_ = a.rdb.Del(ctx, pausedKey(sid.String())).Err()
		}
		n := 0
		for _, r := range snap.Rows {
			if r.Status != from {
				continue
			}
			if _, err := a.exams.ApplyEvent(ctx, r.AttemptID, ev, 0); err != nil {
				a.log.Warn("pause/resume attempt gagal", "err", err, "attempt", r.AttemptID)
				continue
			}
			n++
		}
		a.audit(c, "monitor."+action, sid.String(), map[string]any{"attempts": n})
		a.hub.Publish(ctx, monitor.Message{Type: "refresh", ScheduleID: sid.String(), At: time.Now()})
		return apiOK(c, fiber.Map{"attempts": n, "paused": pause})
	}
}

func pausedKey(scheduleID string) string { return "exam:paused:" + scheduleID }

// schedulePaused melaporkan apakah jadwal sedang dijeda admin.
func (a *App) schedulePaused(c *fiber.Ctx, scheduleID string) bool {
	n, err := a.rdb.Exists(c.UserContext(), pausedKey(scheduleID)).Result()
	return err == nil && n > 0
}

// requirePerm adalah middleware yang memastikan sesi punya izin tertentu.
func (a *App) requirePerm(code string) fiber.Handler {
	return func(c *fiber.Ctx) error {
		if _, ok := authmw.SessionFrom(c); !ok {
			return fiber.ErrUnauthorized
		}
		if !authmw.Can(c, code) {
			return fiber.ErrForbidden
		}
		return c.Next()
	}
}

// handleMonitorWS menangani koneksi WebSocket monitor.
func (a *App) handleMonitorWS(c *websocket.Conn) {
	scheduleID := c.Query("schedule_id")
	clientID := fmt.Sprintf("%s-%d", c.RemoteAddr().String(), time.Now().UnixNano())
	client := a.hub.Register(clientID, scheduleID)
	defer a.hub.Unregister(clientID)

	// Kirim snapshot awal bila jadwal ditentukan.
	if scheduleID != "" {
		if sid, err := uuid.Parse(scheduleID); err == nil {
			if snap, serr := a.monitors.Snapshot(context.Background(), sid); serr == nil {
				client.Send(monitor.Message{Type: "snapshot", ScheduleID: scheduleID, Data: snap, At: time.Now()})
			}
		}
	}

	// Goroutine pembaca: menutup koneksi saat klien memutus.
	done := make(chan struct{})
	go func() {
		defer close(done)
		for {
			if _, _, err := c.ReadMessage(); err != nil {
				return
			}
		}
	}()

	for {
		select {
		case <-done:
			return
		case msg, ok := <-client.Messages():
			if !ok {
				return
			}
			if err := c.WriteJSON(msg); err != nil {
				return
			}
		}
	}
}

// handleMonitorSnapshot mengembalikan snapshot monitor satu jadwal.
func (a *App) handleMonitorSnapshot(c *fiber.Ctx) error {
	sid, err := uuid.Parse(c.Query("schedule_id"))
	if err != nil {
		return apiErr(c, fiber.StatusBadRequest, "BAD_REQUEST", "Jadwal tidak valid")
	}
	snap, err := a.monitors.Snapshot(c.UserContext(), sid)
	if err != nil {
		return apiErr(c, fiber.StatusInternalServerError, "SERVER", "Gagal memuat monitor")
	}
	if f := studentFilterFromQuery(c); !f.IsEmpty() {
		set, ferr := a.students.IDSet(c.UserContext(), f)
		if ferr != nil {
			return apiErr(c, fiber.StatusInternalServerError, "SERVER", "Gagal memuat filter")
		}
		kept := snap.Rows[:0]
		snap.ByStatus = map[string]int64{}
		snap.Total = 0
		for _, r := range snap.Rows {
			if set[r.StudentID] {
				kept = append(kept, r)
				snap.ByStatus[r.Status]++
				snap.Total++
			}
		}
		snap.Rows = kept
	}
	return apiOK(c, fiber.Map{"snapshot": snap, "paused": a.schedulePaused(c, sid.String())})
}

// handleMonitorReset mengembalikan attempt peserta ke keadaan belum mulai.
func (a *App) handleMonitorReset(c *fiber.Ctx) error {
	attemptID, err := uuid.Parse(c.FormValue("attempt_id"))
	if err != nil {
		return apiErr(c, fiber.StatusBadRequest, "BAD_REQUEST", "Attempt tidak valid")
	}
	if err := a.monitors.ResetAttempt(c.UserContext(), attemptID); err != nil {
		return apiErr(c, fiber.StatusInternalServerError, "SERVER", "Gagal reset ujian")
	}
	// Jawaban & kunci di cache Redis harus ikut hilang, kalau tidak jawaban
	// attempt lama muncul lagi dan ujian ulang tidak bisa menyimpan jawaban.
	if err := a.exams.ClearAnswerCache(c.UserContext(), attemptID); err != nil {
		a.log.Warn("hapus cache jawaban gagal", "attempt", attemptID, "err", err)
	}
	a.audit(c, "monitor.reset", attemptID.String(), nil)
	a.broadcastMonitor(c, attemptID, "reset")
	return apiOK(c, fiber.Map{"ok": true})
}

// handleMonitorUnblock membuka blokir attempt peserta.
func (a *App) handleMonitorUnblock(c *fiber.Ctx) error {
	attemptID, err := uuid.Parse(c.FormValue("attempt_id"))
	if err != nil {
		return apiErr(c, fiber.StatusBadRequest, "BAD_REQUEST", "Attempt tidak valid")
	}
	if err := a.monitors.UnblockAttempt(c.UserContext(), attemptID); err != nil {
		return apiErr(c, fiber.StatusInternalServerError, "SERVER", "Gagal membuka blokir")
	}
	a.audit(c, "monitor.unblock", attemptID.String(), nil)
	a.broadcastMonitor(c, attemptID, "unblock")
	return apiOK(c, fiber.Map{"ok": true})
}

// handleMonitorExtend memperpanjang deadline attempt peserta.
func (a *App) handleMonitorExtend(c *fiber.Ctx) error {
	attemptID, err := uuid.Parse(c.FormValue("attempt_id"))
	if err != nil {
		return apiErr(c, fiber.StatusBadRequest, "BAD_REQUEST", "Attempt tidak valid")
	}
	minutes := c.QueryInt("minutes", 5)
	if minutes <= 0 || minutes > 240 {
		return apiErr(c, fiber.StatusBadRequest, "BAD_REQUEST", "Menit perpanjangan tidak valid")
	}
	if err := a.monitors.ExtendDeadline(c.UserContext(), attemptID, time.Duration(minutes)*time.Minute); err != nil {
		return apiErr(c, fiber.StatusInternalServerError, "SERVER", "Gagal memperpanjang waktu")
	}
	a.audit(c, "monitor.extend", attemptID.String(), map[string]any{"minutes": minutes})
	a.broadcastMonitor(c, attemptID, "extend")
	return apiOK(c, fiber.Map{"ok": true})
}

// broadcastMonitor menyebarkan perubahan attempt ke klien monitor.
func (a *App) broadcastMonitor(c *fiber.Ctx, attemptID uuid.UUID, action string) {
	att, err := a.exams.GetAttempt(c.UserContext(), attemptID)
	if err != nil {
		return
	}
	a.hub.Publish(c.UserContext(), monitor.Message{
		Type:       "attempt",
		ScheduleID: att.ScheduleID.String(),
		Data: fiber.Map{
			"action":     action,
			"attempt_id": attemptID.String(),
		},
		At: time.Now(),
	})
}

// handleMonitorResetLogin menghapus sesi login peserta agar bisa login ulang.
func (a *App) handleMonitorResetLogin(c *fiber.Ctx) error {
	studentID := c.FormValue("student_id")
	if _, err := uuid.Parse(studentID); err != nil {
		return apiErr(c, fiber.StatusBadRequest, "BAD_REQUEST", "Peserta tidak valid")
	}
	n, err := a.examStore.DeleteStudentSessions(c.UserContext(), studentID)
	if err != nil {
		a.log.Error("reset login peserta gagal", "err", err, "student", studentID)
		return apiErr(c, fiber.StatusInternalServerError, "SERVER", "Gagal reset login")
	}
	a.audit(c, "monitor.reset_login", studentID, map[string]any{"sessions": n})
	return apiOK(c, fiber.Map{"sessions": n})
}

// handleMonitorBroadcast mengirim pesan pengawas ke peserta pada satu jadwal.
func (a *App) handleMonitorBroadcast(c *fiber.Ctx) error {
	scheduleID := c.FormValue("schedule_id")
	if _, err := uuid.Parse(scheduleID); err != nil {
		return apiErr(c, fiber.StatusBadRequest, "BAD_REQUEST", "Jadwal tidak valid")
	}
	text := strings.TrimSpace(c.FormValue("message"))
	if text == "" {
		return apiErr(c, fiber.StatusBadRequest, "BAD_REQUEST", "Pesan wajib diisi")
	}
	if len(text) > 500 {
		return apiErr(c, fiber.StatusBadRequest, "BAD_REQUEST", "Pesan maksimal 500 karakter")
	}
	now := time.Now()
	// Simpan pesan terakhir agar peserta (yang polling /status) ikut menerima.
	if b, err := json.Marshal(fiber.Map{"message": text, "at": now}); err == nil {
		if err := a.rdb.Set(c.UserContext(), broadcastKey(scheduleID), b, 6*time.Hour).Err(); err != nil {
			a.log.Warn("simpan broadcast gagal", "err", err)
		}
	}
	a.hub.Publish(c.UserContext(), monitor.Message{
		Type:       "broadcast",
		ScheduleID: scheduleID,
		Data:       fiber.Map{"message": text, "at": time.Now()},
		At:         time.Now(),
	})
	a.audit(c, "monitor.broadcast", scheduleID, map[string]any{"message": text})
	return apiOK(c, fiber.Map{"sent": a.hub.Count()})
}

func broadcastKey(scheduleID string) string { return "exam:broadcast:" + scheduleID }

// handleMonitorNotStarted mengembalikan peserta yang belum mengerjakan.
func (a *App) handleMonitorNotStarted(c *fiber.Ctx) error {
	sid, err := uuid.Parse(c.Query("schedule_id"))
	if err != nil {
		return apiErr(c, fiber.StatusBadRequest, "BAD_REQUEST", "Jadwal tidak valid")
	}
	rows, err := a.monitors.ListNotStarted(c.UserContext(), sid)
	if err != nil {
		return apiErr(c, fiber.StatusInternalServerError, "SERVER", "Gagal memuat daftar")
	}
	if f := studentFilterFromQuery(c); !f.IsEmpty() {
		set, ferr := a.students.IDSet(c.UserContext(), f)
		if ferr != nil {
			return apiErr(c, fiber.StatusInternalServerError, "SERVER", "Gagal memuat filter")
		}
		kept := rows[:0]
		for _, r := range rows {
			if set[r.StudentID] {
				kept = append(kept, r)
			}
		}
		rows = kept
	}
	return apiOK(c, fiber.Map{"students": rows, "total": len(rows)})
}
