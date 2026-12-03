package server

import (
	"errors"
	"io"
	"nalar/internal/paths"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"

	authmw "nalar/internal/http/authmw"
	"nalar/internal/service"
	"nalar/internal/web"
)

func (a *App) registerEventRoutes(admin fiber.Router) {
	g := admin.Group("/event", authmw.RequirePerm("event.view"))

	g.Get("/", a.handleEventList)
	g.Get("/baru", authmw.RequirePerm("event.create"), a.handleEventNew)
	g.Post("/baru", authmw.RequirePerm("event.create"), a.handleEventCreate)
	g.Get("/:id", a.handleEventDetail)
	g.Get("/:id/edit", authmw.RequirePerm("event.update"), a.handleEventEdit)
	g.Post("/:id/edit", authmw.RequirePerm("event.update"), a.handleEventUpdate)
	g.Post("/hapus", authmw.RequirePerm("event.delete"), a.handleEventDelete)
	g.Post("/:id/ruang", authmw.RequirePerm("event.update"), a.handleRoomCreate)
	g.Post("/ruang/:id/hapus", authmw.RequirePerm("event.update"), a.handleRoomDelete)
	g.Post("/:id/sesi", authmw.RequirePerm("event.update"), a.handleSessionCreate)
	g.Post("/sesi/:id/hapus", authmw.RequirePerm("event.update"), a.handleSessionDelete)
	g.Post("/sesi/:id/salin", authmw.RequirePerm("event.update"), a.handleSessionCopy)
	g.Post("/ruang/:id/anggota", authmw.RequirePerm("event.update"), a.handleRoomMemberAdd)
	g.Post("/ruang/:id/anggota/hapus", authmw.RequirePerm("event.update"), a.handleRoomMemberRemove)
	g.Post("/ruang/:id/unggah", authmw.RequirePerm("event.update"), a.handleRoomMemberUpload)
	g.Get("/:id/kartu", a.handleEventPrintCards)
	g.Get("/:id/hadir", a.handleEventPrintAttendance)
}

func (a *App) registerScheduleRoutes(admin fiber.Router) {
	g := admin.Group("/jadwal", authmw.RequirePerm("jadwal.view"))

	g.Get("/", a.handleScheduleList)
	g.Get("/baru", authmw.RequirePerm("jadwal.create"), a.handleScheduleNew)
	g.Post("/baru", authmw.RequirePerm("jadwal.create"), a.handleScheduleCreate)
	g.Get("/:id", a.handleScheduleDetail)
	g.Get("/:id/edit", authmw.RequirePerm("jadwal.update"), a.handleScheduleEdit)
	g.Post("/:id/edit", authmw.RequirePerm("jadwal.update"), a.handleScheduleUpdate)
	g.Post("/hapus", authmw.RequirePerm("jadwal.delete"), a.handleScheduleDelete)
	g.Post("/hapus-semua", authmw.RequirePerm("jadwal.delete"), a.handleScheduleDeleteAll)
	g.Post("/transfer", authmw.RequirePerm("jadwal.update"), a.handleScheduleTransfer)
	g.Post("/:id/duplikat", authmw.RequirePerm("jadwal.create"), a.handleScheduleDuplicate)
	g.Post("/:id/token", authmw.RequirePerm("token.create"), a.handleScheduleToken)
	g.Post("/:id/token/revoke", authmw.RequirePerm("token.delete"), a.handleScheduleTokenRevoke)
	g.Post("/:id/peserta", authmw.RequirePerm("jadwal.update"), a.handleScheduleStudentAdd)
	g.Post("/:id/peserta/unggah", authmw.RequirePerm("jadwal.update"), a.handleScheduleStudentUpload)
}

func (a *App) handleEventList(c *fiber.Ctx) error {
	sess, groups, can, csrf, ok := a.masterCtx(c, "event")
	if !ok {
		return nil
	}
	q := c.Query("q")
	events, err := a.events.ListEvents(c.UserContext(), q)
	if err != nil {
		a.log.Error("event list", "err", err)
		return err
	}
	rows := make([]web.TableRow, 0, len(events))
	for _, e := range events {
		status := "Nonaktif"
		if e.IsActive {
			status = "Aktif"
		}
		rows = append(rows, web.TableRow{
			ID: e.ID.String(),
			Cells: map[string]string{
				"code":      e.Code,
				"name":      e.Name,
				"period":    eventPeriod(e),
				"rooms":     strconv.FormatInt(e.RoomCount, 10),
				"sessions":  strconv.FormatInt(e.SessionCount, 10),
				"schedules": strconv.FormatInt(e.ScheduleCount, 10),
				"status":    status,
			},
			Badge: map[string]string{"status": status},
		})
	}
	total := len(rows)
	rows, page, per := pageTableRows(c, rows, 25)
	cfg := web.TableConfig{
		Title:             "Event",
		BasePath:          paths.Admin + "/event",
		CreateURL:         paths.Admin + "/event/baru",
		CreatePerm:        "event.create",
		Columns:           eventColumns(),
		Rows:              rows,
		Actions:           eventActions(),
		Selectable:        can("event.delete"),
		BulkActions:       []web.TableAction{{Label: "Hapus terpilih", Method: "POST", Perm: "event.delete", Danger: true}},
		Query:             q,
		Page:              page,
		PerPage:           per,
		PerPageChoice:     true,
		Total:             int64(total),
		Flash:             c.Query("ok"),
		Error:             c.Query("err"),
		CSRF:              csrf,
		EmptyText:         "Belum ada event",
		SearchPlaceholder: "Cari kode atau nama event",
	}
	return renderHTML(c, web.EventListPage(sess, groups, can, cfg))
}

func eventColumns() []web.TableColumn {
	return []web.TableColumn{
		{Key: "code", Label: "Kode", Mono: true, Nowrap: true},
		{Key: "name", Label: "Nama"},
		{Key: "period", Label: "Periode", Nowrap: true},
		{Key: "rooms", Label: "Ruang", Align: "right"},
		{Key: "sessions", Label: "Sesi", Align: "right"},
		{Key: "schedules", Label: "Jadwal", Align: "right"},
		{Key: "status", Label: "Status"},
	}
}

