package server

import (
	"errors"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"

	authmw "nalar/internal/http/authmw"
	"nalar/internal/monitor"
	"nalar/internal/paths"
	"nalar/internal/service"
	"nalar/internal/web"
)

// Sesi adalah data master (Master > Sesi, docs/spec/sesi-ulang.md). Jadwal
// membuka satu sesi dari daftar jadwal, detail jadwal, atau Monitor.

func (a *App) registerSessionRoutes(admin fiber.Router) {
	g := admin.Group("/sesi", authmw.RequirePerm("sesi.view"))
	g.Get("/", a.handleSessionList)
	g.Post("/baru", authmw.RequirePerm("sesi.create"), a.handleSessionCreate)
	g.Get("/:id/edit", authmw.RequirePerm("sesi.update"), a.handleSessionEdit)
	g.Post("/:id/edit", authmw.RequirePerm("sesi.update"), a.handleSessionUpdate)
	g.Post("/hapus", authmw.RequirePerm("sesi.delete"), a.handleSessionDelete)
}

func sessionView(s service.Session) web.SessionFormView {
	return web.SessionFormView{ID: s.ID.String(), Code: s.Code, Name: s.Name, StudentCount: s.StudentCount}
}

// sessionOptions mengembalikan sesi master sebagai pilihan dropdown.
func (a *App) sessionOptions(c *fiber.Ctx, selected string) []web.SelectOption {
	list, _ := a.events.ListSessions(c.UserContext())
	out := make([]web.SelectOption, 0, len(list))
	for _, s := range list {
		out = append(out, web.SelectOption{Value: s.ID.String(), Label: s.Name, Selected: s.ID.String() == selected})
	}
	return out
}

// queryUUID membaca parameter query sebagai UUID (uuid.Nil bila kosong atau tidak valid).
func queryUUID(c *fiber.Ctx, key string) uuid.UUID {
	id, err := uuid.Parse(c.Query(key))
	if err != nil {
		return uuid.Nil
	}
	return id
}

func (a *App) handleSessionList(c *fiber.Ctx) error {
	view, groups, can, csrf, ok := a.masterCtx(c, "sesi")
	if !ok {
		return fiber.ErrUnauthorized
	}
	q := c.Query("q")
	page, _ := strconv.Atoi(c.Query("page", "1"))
	perPage := web.ParsePerPage(c.Query("per"), 25)
	rows, total, err := a.events.SessionPage(c.UserContext(), q, page, perPage)
	if err != nil {
		return err
	}
	out := make([]web.TableRow, 0, len(rows))
	for _, r := range rows {
		out = append(out, web.TableRow{
			ID:    r.ID.String(),
			Cells: map[string]string{"code": r.Code, "name": r.Name, "students": strconv.FormatInt(r.StudentCount, 10)},
		})
	}
	cfg := web.TableConfig{
		Title:       "Sesi",
		Subtitle:    "Pembagian waktu masuk peserta.",
		BasePath:    paths.Admin + "/sesi",
		CreateURL:   paths.Admin + "/sesi/baru",
		CreatePerm:  "sesi.create",
		CreateForm:  web.SessionFields("new", nil),
		CreateTitle: "Tambah sesi",
		Columns: []web.TableColumn{
			{Key: "code", Label: "Kode", Mono: true},
			{Key: "name", Label: "Nama"},
			{Key: "students", Label: "Peserta", Align: "right"},
		},
		Rows:       out,
		Selectable: true,
		Actions: []web.TableAction{
			{Label: "Ubah", Href: paths.Admin + "/sesi/{id}/edit", Perm: "sesi.update", Modal: true},
		},
		BulkActions: []web.TableAction{
			{Label: "Hapus", Method: "delete", Perm: "sesi.delete", Danger: true},
		},
		Query:             q,
		Page:              page,
		PerPage:           perPage,
		PerPageChoice:     true,
		Total:             total,
		Flash:             c.Query("ok"),
		Error:             c.Query("err"),
		CSRF:              csrf,
		EmptyText:         "Belum ada sesi",
		EmptyHint:         "Tambah sesi, lalu isi sesi tiap peserta di menu Peserta.",
		SearchPlaceholder: "Cari kode atau nama",
	}
	c.Set(fiber.HeaderContentType, fiber.MIMETextHTMLCharsetUTF8)
	return renderHTML(c, web.MasterPage("Sesi", view, groups, can, cfg))
}

