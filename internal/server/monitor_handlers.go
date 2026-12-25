package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/gofiber/contrib/websocket"
	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"

	"nalar/internal/domain/attempt"
	"nalar/internal/http/authmw"
	"nalar/internal/monitor"
	"nalar/internal/service"
	"nalar/internal/web"
)

// registerMonitorRoutes mendaftarkan rute monitor realtime.
func (a *App) registerMonitorRoutes(admin fiber.Router) {
	admin.Get("/monitor/ws", a.requirePerm("monitor.view"), websocket.New(a.handleMonitorWS))
	admin.Get("/monitor/snapshot", a.requirePerm("monitor.view"), a.handleMonitorSnapshot)
	admin.Post("/monitor/reset", a.requirePerm("monitor.reset"), a.handleMonitorReset)
	admin.Post("/monitor/unblock", a.requirePerm("monitor.reset"), a.handleMonitorUnblock)
	admin.Post("/monitor/stop-retake", a.requirePerm("monitor.reset"), a.handleMonitorStopRetake)
	admin.Post("/monitor/extend", a.requirePerm("monitor.reset"), a.handleMonitorExtend)
	admin.Post("/monitor/reset-login", a.requirePerm("monitor.reset"), a.handleMonitorResetLogin)
	admin.Post("/monitor/reset-login-all", a.requirePerm("monitor.reset"), a.handleMonitorResetLoginAll)
	admin.Post("/monitor/broadcast", a.requirePerm("monitor.view"), a.handleMonitorBroadcast)
	admin.Get("/monitor/messages", a.requirePerm("monitor.view"), a.handleMonitorMessages)
	admin.Post("/monitor/bulk/extend", a.requirePerm("monitor.reset"), a.handleMonitorBulk("extend"))
	admin.Post("/monitor/bulk/reset-login", a.requirePerm("monitor.reset"), a.handleMonitorBulk("reset-login"))
	admin.Post("/monitor/bulk/reset", a.requirePerm("monitor.reset"), a.handleMonitorBulk("reset"))
	admin.Post("/monitor/bulk/finish", a.requirePerm("monitor.finish"), a.handleMonitorBulk("finish"))
	admin.Post("/monitor/force-finish", a.requirePerm("monitor.finish"), a.handleMonitorForceFinish)
	admin.Post("/monitor/sesi", a.requirePerm("jadwal.update"), a.handleMonitorOpenSession)
	admin.Post("/monitor/sesi-hari-ini", a.requirePerm("jadwal.update"), a.handleMonitorOpenToday)
	admin.Post("/monitor/pause", a.requirePerm("jadwal.pause"), a.handleMonitorPause(true))
	admin.Post("/monitor/resume", a.requirePerm("jadwal.pause"), a.handleMonitorPause(false))
}

// handleMonitorForceFinish menyelesaikan paksa attempt peserta lalu menilai.
func (a *App) handleMonitorForceFinish(c *fiber.Ctx) error {
	attemptID, err := uuid.Parse(c.FormValue("attempt_id"))
	if err != nil {
		return apiErr(c, fiber.StatusBadRequest, "BAD_REQUEST", "Attempt tidak valid")
	}
	if err := a.finishAttempt(c.UserContext(), attemptID); err != nil {
		switch {
		case errors.Is(err, errAttemptNotFound):
			return apiErr(c, fiber.StatusNotFound, "NOT_FOUND", "Attempt tidak ditemukan")
		case errors.Is(err, attempt.ErrInvalidTransition):
			return apiErr(c, fiber.StatusConflict, "INVALID_STATE", "Ujian peserta belum dimulai atau sudah selesai")
		}
		return apiErr(c, fiber.StatusInternalServerError, "SERVER", "Gagal menyelesaikan ujian")
	}
	a.audit(c, "monitor.force_finish", attemptID.String(), nil)
	a.broadcastMonitor(c, attemptID, "force_finish")
	return apiOK(c, nil)
}

var errAttemptNotFound = errors.New("attempt tidak ditemukan")