func eventActions() []web.TableAction {
	return []web.TableAction{
		{Label: "Detail", Href: paths.Admin + "/event/{id}", Perm: "event.view"},
		{Label: "Ubah", Href: paths.Admin + "/event/{id}/edit", Perm: "event.update"},
	}
}

func eventPeriod(e service.Event) string {
	start := "-"
	end := "-"
	if e.StartsOn != nil {
		start = e.StartsOn.Format("2006-01-02")
	}
	if e.EndsOn != nil {
		end = e.EndsOn.Format("2006-01-02")
	}
	return start + " s.d. " + end
}

func (a *App) handleEventNew(c *fiber.Ctx) error {
	return a.renderEventForm(c, &web.EventFormView{IsActive: true}, "")
}

func (a *App) handleEventCreate(c *fiber.Ctx) error {
	in := eventInputFrom(c)
	id, err := a.events.CreateEvent(c.UserContext(), in)
	if err != nil {
		return a.renderEventForm(c, eventViewFrom(in, ""), eventErrMsg(err))
	}
	a.audit(c, "event.create", id.String(), map[string]any{"code": in.Code})
	return c.Redirect(paths.Admin+"/event?ok="+url.QueryEscape("Event ditambahkan"), fiber.StatusSeeOther)
}

func (a *App) handleEventEdit(c *fiber.Ctx) error {
	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return fiber.NewError(fiber.StatusNotFound, "event tidak ditemukan")
	}
	e, err := a.events.GetEvent(c.UserContext(), id)
	if err != nil {
		return a.eventNotFound(err)
	}
	return a.renderEventForm(c, eventViewFromService(e), "")
}

func (a *App) handleEventUpdate(c *fiber.Ctx) error {
	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return fiber.NewError(fiber.StatusNotFound, "event tidak ditemukan")
	}
	in := eventInputFrom(c)
	if err := a.events.UpdateEvent(c.UserContext(), id, in); err != nil {
		return a.renderEventForm(c, eventViewFrom(in, id.String()), eventErrMsg(err))
	}
	a.audit(c, "event.update", id.String(), map[string]any{"code": in.Code})
	return c.Redirect(paths.Admin+"/event?ok="+url.QueryEscape("Event diperbarui"), fiber.StatusSeeOther)
}

func (a *App) handleEventDelete(c *fiber.Ctx) error {
	ids := collectIDs(c)
	if len(ids) == 0 {
		return c.Redirect(paths.Admin+"/event?err="+url.QueryEscape("Tidak ada event dipilih"), fiber.StatusSeeOther)
	}
	if err := a.events.DeleteEvents(c.UserContext(), ids); err != nil {
		return c.Redirect(paths.Admin+"/event?err="+url.QueryEscape(eventErrMsg(err)), fiber.StatusSeeOther)
	}
	a.audit(c, "event.delete", "", map[string]any{"count": len(ids)})
	return c.Redirect(paths.Admin+"/event?ok="+url.QueryEscape("Event dihapus"), fiber.StatusSeeOther)
}

func (a *App) handleEventDetail(c *fiber.Ctx) error {
	sess, groups, can, csrf, ok := a.masterCtx(c, "event")
	if !ok {
		return nil
	}
	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return fiber.NewError(fiber.StatusNotFound, "event tidak ditemukan")
	}
	e, err := a.events.GetEvent(c.UserContext(), id)
	if err != nil {
		return a.eventNotFound(err)
	}
	rooms, err := a.events.ListRooms(c.UserContext(), id)
	if err != nil {
		return err
	}
	sessions, err := a.events.ListSessions(c.UserContext(), id)
	if err != nil {
		return err
	}
	v := web.EventDetailView{Event: *eventViewFromService(e)}
	for _, r := range rooms {
		v.Rooms = append(v.Rooms, web.RoomFormView{
			ID:       r.ID.String(),
			EventID:  r.EventID.String(),
			Name:     r.Name,
			Capacity: r.Capacity,
			Location: r.Location,
		})
	}
	for _, s := range sessions {
		v.Sessions = append(v.Sessions, web.SessionFormView{
			ID:        s.ID.String(),
			EventID:   s.EventID.String(),
			Name:      s.Name,
			StartsAt:  s.StartsAt.Format("2006-01-02 15:04"),
			EndsAt:    s.EndsAt.Format("2006-01-02 15:04"),
			IsDefault: s.IsDefault,
		})
	}
	v.Majors = a.majorFilterOpts(c)
	v.Groups = a.groupFilterOpts(c)
	return renderHTML(c, web.EventDetailPage(sess, groups, can, v, c.Query("err"), csrf))
}

func (a *App) handleEventPrintCards(c *fiber.Ctx) error {
	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return fiber.NewError(fiber.StatusNotFound, "event tidak ditemukan")
	}
	e, err := a.events.GetEvent(c.UserContext(), id)
	if err != nil {
		return a.eventNotFound(err)
	}
	roomID := uuid.Nil
	if raw := c.Query("ruang"); raw != "" {
		if parsed, perr := uuid.Parse(raw); perr == nil {
			roomID = parsed
		}
	}
	parts, err := a.events.ListParticipants(c.UserContext(), id, roomID)
	if err != nil {
		return err
	}
	set, err := a.studentSetFromQuery(c, true)
	if err != nil {
		return err
	}
	p := web.PrintCards{EventID: e.ID.String(), EventName: e.Name}
	for _, r := range parts {
		if set != nil && !set[r.StudentID] {
			continue
		}
		p.Rows = append(p.Rows, web.PrintCardRow{
			ExamNo:      r.ExamNo,
			StudentName: r.StudentName,
			MajorName:   r.MajorName,
			RoomName:    r.RoomName,
			SessionName: r.SessionName,
			EventName:   e.Name,
			SeatNo:      r.SeatNo,
		})
	}
	return renderHTML(c, web.PrintCardsPage(p))
}