func (a *App) handleSessionCreate(c *fiber.Ctx) error {
	code, name := c.FormValue("code"), c.FormValue("name")
	if _, err := a.events.CreateSession(c.UserContext(), code, name); err != nil {
		if fromModal(c) {
			return modalFail(c, eventErrMsg(err))
		}
		return c.Redirect(paths.Admin+"/sesi?err="+url.QueryEscape(eventErrMsg(err)), fiber.StatusSeeOther)
	}
	a.audit(c, "sesi.create", "", map[string]any{"code": code})
	return createDone(c, paths.Admin+"/sesi?ok="+url.QueryEscape("Sesi ditambahkan"))
}

// handleSessionEdit mengirim isi modal Ubah sesi. Tanpa modal, kembali ke daftar.
func (a *App) handleSessionEdit(c *fiber.Ctx) error {
	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return fiber.ErrNotFound
	}
	s, err := a.events.GetSession(c.UserContext(), id)
	if err != nil {
		return fiber.ErrNotFound
	}
	if !fromModal(c) {
		return c.Redirect(paths.Admin+"/sesi", fiber.StatusSeeOther)
	}
	_, _, _, csrf, ok := a.masterCtx(c, "sesi")
	if !ok {
		return fiber.ErrUnauthorized
	}
	v := sessionView(s)
	return modalForm(c, web.SessionEditDialog(&v, csrf))
}

func (a *App) handleSessionUpdate(c *fiber.Ctx) error {
	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return fiber.ErrNotFound
	}
	code, name := c.FormValue("code"), c.FormValue("name")
	if err := a.events.UpdateSession(c.UserContext(), id, code, name); err != nil {
		if fromModal(c) {
			return modalFail(c, eventErrMsg(err))
		}
		return c.Redirect(paths.Admin+"/sesi?err="+url.QueryEscape(eventErrMsg(err)), fiber.StatusSeeOther)
	}
	a.audit(c, "sesi.update", id.String(), map[string]any{"code": code})
	return editDone(c, paths.Admin+"/sesi", "Sesi diperbarui")
}

func (a *App) handleSessionDelete(c *fiber.Ctx) error {
	ids := collectIDs(c)
	if err := a.events.DeleteSessions(c.UserContext(), ids); err != nil {
		return c.Redirect(paths.Admin+"/sesi?err="+url.QueryEscape(eventErrMsg(err)), fiber.StatusSeeOther)
	}
	a.audit(c, "sesi.delete", "", map[string]any{"count": len(ids)})
	return c.Redirect(paths.Admin+"/sesi?ok="+url.QueryEscape("Sesi dihapus"), fiber.StatusSeeOther)
}

// formSessionID membaca ID sesi dari field form (kosong = tutup).
func formSessionID(c *fiber.Ctx, field ...string) (uuid.UUID, error) {
	key := "session_id"
	if len(field) > 0 {
		key = field[0]
	}
	raw := c.FormValue(key)
	if raw == "" {
		return uuid.Nil, nil
	}
	return uuid.Parse(raw)
}