// finishAttempt menyelesaikan paksa satu attempt lalu menghitung nilainya.
func (a *App) finishAttempt(ctx context.Context, attemptID uuid.UUID) error {
	cur, err := a.exams.GetAttempt(ctx, attemptID)
	if err != nil {
		return errAttemptNotFound
	}
	// Attempt yang dijeda dilanjutkan dulu agar bisa diselesaikan.
	if cur.Status == attempt.StatusPaused {
		if _, err := a.exams.ApplyEvent(ctx, attemptID, attempt.EventResume, 0); err != nil {
			return attempt.ErrInvalidTransition
		}
	}
	if _, err := a.exams.ApplyEvent(ctx, attemptID, attempt.EventForceFinish, 0); err != nil {
		return err
	}
	if _, _, err := a.exams.Grade(ctx, attemptID); err != nil {
		a.log.Error("hitung nilai force finish gagal", "err", err, "attempt", attemptID)
	}
	return nil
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
		// Jeda juga berlaku untuk peserta di layar transisi dan yang diblokir,
		// supaya waktunya ikut berhenti.
		from := map[string]bool{
			string(attempt.StatusInProgress): true,
			string(attempt.StatusTransition): true,
			string(attempt.StatusBlocked):    true,
		}
		ev, action := attempt.EventPause, "pause"
		if !pause {
			from = map[string]bool{string(attempt.StatusPaused): true}
			ev, action = attempt.EventResume, "resume"
		}
		if pause {
			_ = a.rdb.Set(ctx, pausedKey(sid.String()), time.Now().Format(time.RFC3339), 12*time.Hour).Err()
		} else {
			_ = a.rdb.Del(ctx, pausedKey(sid.String())).Err()
		}
		n := 0
		for _, r := range snap.Rows {
			if !from[r.Status] || r.AttemptID == nil {
				continue
			}
			if _, err := a.exams.ApplyEvent(ctx, *r.AttemptID, ev, 0); err != nil {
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

// schedulePausedAt mengembalikan saat jadwal dijeda, atau nil bila tidak dijeda.
// Kunci lama berisi "1" (tanpa waktu) dianggap dijeda dengan waktu tidak diketahui.
func (a *App) schedulePausedAt(c *fiber.Ctx, scheduleID string) (bool, *time.Time) {
	v, err := a.rdb.Get(c.UserContext(), pausedKey(scheduleID)).Result()
	if err != nil {
		return false, nil
	}
	if t, perr := time.Parse(time.RFC3339, v); perr == nil {
		return true, &t
	}
	return true, nil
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
	if scheduleID == "all" {
		scheduleID = "" // klien tanpa jadwal menerima pesan semua jadwal
	}
	clientID := fmt.Sprintf("%s-%d", c.RemoteAddr().String(), time.Now().UnixNano())
	client := a.hub.Register(clientID, scheduleID)
	defer a.hub.Unregister(clientID)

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
		case <-client.Done():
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

// monitorScope menentukan jadwal yang dipantau dari query schedule_id:
// "all" = semua jadwal berlangsung, selain itu satu jadwal.
func (a *App) monitorScope(c *fiber.Ctx, raw string) ([]service.MonitorSchedule, error) {
	if raw == "all" {
		return a.monitors.RunningSchedules(c.UserContext())
	}
	sid, err := uuid.Parse(raw)
	if err != nil {
		return nil, errBadSchedule
	}
	return []service.MonitorSchedule{{ID: sid}}, nil
}

var errBadSchedule = errors.New("jadwal tidak valid")

func scheduleIDs(list []service.MonitorSchedule) []uuid.UUID {
	out := make([]uuid.UUID, len(list))
	for i, s := range list {
		out[i] = s.ID
	}
	return out
}

// monitorStudents membaca saringan jurusan/grup. Hasil nil berarti tanpa
// saringan; q tidak ikut karena pencarian tidak mengubah angka di tab.
func (a *App) monitorStudents(c *fiber.Ctx) ([]uuid.UUID, error) {
	f := studentFilterFromQuery(c)
	f.Q = ""
	if f.IsEmpty() {
		return nil, nil
	}
	set, err := a.students.IDSet(c.UserContext(), f)
	if err != nil {
		return nil, err
	}
	out := make([]uuid.UUID, 0, len(set))
	for id := range set {
		out = append(out, id)
	}
	return out, nil
}

// handleMonitorSnapshot mengembalikan satu halaman peserta beserta angka tab
// dan kartu jadwal, untuk satu jadwal atau semua yang berlangsung
// (schedule_id=all). Saringan: jadwal, room, sesi, tab, q, page, per, dan
// jurusan/grup. opsi=1 menyertakan pilihan ruang dan sesi.
func (a *App) handleMonitorSnapshot(c *fiber.Ctx) error {
	ctx := c.UserContext()
	scope, err := a.monitorScope(c, c.Query("schedule_id"))
	if err != nil {
		if errors.Is(err, errBadSchedule) {
			return apiErr(c, fiber.StatusBadRequest, "BAD_REQUEST", "Jadwal tidak valid")
		}
		return apiErr(c, fiber.StatusInternalServerError, "SERVER", "Gagal memuat jadwal berlangsung")
	}
	students, err := a.monitorStudents(c)
	if err != nil {
		return apiErr(c, fiber.StatusInternalServerError, "SERVER", "Gagal memuat filter")
	}
	f := service.MonitorFilter{
		Schedules: scheduleIDs(scope),
		Students:  students,
		Room:      c.Query("room"),
		Session:   c.Query("sesi"),
		Tab:       c.Query("tab"),
		Query:     strings.TrimSpace(c.Query("q")),
		BlurLimit: a.settings.GetInt(ctx, "security.max_blur"),
		Page:      c.QueryInt("page", 1),
		PerPage:   web.ParsePerPage(c.Query("per"), 25),
	}
	// Jadwal yang sudah tidak berlangsung diabaikan, sama dengan di layar.
	if only, perr := uuid.Parse(c.Query("jadwal")); perr == nil && slices.Contains(f.Schedules, only) {
		f.Only = only
	}
	view, err := a.monitors.Page(ctx, f)
	if err != nil {
		a.log.Error("monitor gagal dimuat", "err", err)
		return apiErr(c, fiber.StatusInternalServerError, "SERVER", "Gagal memuat monitor")
	}
	out := fiber.Map{
		"rows":       view.Rows,
		"page":       view.Page,
		"per_page":   f.PerPage,
		"matched":    view.Matched,
		"total":      view.Total,
		"tabs":       view.Tabs,
		"schedules":  a.monitorCards(c, scope, view.Cards),
		"blur_limit": f.BlurLimit,
	}
	if c.Query("opsi") == "1" {
		opts, oerr := a.monitors.Options(ctx, f.Schedules, students)
		if oerr != nil {
			a.log.Error("pilihan saringan monitor gagal dimuat", "err", oerr)
			return apiErr(c, fiber.StatusInternalServerError, "SERVER", "Gagal memuat monitor")
		}
		out["options"] = opts
	}
	return apiOK(c, out)
}

type monitorSession struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// monitorCard adalah satu kartu jadwal di Monitor.
type monitorCard struct {
	service.MonitorSchedule
	Counts   service.MonitorCounts `json:"counts"`
	Paused   bool                  `json:"paused"`
	PausedAt *time.Time            `json:"paused_at"`
	// Sesi yang dibuka (kosong = Tertutup) dan sesi event untuk menu Buka sesi.
	OpenSessionID string           `json:"open_session_id"`
	OpenSession   string           `json:"open_session"`
	Sessions      []monitorSession `json:"sessions"`
}

func (a *App) monitorCards(c *fiber.Ctx, scope []service.MonitorSchedule, counts map[uuid.UUID]service.MonitorCounts) []monitorCard {
	ctx := c.UserContext()
	sessions := []monitorSession{}
	if list, err := a.events.ListSessions(ctx); err == nil {
		for _, s := range list {
			sessions = append(sessions, monitorSession{ID: s.ID.String(), Name: s.Name})
		}
	}
	out := make([]monitorCard, 0, len(scope))
	for _, sc := range scope {
		card := monitorCard{MonitorSchedule: sc, Counts: counts[sc.ID], Sessions: []monitorSession{}}
		card.Paused, card.PausedAt = a.schedulePausedAt(c, sc.ID.String())
		if full, err := a.events.GetSchedule(ctx, sc.ID); err == nil {
			card.Name, card.EventName = full.Name, full.EventName
			if full.OpenSessionID != nil {
				card.OpenSessionID, card.OpenSession = full.OpenSessionID.String(), full.SessionName
			}
			card.Sessions = sessions
		}
		out = append(out, card)
	}
	return out
}

// handleMonitorReset mengembalikan attempt peserta ke keadaan belum mulai.
func (a *App) handleMonitorReset(c *fiber.Ctx) error {
	attemptID, err := uuid.Parse(c.FormValue("attempt_id"))
	if err != nil {
		return apiErr(c, fiber.StatusBadRequest, "BAD_REQUEST", "Attempt tidak valid")
	}
	if err := a.resetAttempt(c.UserContext(), attemptID); err != nil {
		return apiErr(c, fiber.StatusInternalServerError, "SERVER", "Gagal reset ujian")
	}
	a.audit(c, "monitor.reset", attemptID.String(), nil)
	a.broadcastMonitor(c, attemptID, "reset")
	return apiOK(c, fiber.Map{"ok": true})
}

// resetAttempt mengembalikan attempt ke belum mulai dan membersihkan cache jawabannya.
func (a *App) resetAttempt(ctx context.Context, attemptID uuid.UUID) error {
	if err := a.monitors.ResetAttempt(ctx, attemptID); err != nil {
		return err
	}
	// Jawaban & kunci di cache Redis harus ikut hilang, kalau tidak jawaban
	// attempt lama muncul lagi dan ujian ulang tidak bisa menyimpan jawaban.
	if err := a.exams.ClearAnswerCache(ctx, attemptID); err != nil {
		a.log.Warn("hapus cache jawaban gagal", "attempt", attemptID, "err", err)
	}
	return nil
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

// handleMonitorStopRetake menghentikan ulang otomatis peserta: nilainya
// tetap, dan jadwal lain peserta terbuka lagi.
func (a *App) handleMonitorStopRetake(c *fiber.Ctx) error {
	attemptID, err := uuid.Parse(c.FormValue("attempt_id"))
	if err != nil {
		return apiErr(c, fiber.StatusBadRequest, "BAD_REQUEST", "Attempt tidak valid")
	}
	if err := a.exams.StopRetake(c.UserContext(), attemptID); err != nil {
		if errors.Is(err, service.ErrNotFound) {
			return apiErr(c, fiber.StatusNotFound, "NOT_FOUND", "Attempt tidak ditemukan")
		}
		return apiErr(c, fiber.StatusInternalServerError, "SERVER", "Gagal menghentikan ulang")
	}
	a.audit(c, "monitor.stop_retake", attemptID.String(), nil)
	a.broadcastMonitor(c, attemptID, "stop-retake")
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

// broadcastMonitor menyebarkan baris peserta terbaru ke klien monitor.
func (a *App) broadcastMonitor(c *fiber.Ctx, attemptID uuid.UUID, _ string) {
	a.publishAttemptRows(c.UserContext(), []uuid.UUID{attemptID})
}

// publishAttemptRows mengirim baris Monitor terbaru ke semua klien (pesan
// "row" per attempt); klien menambal barisnya tanpa memuat ulang semua.
func (a *App) publishAttemptRows(ctx context.Context, ids []uuid.UUID) {
	rows, err := a.monitors.Rows(ctx, ids)
	if err != nil {
		a.log.Warn("baris monitor gagal dibaca", "jumlah", len(ids), "err", err)
		return
	}
	for _, row := range rows {
		a.hub.Publish(ctx, monitor.Message{Type: "row", ScheduleID: row.ScheduleID.String(), Data: row, At: time.Now()})
	}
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

// handleMonitorResetLoginAll menghapus sesi login semua peserta jadwal yang
// dipantau (sesuai saringan jurusan/grup). Daftarnya dibaca di server karena
// browser hanya memegang satu halaman.
func (a *App) handleMonitorResetLoginAll(c *fiber.Ctx) error {
	ctx := c.UserContext()
	raw := c.FormValue("schedule_id")
	scope, err := a.monitorScope(c, raw)
	if err != nil {
		if errors.Is(err, errBadSchedule) {
			return apiErr(c, fiber.StatusBadRequest, "BAD_REQUEST", "Jadwal tidak valid")
		}
		return apiErr(c, fiber.StatusInternalServerError, "SERVER", "Gagal memuat jadwal berlangsung")
	}
	students, err := a.monitorStudents(c)
	if err != nil {
		return apiErr(c, fiber.StatusInternalServerError, "SERVER", "Gagal memuat filter")
	}
	ids, err := a.monitors.StudentIDs(ctx, scheduleIDs(scope), students)
	if err != nil {
		return apiErr(c, fiber.StatusInternalServerError, "SERVER", "Gagal memuat peserta")
	}
	done, failed := 0, 0
	for _, id := range ids {
		if _, err := a.examStore.DeleteStudentSessions(ctx, id.String()); err != nil {
			a.log.Warn("reset login peserta gagal", "err", err, "student", id)
			failed++
			continue
		}
		done++
	}
	a.audit(c, "monitor.bulk_reset_login", raw, map[string]any{"done": done, "failed": failed})
	return apiOK(c, fiber.Map{"done": done, "failed": failed})
}

// handleMonitorBroadcast mengirim pesan pengawas ke peserta satu jadwal, atau
// ke semua jadwal berlangsung bila schedule_id=all.
func (a *App) handleMonitorBroadcast(c *fiber.Ctx) error {
	scope, err := a.monitorScope(c, c.FormValue("schedule_id"))
	if err != nil {
		if errors.Is(err, errBadSchedule) {
			return apiErr(c, fiber.StatusBadRequest, "BAD_REQUEST", "Jadwal tidak valid")
		}
		return apiErr(c, fiber.StatusInternalServerError, "SERVER", "Gagal memuat jadwal berlangsung")
	}
	if len(scope) == 0 {
		return apiErr(c, fiber.StatusBadRequest, "BAD_REQUEST", "Tidak ada jadwal yang sedang berlangsung")
	}
	text := strings.TrimSpace(c.FormValue("message"))
	if text == "" {
		return apiErr(c, fiber.StatusBadRequest, "BAD_REQUEST", "Pesan wajib diisi")
	}
	if len([]rune(text)) > 500 {
		return apiErr(c, fiber.StatusBadRequest, "BAD_REQUEST", "Pesan maksimal 500 karakter")
	}
	ctx := c.UserContext()
	sess, _ := authmw.SessionFrom(c)
	by, _ := uuid.Parse(sess.UserID)
	now := time.Now()
	for _, sc := range scope {
		sid := sc.ID.String()
		// Simpan pesan terakhir agar peserta (yang polling /status) ikut menerima.
		if b, err := json.Marshal(fiber.Map{"message": text, "at": now}); err == nil {
			if err := a.rdb.Set(ctx, broadcastKey(sid), b, 6*time.Hour).Err(); err != nil {
				a.log.Warn("simpan broadcast gagal", "err", err)
			}
		}
		if err := a.monitors.SaveMessage(ctx, sc.ID, by, text); err != nil {
			a.log.Warn("simpan riwayat pesan gagal", "err", err)
		}
		a.hub.Publish(ctx, monitor.Message{
			Type:       "broadcast",
			ScheduleID: sid,
			Data:       fiber.Map{"message": text, "at": now},
			At:         now,
		})
		a.audit(c, "monitor.broadcast", sid, map[string]any{"message": text})
	}
	return apiOK(c, fiber.Map{"schedules": len(scope)})
}

func broadcastKey(scheduleID string) string { return "exam:broadcast:" + scheduleID }

// handleMonitorMessages mengembalikan riwayat pesan pengawas satu jadwal.
func (a *App) handleMonitorMessages(c *fiber.Ctx) error {
	scope, err := a.monitorScope(c, c.Query("schedule_id"))
	if err != nil {
		return apiErr(c, fiber.StatusBadRequest, "BAD_REQUEST", "Jadwal tidak valid")
	}
	rows, err := a.monitors.MessagesMany(c.UserContext(), scheduleIDs(scope))
	if err != nil {
		return apiErr(c, fiber.StatusInternalServerError, "SERVER", "Gagal memuat riwayat pesan")
	}
	return apiOK(c, fiber.Map{"messages": rows})
}

// bulkRequest adalah isi permintaan aksi massal monitor.
type bulkRequest struct {
	ScheduleID string       `json:"schedule_id"`
	StudentIDs []string     `json:"student_ids"`
	Targets    []bulkTarget `json:"targets"`
	Minutes    int          `json:"minutes"`
}

// bulkTarget adalah satu peserta pada satu jadwal (Monitor semua jadwal).
type bulkTarget struct {
	ScheduleID string `json:"schedule_id"`
	StudentID  string `json:"student_id"`
}

// monitorRunning melaporkan status attempt yang masih berjalan (bisa ditambah
// waktu atau diselesaikan).
func monitorRunning(status string) bool {
	switch status {
	case "in_progress", "paused", "transition", "blocked":
		return true
	}
	return false
}

// handleMonitorBulk menerapkan satu aksi ke banyak peserta jadwal sekaligus.
// Peserta yang statusnya tidak cocok dengan aksi dilewati dan dihitung.
func (a *App) handleMonitorBulk(action string) fiber.Handler {
	return func(c *fiber.Ctx) error {
		var req bulkRequest
		if err := c.BodyParser(&req); err != nil {
			return apiErr(c, fiber.StatusBadRequest, "BAD_REQUEST", "Permintaan tidak valid")
		}
		targets := req.Targets
		for _, id := range req.StudentIDs {
			targets = append(targets, bulkTarget{ScheduleID: req.ScheduleID, StudentID: id})
		}
		if len(targets) == 0 {
			return apiErr(c, fiber.StatusBadRequest, "BAD_REQUEST", "Belum ada peserta yang dipilih")
		}
		if len(targets) > 2000 {
			return apiErr(c, fiber.StatusBadRequest, "BAD_REQUEST", "Terlalu banyak peserta sekaligus")
		}
		if action == "extend" && (req.Minutes <= 0 || req.Minutes > 240) {
			return apiErr(c, fiber.StatusBadRequest, "BAD_REQUEST", "Menit perpanjangan harus 1-240")
		}
		ctx := c.UserContext()
		// Snapshot dibaca sekali per jadwal; peserta dicocokkan per jadwal.
		rowsBy := map[uuid.UUID]map[string]service.MonitorRow{}
		touched := map[uuid.UUID]bool{}
		done, skipped, failed := 0, 0, 0
		for _, t := range targets {
			sid, err := uuid.Parse(t.ScheduleID)
			if err != nil {
				skipped++
				continue
			}
			byStudent, ok := rowsBy[sid]
			if !ok {
				snap, err := a.monitors.Snapshot(ctx, sid)
				if err != nil {
					return apiErr(c, fiber.StatusInternalServerError, "SERVER", "Gagal memuat peserta")
				}
				byStudent = make(map[string]service.MonitorRow, len(snap.Rows))
				for _, r := range snap.Rows {
					byStudent[r.StudentID.String()] = r
				}
				rowsBy[sid] = byStudent
			}
			r, ok := byStudent[t.StudentID]
			if !ok {
				skipped++
				continue
			}
			var err2 error
			switch action {
			case "extend":
				if r.AttemptID == nil || !monitorRunning(r.Status) {
					skipped++
					continue
				}
				err2 = a.monitors.ExtendDeadline(ctx, *r.AttemptID, time.Duration(req.Minutes)*time.Minute)
			case "finish":
				if r.AttemptID == nil || !monitorRunning(r.Status) {
					skipped++
					continue
				}
				err2 = a.finishAttempt(ctx, *r.AttemptID)
			case "reset":
				if r.AttemptID == nil || r.Status == "not_started" {
					skipped++
					continue
				}
				err2 = a.resetAttempt(ctx, *r.AttemptID)
			case "reset-login":
				_, err2 = a.examStore.DeleteStudentSessions(ctx, t.StudentID)
			}
			if err2 != nil {
				a.log.Warn("aksi massal monitor gagal", "action", action, "student", t.StudentID, "err", err2)
				failed++
				continue
			}
			touched[sid] = true
			done++
		}
		ids := make([]string, 0, len(touched))
		for sid := range touched {
			ids = append(ids, sid.String())
		}
		a.audit(c, "monitor.bulk_"+strings.ReplaceAll(action, "-", "_"), strings.Join(ids, ","),
			map[string]any{"done": done, "skipped": skipped, "failed": failed, "minutes": req.Minutes})
		if action != "reset-login" {
			for sid := range touched {
				a.hub.Publish(ctx, monitor.Message{Type: "refresh", ScheduleID: sid.String(), At: time.Now()})
			}
		}
		return apiOK(c, fiber.Map{"done": done, "skipped": skipped, "failed": failed})
	}
}