func (a *App) handleEventPrintAttendance(c *fiber.Ctx) error {
	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return fiber.NewError(fiber.StatusNotFound, "event tidak ditemukan")
	}
	e, err := a.events.GetEvent(c.UserContext(), id)
	if err != nil {
		return a.eventNotFound(err)
	}
	roomID := uuid.Nil
	roomName := ""
	if raw := c.Query("ruang"); raw != "" {
		if parsed, perr := uuid.Parse(raw); perr == nil {
			roomID = parsed
			if room, rerr := a.events.GetRoom(c.UserContext(), parsed); rerr == nil {
				roomName = room.Name
			}
		}
	}
	parts, err := a.events.ListParticipants(c.UserContext(), id, roomID)
	if err != nil {
		return err
	}
	p := web.PrintAttendance{EventID: e.ID.String(), EventName: e.Name, RoomName: roomName}
	for i, r := range parts {
		p.Rows = append(p.Rows, web.PrintAttendanceRow{
			Number:      i + 1,
			ExamNo:      r.ExamNo,
			StudentName: r.StudentName,
			MajorName:   r.MajorName,
			RoomName:    r.RoomName,
			SeatNo:      r.SeatNo,
		})
	}
	return renderHTML(c, web.PrintAttendancePage(p))
}

func (a *App) handleRoomCreate(c *fiber.Ctx) error {
	eventID, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return fiber.NewError(fiber.StatusNotFound, "event tidak ditemukan")
	}
	capacity, _ := strconv.ParseInt(c.FormValue("capacity"), 10, 32)
	if _, err := a.events.CreateRoom(c.UserContext(), eventID, c.FormValue("name"), int32(capacity), c.FormValue("location")); err != nil { //nolint:gosec // dibatasi ParseInt 32 bit
		return c.Redirect(paths.Admin+"/event/"+eventID.String()+"?err="+url.QueryEscape(eventErrMsg(err)), fiber.StatusSeeOther)
	}
	a.audit(c, "event.room.create", eventID.String(), nil)
	return c.Redirect(paths.Admin+"/event/"+eventID.String()+"?ok="+url.QueryEscape("Ruang ditambahkan"), fiber.StatusSeeOther)
}

func (a *App) handleRoomDelete(c *fiber.Ctx) error {
	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return fiber.NewError(fiber.StatusNotFound, "ruang tidak ditemukan")
	}
	if err := a.events.DeleteRooms(c.UserContext(), []uuid.UUID{id}); err != nil {
		return c.Redirect(paths.Admin+"/event?err="+url.QueryEscape(eventErrMsg(err)), fiber.StatusSeeOther)
	}
	a.audit(c, "event.room.delete", id.String(), nil)
	return c.Redirect(paths.Admin+"/event?ok="+url.QueryEscape("Ruang dihapus"), fiber.StatusSeeOther)
}

func (a *App) handleSessionCreate(c *fiber.Ctx) error {
	eventID, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return fiber.NewError(fiber.StatusNotFound, "event tidak ditemukan")
	}
	isDefault := c.FormValue("is_default") == "1"
	if _, err := a.events.CreateSession(c.UserContext(), eventID, c.FormValue("name"), c.FormValue("starts_at"), c.FormValue("ends_at"), isDefault); err != nil {
		return c.Redirect(paths.Admin+"/event/"+eventID.String()+"?err="+url.QueryEscape(eventErrMsg(err)), fiber.StatusSeeOther)
	}
	a.audit(c, "event.session.create", eventID.String(), nil)
	return c.Redirect(paths.Admin+"/event/"+eventID.String()+"?ok="+url.QueryEscape("Sesi ditambahkan"), fiber.StatusSeeOther)
}

func (a *App) handleSessionDelete(c *fiber.Ctx) error {
	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return fiber.NewError(fiber.StatusNotFound, "sesi tidak ditemukan")
	}
	if err := a.events.DeleteSessions(c.UserContext(), []uuid.UUID{id}); err != nil {
		return c.Redirect(paths.Admin+"/event?err="+url.QueryEscape(eventErrMsg(err)), fiber.StatusSeeOther)
	}
	a.audit(c, "event.session.delete", id.String(), nil)
	return c.Redirect(paths.Admin+"/event?ok="+url.QueryEscape("Sesi dihapus"), fiber.StatusSeeOther)
}

func (a *App) handleSessionCopy(c *fiber.Ctx) error {
	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return fiber.NewError(fiber.StatusNotFound, "sesi tidak ditemukan")
	}
	src, err := a.events.GetSession(c.UserContext(), id)
	if err != nil {
		return c.Redirect(paths.Admin+"/event?err="+url.QueryEscape(eventErrMsg(err)), fiber.StatusSeeOther)
	}
	if _, err := a.events.CopySession(c.UserContext(), id, c.FormValue("name")); err != nil {
		return c.Redirect(paths.Admin+"/event/"+src.EventID.String()+"?err="+url.QueryEscape(eventErrMsg(err)), fiber.StatusSeeOther)
	}
	a.audit(c, "event.session.copy", id.String(), nil)
	return c.Redirect(paths.Admin+"/event/"+src.EventID.String()+"?ok="+url.QueryEscape("Sesi disalin"), fiber.StatusSeeOther)
}

func (a *App) handleRoomMemberAdd(c *fiber.Ctx) error {
	roomID, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return fiber.NewError(fiber.StatusNotFound, "ruang tidak ditemukan")
	}
	room, err := a.events.GetRoom(c.UserContext(), roomID)
	if err != nil {
		return c.Redirect(paths.Admin+"/event?err="+url.QueryEscape(eventErrMsg(err)), fiber.StatusSeeOther)
	}
	examNos := strings.Split(c.FormValue("exam_nos"), ",")
	added, missing, err := a.events.AddRoomMembersByExamNo(c.UserContext(), roomID, examNos)
	if err != nil {
		return c.Redirect(paths.Admin+"/event/"+room.EventID.String()+"?err="+url.QueryEscape(eventErrMsg(err)), fiber.StatusSeeOther)
	}
	a.audit(c, "event.room.member.add", roomID.String(), map[string]any{"added": added, "missing": len(missing)})
	msg := "Peserta ditambahkan: " + strconv.Itoa(added)
	if len(missing) > 0 {
		msg += ", tidak ditemukan: " + strings.Join(missing, ", ")
	}
	return c.Redirect(paths.Admin+"/event/"+room.EventID.String()+"?ok="+url.QueryEscape(msg), fiber.StatusSeeOther)
}