// handleScheduleOpen membuka satu sesi jadwal (session_id kosong = tutup).
// Dikirim dari menu Sesi di daftar dan detail jadwal.
func (a *App) handleScheduleOpen(c *fiber.Ctx) error {
	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return fiber.NewError(fiber.StatusNotFound, "jadwal tidak ditemukan")
	}
	back := safeBack(c, paths.Admin+"/jadwal")
	sessionID, err := formSessionID(c)
	if err != nil {
		return c.Redirect(withQuery(back, "err", "Sesi tidak valid"), fiber.StatusSeeOther)
	}
	ready, err := a.events.OpenSession(c.UserContext(), id, sessionID)
	if errors.Is(err, service.ErrNotReady) {
		return c.Redirect(withQuery(back, "err", "Sesi belum bisa dibuka: "+strings.Join(ready.Problems, "; ")), fiber.StatusSeeOther)
	}
	if err != nil {
		return c.Redirect(withQuery(back, "err", eventErrMsg(err)), fiber.StatusSeeOther)
	}
	a.afterScheduleOpen(c, id, sessionID)
	msg := "Jadwal ditutup"
	if sessionID != uuid.Nil {
		if s, serr := a.events.GetSession(c.UserContext(), sessionID); serr == nil {
			msg = s.Name + " dibuka"
		}
	}
	return c.Redirect(withQuery(back, "ok", msg), fiber.StatusSeeOther)
}

// handleScheduleOpenBulk membuka satu sesi (kosong = tutup) pada jadwal yang
// dicentang di daftar jadwal.
func (a *App) handleScheduleOpenBulk(c *fiber.Ctx) error {
	back := safeBack(c, paths.Admin+"/jadwal")
	ids := collectIDs(c)
	if len(ids) == 0 {
		return c.Redirect(withQuery(back, "err", "Tidak ada jadwal dipilih"), fiber.StatusSeeOther)
	}
	// Nama field berbeda dari tombol menu Sesi tiap baris, yang berada di
	// form dt-bulk yang sama.
	sessionID, err := formSessionID(c, "bulk_session_id")
	if err != nil {
		return c.Redirect(withQuery(back, "err", "Sesi tidak valid"), fiber.StatusSeeOther)
	}
	res, err := a.events.OpenSessionMany(c.UserContext(), ids, sessionID)
	if err != nil {
		return c.Redirect(withQuery(back, "err", eventErrMsg(err)), fiber.StatusSeeOther)
	}
	a.afterBulkOpen(c, ids, sessionID, res)
	if len(res.Skipped) > 0 {
		back = withQuery(back, "err", "Belum bisa dibuka: "+strings.Join(res.Skipped, "; "))
		if res.Done == 0 {
			return c.Redirect(back, fiber.StatusSeeOther)
		}
	}
	return c.Redirect(withQuery(back, "ok", a.openDoneMsg(c, sessionID, res.Done)), fiber.StatusSeeOther)
}

// handleMonitorOpenSession membuka satu sesi jadwal dari Monitor (JSON).
// session_id kosong menutup jadwal.
func (a *App) handleMonitorOpenSession(c *fiber.Ctx) error {
	id, err := uuid.Parse(c.FormValue("schedule_id"))
	if err != nil {
		return apiErr(c, fiber.StatusBadRequest, "BAD_REQUEST", "Jadwal tidak valid")
	}
	sessionID, err := formSessionID(c)
	if err != nil {
		return apiErr(c, fiber.StatusBadRequest, "BAD_REQUEST", "Sesi tidak valid")
	}
	ready, err := a.events.OpenSession(c.UserContext(), id, sessionID)
	if errors.Is(err, service.ErrNotReady) {
		return apiErr(c, fiber.StatusConflict, "NOT_READY", "Sesi belum bisa dibuka: "+strings.Join(ready.Problems, "; "))
	}
	if err != nil {
		return apiErr(c, fiber.StatusBadRequest, "BAD_REQUEST", eventErrMsg(err))
	}
	a.afterScheduleOpen(c, id, sessionID)
	return apiOK(c, nil)
}