func (a *App) handleRoomMemberRemove(c *fiber.Ctx) error {
	roomID, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return fiber.NewError(fiber.StatusNotFound, "ruang tidak ditemukan")
	}
	room, err := a.events.GetRoom(c.UserContext(), roomID)
	if err != nil {
		return c.Redirect(paths.Admin+"/event?err="+url.QueryEscape(eventErrMsg(err)), fiber.StatusSeeOther)
	}
	studentID, err := uuid.Parse(c.FormValue("student_id"))
	if err != nil {
		return c.Redirect(paths.Admin+"/event/"+room.EventID.String()+"?err="+url.QueryEscape("Peserta tidak valid"), fiber.StatusSeeOther)
	}
	if err := a.events.RemoveRoomMembers(c.UserContext(), roomID, []uuid.UUID{studentID}); err != nil {
		return c.Redirect(paths.Admin+"/event/"+room.EventID.String()+"?err="+url.QueryEscape(eventErrMsg(err)), fiber.StatusSeeOther)
	}
	a.audit(c, "event.room.member.remove", roomID.String(), nil)
	return c.Redirect(paths.Admin+"/event/"+room.EventID.String()+"?ok="+url.QueryEscape("Peserta dikeluarkan"), fiber.StatusSeeOther)
}

func (a *App) handleRoomMemberUpload(c *fiber.Ctx) error {
	roomID, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return fiber.NewError(fiber.StatusNotFound, "ruang tidak ditemukan")
	}
	room, err := a.events.GetRoom(c.UserContext(), roomID)
	if err != nil {
		return c.Redirect(paths.Admin+"/event?err="+url.QueryEscape(eventErrMsg(err)), fiber.StatusSeeOther)
	}
	fh, ferr := c.FormFile("file")
	if ferr != nil {
		return c.Redirect(paths.Admin+"/event/"+room.EventID.String()+"?err="+url.QueryEscape("File wajib diunggah"), fiber.StatusSeeOther)
	}
	if fh.Size > maxImportBytes {
		return c.Redirect(paths.Admin+"/event/"+room.EventID.String()+"?err="+url.QueryEscape("Ukuran file maksimal 5 MB"), fiber.StatusSeeOther)
	}
	f, oerr := fh.Open()
	if oerr != nil {
		return oerr
	}
	defer f.Close()
	data, rerr := io.ReadAll(io.LimitReader(f, maxImportBytes))
	if rerr != nil {
		return rerr
	}
	examNos := parseExamNoList(data)
	if len(examNos) == 0 {
		return c.Redirect(paths.Admin+"/event/"+room.EventID.String()+"?err="+url.QueryEscape("Tidak ada nomor ujian pada file"), fiber.StatusSeeOther)
	}
	added, missing, aerr := a.events.AddRoomMembersByExamNo(c.UserContext(), roomID, examNos)
	if aerr != nil {
		return c.Redirect(paths.Admin+"/event/"+room.EventID.String()+"?err="+url.QueryEscape(eventErrMsg(aerr)), fiber.StatusSeeOther)
	}
	a.audit(c, "event.room.member.upload", roomID.String(), map[string]any{"added": added, "missing": len(missing)})
	msg := "Peserta ditambahkan: " + strconv.Itoa(added)
	if len(missing) > 0 {
		msg += ", tidak ditemukan: " + strings.Join(missing, ", ")
	}
	return c.Redirect(paths.Admin+"/event/"+room.EventID.String()+"?ok="+url.QueryEscape(msg), fiber.StatusSeeOther)
}

// parseExamNoList membaca daftar nomor ujian dari file teks/CSV sederhana.
func parseExamNoList(data []byte) []string {
	text := strings.ReplaceAll(string(data), "\r\n", "\n")
	lines := strings.Split(text, "\n")
	out := make([]string, 0, len(lines))
	for _, line := range lines {
		for _, cell := range strings.Split(line, ",") {
			cell = strings.TrimSpace(strings.Trim(cell, `"`))
			if cell == "" {
				continue
			}
			out = append(out, cell)
		}
	}
	return out
}

func (a *App) renderEventForm(c *fiber.Ctx, e *web.EventFormView, errMsg string) error {
	sess, groups, can, csrf, ok := a.masterCtx(c, "event")
	if !ok {
		return nil
	}
	return renderHTML(c, web.EventFormPage(sess, groups, can, e, errMsg, csrf))
}

func eventInputFrom(c *fiber.Ctx) service.EventInput {
	return service.EventInput{
		Code:        strings.TrimSpace(c.FormValue("code")),
		Name:        strings.TrimSpace(c.FormValue("name")),
		Description: strings.TrimSpace(c.FormValue("description")),
		StartsOn:    strings.TrimSpace(c.FormValue("starts_on")),
		EndsOn:      strings.TrimSpace(c.FormValue("ends_on")),
		IsActive:    c.FormValue("is_active") == "1",
	}
}

func eventViewFrom(in service.EventInput, id string) *web.EventFormView {
	return &web.EventFormView{
		ID:          id,
		Code:        in.Code,
		Name:        in.Name,
		Description: in.Description,
		StartsOn:    in.StartsOn,
		EndsOn:      in.EndsOn,
		IsActive:    in.IsActive,
	}
}

func eventViewFromService(e *service.Event) *web.EventFormView {
	v := &web.EventFormView{
		ID:          e.ID.String(),
		Code:        e.Code,
		Name:        e.Name,
		Description: e.Description,
		IsActive:    e.IsActive,
	}
	if e.StartsOn != nil {
		v.StartsOn = e.StartsOn.Format("2006-01-02")
	}
	if e.EndsOn != nil {
		v.EndsOn = e.EndsOn.Format("2006-01-02")
	}
	return v
}

func (a *App) eventNotFound(err error) error {
	if errors.Is(err, service.ErrNotFound) {
		return fiber.NewError(fiber.StatusNotFound, "event tidak ditemukan")
	}
	return err
}

func eventErrMsg(err error) string {
	switch {
	case err == nil:
		return ""
	case errors.Is(err, service.ErrNotFound):
		return "Data tidak ditemukan"
	case errors.Is(err, service.ErrValidation):
		return strings.TrimPrefix(err.Error(), service.ErrValidation.Error()+": ")
	default:
		return "Gagal menyimpan data"
	}
}