// handleMonitorOpenToday membuka satu sesi (kosong = tutup) pada semua jadwal
// dengan tanggal ujian hari ini.
func (a *App) handleMonitorOpenToday(c *fiber.Ctx) error {
	ids, err := a.events.TodayScheduleIDs(c.UserContext())
	if err != nil {
		return apiErr(c, fiber.StatusInternalServerError, "SERVER", "Gagal memuat jadwal hari ini")
	}
	sessionID, err := formSessionID(c)
	if err != nil {
		return apiErr(c, fiber.StatusBadRequest, "BAD_REQUEST", "Sesi tidak valid")
	}
	res, err := a.events.OpenSessionMany(c.UserContext(), ids, sessionID)
	if err != nil {
		return apiErr(c, fiber.StatusBadRequest, "BAD_REQUEST", eventErrMsg(err))
	}
	a.afterBulkOpen(c, ids, sessionID, res)
	return apiOK(c, fiber.Map{"message": a.openResultMsg(c, sessionID, res), "done": res.Done, "skipped": res.Skipped})
}

// openResultMsg merangkum hasil buka/tutup sesi banyak jadwal.
func (a *App) openResultMsg(c *fiber.Ctx, sessionID uuid.UUID, res service.OpenSessionResult) string {
	msg := a.openDoneMsg(c, sessionID, res.Done)
	if len(res.Skipped) > 0 {
		msg += ". Dilewati " + strconv.Itoa(len(res.Skipped)) + " jadwal yang belum siap: " + strings.Join(res.Skipped, "; ")
	}
	return msg
}

// openDoneMsg menulis jumlah jadwal yang berhasil dibuka atau ditutup.
func (a *App) openDoneMsg(c *fiber.Ctx, sessionID uuid.UUID, done int) string {
	if sessionID == uuid.Nil {
		return strconv.Itoa(done) + " jadwal ditutup"
	}
	name := "Sesi"
	if s, err := a.events.GetSession(c.UserContext(), sessionID); err == nil {
		name = s.Name
	}
	return name + " dibuka di " + strconv.Itoa(done) + " jadwal"
}

// afterScheduleOpen mencatat audit dan memberi tahu Monitor.
func (a *App) afterScheduleOpen(c *fiber.Ctx, scheduleID, sessionID uuid.UUID) {
	act := "jadwal.session_open"
	if sessionID == uuid.Nil {
		act = "jadwal.session_close"
	}
	a.audit(c, act, scheduleID.String(), map[string]any{"session_id": sessionID.String()})
	a.hub.Publish(c.UserContext(), monitor.Message{Type: "refresh", ScheduleID: scheduleID.String(), At: time.Now()})
}

// afterBulkOpen mencatat satu audit untuk buka/tutup sesi banyak jadwal dan
// memberi tahu Monitor tiap jadwal.
func (a *App) afterBulkOpen(c *fiber.Ctx, ids []uuid.UUID, sessionID uuid.UUID, res service.OpenSessionResult) {
	a.audit(c, "jadwal.session_bulk", "", map[string]any{"session_id": sessionID.String(), "done": res.Done, "skipped": len(res.Skipped)})
	for _, id := range ids {
		a.hub.Publish(c.UserContext(), monitor.Message{Type: "refresh", ScheduleID: id.String(), At: time.Now()})
	}
}

// safeBack mengembalikan alamat asal form (field "back") bila masih di dalam
// admin; selain itu fallback.
func safeBack(c *fiber.Ctx, fallback string) string {
	b := c.FormValue("back")
	if strings.HasPrefix(b, paths.Admin+"/") && !strings.HasPrefix(b, "//") {
		return b
	}
	return fallback
}

// withQuery menambah atau mengganti satu parameter query di alamat.
func withQuery(addr, key, val string) string {
	u, err := url.Parse(addr)
	if err != nil {
		return addr
	}
	q := u.Query()
	q.Del("ok")
	q.Del("err")
	q.Set(key, val)
	u.RawQuery = q.Encode()
	return u.String()
}