// handleScheduleList menampilkan daftar jadwal.
func (a *App) handleScheduleList(c *fiber.Ctx) error {
	sess, groups, can, csrf, ok := a.masterCtx(c, "jadwal")
	if !ok {
		return nil
	}
	eventID := c.Query("event")
	if eventID == "" {
		eventID = uuidQuery(c, "event_id")
	}
	all, err := a.events.ListSchedules(c.UserContext(), eventID)
	if err != nil {
		a.log.Error("schedule list", "err", err)
		return err
	}
	q := strings.ToLower(strings.TrimSpace(c.Query("q")))
	date, status := c.Query("tanggal"), c.Query("status")
	sessDate := a.sessionDates(c)
	schedules := all[:0]
	for _, s := range all {
		if q != "" && !strings.Contains(strings.ToLower(s.Name), q) {
			continue
		}
		if status == "aktif" && !s.IsActive || status == "nonaktif" && s.IsActive {
			continue
		}
		if date != "" && (s.SessionID == nil || sessDate[*s.SessionID] != date) {
			continue
		}
		schedules = append(schedules, s)
	}
	rows := make([]web.TableRow, 0, len(schedules))
	for _, s := range schedules {
		status := "Nonaktif"
		if s.IsActive {
			status = "Aktif"
		}
		rows = append(rows, web.TableRow{
			ID: s.ID.String(),
			Cells: map[string]string{
				"event":    s.EventName,
				"name":     s.Name,
				"session":  scheduleSessionName(s),
				"room":     scheduleRoomName(s),
				"duration": strconv.FormatInt(int64(s.DurationMin), 10) + " menit",
				"parts":    strconv.FormatInt(s.PartCount, 10),
				"status":   status,
			},
			Badge: map[string]string{"status": status},
		})
	}
	total := len(rows)
	rows, page, per := pageTableRows(c, rows, 25)
	cfg := web.TableConfig{
		Title:             "Jadwal Ujian",
		BasePath:          paths.Admin + "/jadwal",
		CreateURL:         paths.Admin + "/jadwal/baru",
		CreatePerm:        "jadwal.create",
		Columns:           scheduleColumns(),
		Rows:              rows,
		Actions:           scheduleActions(),
		Selectable:        can("jadwal.delete"),
		BulkActions:       []web.TableAction{{Label: "Hapus terpilih", Method: "POST", Perm: "jadwal.delete", Danger: true}},
		Query:             c.Query("q"),
		Page:              page,
		PerPage:           per,
		PerPageChoice:     true,
		Total:             int64(total),
		Flash:             c.Query("ok"),
		Error:             c.Query("err"),
		CSRF:              csrf,
		EmptyText:         "Belum ada jadwal",
		SearchPlaceholder: "Cari nama jadwal",
		Filters: []web.TableFilter{
			{Name: "event_id", Label: "event", Value: eventID, Options: a.eventFilterOpts(c)},
			{Name: "status", Label: "status", Value: status, Options: []web.SelectOption{{Value: "aktif", Label: "Aktif"}, {Value: "nonaktif", Label: "Nonaktif"}}},
			{Name: "tanggal", Label: "Tanggal sesi", Type: "date", Value: date},
		},
	}
	bulk := web.ScheduleBulkView{EventFilter: eventID, Total: len(all)}
	events, _ := a.events.ListEvents(c.UserContext(), "")
	for _, e := range events {
		if e.ID.String() == eventID {
			bulk.EventLabel = e.Name
		}
		bulk.Targets = append(bulk.Targets, web.SelectOption{Value: e.ID.String() + "|", Label: e.Name + " (tanpa sesi)"})
		ss, _ := a.events.ListSessions(c.UserContext(), e.ID)
		for _, se := range ss {
			bulk.Targets = append(bulk.Targets, web.SelectOption{Value: e.ID.String() + "|" + se.ID.String(), Label: e.Name + " / " + se.Name})
		}
	}
	return renderHTML(c, web.ScheduleListPage(sess, groups, can, cfg, bulk))
}

// sessionDates memetakan ID sesi ke tanggal mulai (YYYY-MM-DD, zona lokal server).
func (a *App) sessionDates(c *fiber.Ctx) map[uuid.UUID]string {
	out := map[uuid.UUID]string{}
	events, _ := a.events.ListEvents(c.UserContext(), "")
	for _, e := range events {
		ss, _ := a.events.ListSessions(c.UserContext(), e.ID)
		for _, s := range ss {
			out[s.ID] = s.StartsAt.Local().Format("2006-01-02")
		}
	}
	return out
}

func scheduleColumns() []web.TableColumn {
	return []web.TableColumn{
		{Key: "event", Label: "Event"},
		{Key: "name", Label: "Nama"},
		{Key: "session", Label: "Sesi"},
		{Key: "room", Label: "Ruang"},
		{Key: "duration", Label: "Durasi", Nowrap: true},
		{Key: "parts", Label: "Bank", Align: "right"},
		{Key: "status", Label: "Status"},
	}
}

func scheduleActions() []web.TableAction {
	return []web.TableAction{
		{Label: "Detail", Href: paths.Admin + "/jadwal/{id}", Perm: "jadwal.view"},
		{Label: "Ubah", Href: paths.Admin + "/jadwal/{id}/edit", Perm: "jadwal.update"},
		{Label: "Duplikat", Href: paths.Admin + "/jadwal/{id}/duplikat", Method: "POST", Perm: "jadwal.create"},
	}
}

func scheduleSessionName(s service.Schedule) string {
	if s.SessionName == "" {
		return "-"
	}
	return s.SessionName
}

func scheduleRoomName(s service.Schedule) string {
	if s.RoomName == "" {
		return "Semua"
	}
	return s.RoomName
}

func (a *App) handleScheduleNew(c *fiber.Ctx) error {
	return a.renderScheduleForm(c, &web.ScheduleFormView{DurationMin: 90, IsActive: true, UseToken: true, AllowVoid: true}, "")
}

func (a *App) handleScheduleCreate(c *fiber.Ctx) error {
	in := scheduleInputFrom(c)
	id, err := a.events.CreateSchedule(c.UserContext(), in)
	if err != nil {
		a.log.Error("schedule create", "err", err)
		return a.renderScheduleForm(c, scheduleViewFrom(in, ""), eventErrMsg(err))
	}
	a.audit(c, "jadwal.create", id.String(), map[string]any{"name": in.Name})
	return c.Redirect(paths.Admin+"/jadwal?ok="+url.QueryEscape("Jadwal ditambahkan"), fiber.StatusSeeOther)
}

func (a *App) handleScheduleEdit(c *fiber.Ctx) error {
	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return fiber.NewError(fiber.StatusNotFound, "jadwal tidak ditemukan")
	}
	sc, err := a.events.GetSchedule(c.UserContext(), id)
	if err != nil {
		return a.scheduleNotFound(err)
	}
	parts, err := a.events.ListParts(c.UserContext(), id)
	if err != nil {
		return err
	}
	v := scheduleViewFromService(sc)
	for _, p := range parts {
		v.Parts = append(v.Parts, web.SchedulePartView{
			BankID:   p.BankID.String(),
			BankName: p.BankName,
			Position: p.Position,
			Weight:   strconv.FormatFloat(p.Weight, 'f', -1, 64),
		})
	}
	return a.renderScheduleForm(c, v, "")
}

func (a *App) handleScheduleUpdate(c *fiber.Ctx) error {
	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return fiber.NewError(fiber.StatusNotFound, "jadwal tidak ditemukan")
	}
	in := scheduleInputFrom(c)
	if err := a.events.UpdateSchedule(c.UserContext(), id, in); err != nil {
		return a.renderScheduleForm(c, scheduleViewFrom(in, id.String()), eventErrMsg(err))
	}
	a.audit(c, "jadwal.update", id.String(), map[string]any{"name": in.Name})
	return c.Redirect(paths.Admin+"/jadwal?ok="+url.QueryEscape("Jadwal diperbarui"), fiber.StatusSeeOther)
}

func (a *App) handleScheduleDelete(c *fiber.Ctx) error {
	ids := collectIDs(c)
	if len(ids) == 0 {
		return c.Redirect(paths.Admin+"/jadwal?err="+url.QueryEscape("Tidak ada jadwal dipilih"), fiber.StatusSeeOther)
	}
	if err := a.events.DeleteSchedules(c.UserContext(), ids); err != nil {
		return c.Redirect(paths.Admin+"/jadwal?err="+url.QueryEscape(eventErrMsg(err)), fiber.StatusSeeOther)
	}
	a.audit(c, "jadwal.delete", "", map[string]any{"count": len(ids)})
	return c.Redirect(paths.Admin+"/jadwal?ok="+url.QueryEscape("Jadwal dihapus"), fiber.StatusSeeOther)
}

func (a *App) handleScheduleDeleteAll(c *fiber.Ctx) error {
	eventID := strings.TrimSpace(c.FormValue("event_id"))
	all, err := a.events.ListSchedules(c.UserContext(), eventID)
	if err != nil {
		return err
	}
	ids := make([]uuid.UUID, 0, len(all))
	for _, s := range all {
		ids = append(ids, s.ID)
	}
	back := paths.Admin + "/jadwal"
	if eventID != "" {
		back += "?event_id=" + url.QueryEscape(eventID) + "&"
	} else {
		back += "?"
	}
	if len(ids) == 0 {
		return c.Redirect(back+"err="+url.QueryEscape("Tidak ada jadwal"), fiber.StatusSeeOther)
	}
	if err := a.events.DeleteSchedules(c.UserContext(), ids); err != nil {
		return c.Redirect(back+"err="+url.QueryEscape(eventErrMsg(err)), fiber.StatusSeeOther)
	}
	a.audit(c, "jadwal.delete_all", eventID, map[string]any{"count": len(ids)})
	return c.Redirect(back+"ok="+url.QueryEscape(strconv.Itoa(len(ids))+" jadwal dihapus"), fiber.StatusSeeOther)
}

func (a *App) handleScheduleTransfer(c *fiber.Ctx) error {
	ids := collectIDs(c)
	if len(ids) == 0 {
		return c.Redirect(paths.Admin+"/jadwal?err="+url.QueryEscape("Tidak ada jadwal dipilih"), fiber.StatusSeeOther)
	}
	evRaw, sessRaw, _ := strings.Cut(c.FormValue("target"), "|")
	eventID, err := uuid.Parse(evRaw)
	if err != nil {
		return c.Redirect(paths.Admin+"/jadwal?err="+url.QueryEscape("Event tujuan tidak valid"), fiber.StatusSeeOther)
	}
	n, err := a.events.TransferSchedules(c.UserContext(), ids, eventID, sessRaw)
	if err != nil {
		return c.Redirect(paths.Admin+"/jadwal?err="+url.QueryEscape(eventErrMsg(err)), fiber.StatusSeeOther)
	}
	a.audit(c, "jadwal.transfer", eventID.String(), map[string]any{"count": n, "session_id": sessRaw})
	return c.Redirect(paths.Admin+"/jadwal?event_id="+eventID.String()+"&ok="+url.QueryEscape(strconv.FormatInt(n, 10)+" jadwal dipindahkan"), fiber.StatusSeeOther)
}

func (a *App) handleScheduleDuplicate(c *fiber.Ctx) error {
	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return fiber.NewError(fiber.StatusNotFound, "jadwal tidak ditemukan")
	}
	newID, err := a.events.DuplicateSchedule(c.UserContext(), id)
	if err != nil {
		return c.Redirect(paths.Admin+"/jadwal?err="+url.QueryEscape(eventErrMsg(err)), fiber.StatusSeeOther)
	}
	a.audit(c, "schedule.duplicate", newID.String(), map[string]any{"source": id.String()})
	return c.Redirect(paths.Admin+"/jadwal?ok="+url.QueryEscape("Jadwal diduplikasi"), fiber.StatusSeeOther)
}

func (a *App) handleScheduleToken(c *fiber.Ctx) error {
	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return fiber.NewError(fiber.StatusNotFound, "jadwal tidak ditemukan")
	}
	back := paths.Admin + "/jadwal/" + id.String()
	if c.Query("back") == "token" {
		back = paths.Admin + "/token"
	}
	ttl := a.settings.GetInt(c.UserContext(), "security.token_ttl")
	if ttl <= 0 {
		ttl = 900
	}
	var by uuid.UUID
	if sess, ok := authmw.SessionFrom(c); ok {
		by, _ = uuid.Parse(sess.UserID)
	}
	token, _, err := a.events.GenerateToken(c.UserContext(), id, time.Duration(ttl)*time.Second, by)
	if err != nil {
		return c.Redirect(back+"?err="+url.QueryEscape(eventErrMsg(err)), fiber.StatusSeeOther)
	}
	a.audit(c, "token.create", id.String(), map[string]any{"ttl_sec": ttl})
	return c.Redirect(back+"?ok="+url.QueryEscape("Token dibuat: "+token), fiber.StatusSeeOther)
}

func (a *App) handleScheduleTokenRevoke(c *fiber.Ctx) error {
	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return fiber.NewError(fiber.StatusNotFound, "jadwal tidak ditemukan")
	}
	back := paths.Admin + "/jadwal/" + id.String()
	if c.Query("back") == "token" {
		back = paths.Admin + "/token"
	}
	if err := a.events.RevokeToken(c.UserContext(), id); err != nil {
		return c.Redirect(back+"?err="+url.QueryEscape(eventErrMsg(err)), fiber.StatusSeeOther)
	}
	a.audit(c, "token.revoke", id.String(), nil)
	return c.Redirect(back+"?ok="+url.QueryEscape("Token dicabut"), fiber.StatusSeeOther)
}

func (a *App) handleScheduleStudentAdd(c *fiber.Ctx) error {
	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return fiber.NewError(fiber.StatusNotFound, "jadwal tidak ditemukan")
	}
	examNos := strings.Split(c.FormValue("exam_nos"), ",")
	added, missing, aerr := a.events.AddScheduleStudentsByExamNo(c.UserContext(), id, examNos)
	if aerr != nil {
		return c.Redirect(paths.Admin+"/jadwal/"+id.String()+"?err="+url.QueryEscape(eventErrMsg(aerr)), fiber.StatusSeeOther)
	}
	a.audit(c, "jadwal.student.add", id.String(), map[string]any{"added": added, "missing": len(missing)})
	msg := "Peserta ditambahkan: " + strconv.Itoa(added)
	if len(missing) > 0 {
		msg += ", tidak ditemukan: " + strings.Join(missing, ", ")
	}
	return c.Redirect(paths.Admin+"/jadwal/"+id.String()+"?ok="+url.QueryEscape(msg), fiber.StatusSeeOther)
}

func (a *App) handleScheduleStudentUpload(c *fiber.Ctx) error {
	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return fiber.NewError(fiber.StatusNotFound, "jadwal tidak ditemukan")
	}
	fh, ferr := c.FormFile("file")
	if ferr != nil {
		return c.Redirect(paths.Admin+"/jadwal/"+id.String()+"?err="+url.QueryEscape("File wajib diunggah"), fiber.StatusSeeOther)
	}
	if fh.Size > maxImportBytes {
		return c.Redirect(paths.Admin+"/jadwal/"+id.String()+"?err="+url.QueryEscape("Ukuran file maksimal 5 MB"), fiber.StatusSeeOther)
	}
	f, oerr := fh.Open()
	if oerr != nil {
		return oerr
	}
	defer f.Close()
	data, rerr := io.ReadAll(io.LimitReader(f, maxImportBytes))
	if rerr != nil {
		return rerr
	}
	examNos := parseExamNoList(data)
	if len(examNos) == 0 {
		return c.Redirect(paths.Admin+"/jadwal/"+id.String()+"?err="+url.QueryEscape("Tidak ada nomor ujian pada file"), fiber.StatusSeeOther)
	}
	added, missing, aerr := a.events.AddScheduleStudentsByExamNo(c.UserContext(), id, examNos)
	if aerr != nil {
		return c.Redirect(paths.Admin+"/jadwal/"+id.String()+"?err="+url.QueryEscape(eventErrMsg(aerr)), fiber.StatusSeeOther)
	}
	a.audit(c, "jadwal.student.upload", id.String(), map[string]any{"added": added, "missing": len(missing)})
	msg := "Peserta ditambahkan: " + strconv.Itoa(added)
	if len(missing) > 0 {
		msg += ", tidak ditemukan: " + strings.Join(missing, ", ")
	}
	return c.Redirect(paths.Admin+"/jadwal/"+id.String()+"?ok="+url.QueryEscape(msg), fiber.StatusSeeOther)
}

func (a *App) handleScheduleDetail(c *fiber.Ctx) error {
	sess, groups, can, csrf, ok := a.masterCtx(c, "jadwal")
	if !ok {
		return nil
	}
	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return fiber.NewError(fiber.StatusNotFound, "jadwal tidak ditemukan")
	}
	sc, err := a.events.GetSchedule(c.UserContext(), id)
	if err != nil {
		return a.scheduleNotFound(err)
	}
	parts, err := a.events.ListParts(c.UserContext(), id)
	if err != nil {
		return err
	}
	students, err := a.events.ListScheduleStudents(c.UserContext(), id)
	if err != nil {
		return err
	}
	ready, err := a.events.CheckReadiness(c.UserContext(), id)
	if err != nil {
		return err
	}
	v := web.ScheduleDetailView{
		Schedule:  *scheduleViewFromService(sc),
		Readiness: web.ReadinessView{OK: ready.OK, Problems: ready.Problems},
		Token:     sc.Token,
	}
	if sc.TokenExpiresAt != nil {
		v.TokenExpiresAt = sc.TokenExpiresAt.Format("2006-01-02 15:04")
	}
	for _, p := range parts {
		v.Parts = append(v.Parts, web.SchedulePartView{
			BankID:   p.BankID.String(),
			BankName: p.BankName,
			Position: p.Position,
			Weight:   strconv.FormatFloat(p.Weight, 'f', -1, 64),
		})
	}
	for _, st := range students {
		v.Students = append(v.Students, web.RoomMemberView{
			StudentID:   st.StudentID.String(),
			ExamNo:      st.ExamNo,
			StudentName: st.StudentName,
		})
	}
	return renderHTML(c, web.ScheduleDetailPage(sess, groups, can, v, c.Query("err"), csrf))
}

func (a *App) renderScheduleForm(c *fiber.Ctx, s *web.ScheduleFormView, errMsg string) error {
	sess, groups, can, csrf, ok := a.masterCtx(c, "jadwal")
	if !ok {
		return nil
	}
	events, err := a.events.ListEvents(c.UserContext(), "")
	if err != nil {
		return err
	}
	eventOpts := make([]web.SelectOption, 0, len(events))
	for _, e := range events {
		eventOpts = append(eventOpts, web.SelectOption{Value: e.ID.String(), Label: e.Code + " - " + e.Name, Selected: e.ID.String() == s.EventID})
	}
	var sessionOpts []web.SelectOption
	var roomOpts []web.SelectOption
	if s.EventID != "" {
		if eid, perr := uuid.Parse(s.EventID); perr == nil {
			sessions, serr := a.events.ListSessions(c.UserContext(), eid)
			if serr != nil {
				return serr
			}
			for _, ss := range sessions {
				sessionOpts = append(sessionOpts, web.SelectOption{Value: ss.ID.String(), Label: ss.Name, Selected: ss.ID.String() == s.SessionID})
			}
			rooms, rerr := a.events.ListRooms(c.UserContext(), eid)
			if rerr != nil {
				return rerr
			}
			for _, rr := range rooms {
				roomOpts = append(roomOpts, web.SelectOption{Value: rr.ID.String(), Label: rr.Name, Selected: rr.ID.String() == s.RoomID})
			}
		}
	}
	grpList, err := a.master.Groups(c.UserContext())
	if err != nil {
		return err
	}
	groupOpts := make([]web.SelectOption, 0, len(grpList))
	for _, g := range grpList {
		groupOpts = append(groupOpts, web.SelectOption{Value: g.ID.String(), Label: g.Name, Selected: g.ID.String() == s.TargetGroupID})
	}
	banks, err := a.banks.List(c.UserContext(), service.BankFilter{})
	if err != nil {
		return err
	}
	selected := map[string]bool{}
	for _, p := range s.Parts {
		selected[p.BankID] = true
	}
	bankOpts := make([]web.SelectOption, 0, len(banks))
	for _, b := range banks {
		bankOpts = append(bankOpts, web.SelectOption{Value: b.ID.String(), Label: b.Code + " - " + b.Name, Selected: selected[b.ID.String()]})
	}
	return renderHTML(c, web.ScheduleFormPage(sess, groups, can, s, eventOpts, sessionOpts, roomOpts, groupOpts, bankOpts, errMsg, csrf))
}

func scheduleInputFrom(c *fiber.Ctx) service.ScheduleInput {
	duration, _ := strconv.ParseInt(c.FormValue("duration_min"), 10, 32)
	minSubmit, _ := strconv.ParseInt(c.FormValue("min_submit_min"), 10, 32)
	transition, _ := strconv.ParseInt(c.FormValue("transition_sec"), 10, 32)
	in := service.ScheduleInput{
		TransitionSec:    int32(transition), //nolint:gosec // dibatasi ParseInt 32 bit
		AllowVoid:        c.FormValue("allow_void") == "1",
		UseToken:         c.FormValue("use_token") == "1",
		EventID:          strings.TrimSpace(c.FormValue("event_id")),
		SessionID:        strings.TrimSpace(c.FormValue("session_id")),
		RoomID:           strings.TrimSpace(c.FormValue("room_id")),
		Name:             strings.TrimSpace(c.FormValue("name")),
		DurationMin:      int32(duration),  //nolint:gosec // dibatasi ParseInt 32 bit
		MinSubmitMin:     int32(minSubmit), //nolint:gosec // dibatasi ParseInt 32 bit
		ShuffleQuestions: c.FormValue("shuffle_questions") == "1",
		ShuffleOptions:   c.FormValue("shuffle_options") == "1",
		ShowResult:       c.FormValue("show_result") == "1",
		TargetGroupID:    strings.TrimSpace(c.FormValue("target_group_id")),
		IsActive:         c.FormValue("is_active") == "1",
	}
	for i, bankID := range c.Context().PostArgs().PeekMulti("bank_ids") {
		raw := strings.Trim(string(bankID), `"`)
		if raw == "" {
			continue
		}
		in.Parts = append(in.Parts, service.SchedulePartInput{
			BankID:   raw,
			Position: int32(i + 1), //nolint:gosec // jumlah bank terbatas
			Weight:   1,
		})
	}
	return in
}

func scheduleViewFrom(in service.ScheduleInput, id string) *web.ScheduleFormView {
	v := &web.ScheduleFormView{
		ID:               id,
		EventID:          in.EventID,
		SessionID:        in.SessionID,
		RoomID:           in.RoomID,
		Name:             in.Name,
		DurationMin:      in.DurationMin,
		MinSubmitMin:     in.MinSubmitMin,
		ShuffleQuestions: in.ShuffleQuestions,
		ShuffleOptions:   in.ShuffleOptions,
		ShowResult:       in.ShowResult,
		TargetGroupID:    in.TargetGroupID,
		IsActive:         in.IsActive,
		StudentIDs:       in.StudentIDs,
		TransitionSec:    in.TransitionSec,
		AllowVoid:        in.AllowVoid,
		UseToken:         in.UseToken,
	}
	for _, p := range in.Parts {
		v.Parts = append(v.Parts, web.SchedulePartView{
			BankID:   p.BankID,
			Position: p.Position,
			Weight:   strconv.FormatFloat(p.Weight, 'f', -1, 64),
		})
	}
	return v
}

func scheduleViewFromService(s *service.Schedule) *web.ScheduleFormView {
	v := &web.ScheduleFormView{
		ID:               s.ID.String(),
		EventID:          s.EventID.String(),
		Name:             s.Name,
		DurationMin:      s.DurationMin,
		MinSubmitMin:     s.MinSubmitMin,
		ShuffleQuestions: s.ShuffleQuestions,
		ShuffleOptions:   s.ShuffleOptions,
		ShowResult:       s.ShowResult,
		IsActive:         s.IsActive,
		TransitionSec:    s.TransitionSec,
		AllowVoid:        s.AllowVoid,
		UseToken:         s.UseToken,
	}
	if s.SessionID != nil {
		v.SessionID = s.SessionID.String()
	}
	if s.RoomID != nil {
		v.RoomID = s.RoomID.String()
	}
	if s.TargetGroupID != nil {
		v.TargetGroupID = s.TargetGroupID.String()
	}
	return v
}

func (a *App) scheduleNotFound(err error) error {
	if errors.Is(err, service.ErrNotFound) {
		return fiber.NewError(fiber.StatusNotFound, "jadwal tidak ditemukan")
	}
	return err
}
