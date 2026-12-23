package server

import (
	"errors"
	"fmt"
	"io"
	"nalar/internal/paths"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/a-h/templ"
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
	g.Get("/ruang/:id/anggota", authmw.RequirePerm("event.update"), a.handleRoomMembers)
	g.Post("/ruang/:id/anggota", authmw.RequirePerm("event.update"), a.handleRoomMemberAdd)
	g.Post("/ruang/:id/anggota/cek", authmw.RequirePerm("event.update"), a.handleRoomMemberCheck)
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
	g.Get("/ai-ringkasan", a.handleScheduleAISummary)
	g.Get("/:id", a.handleScheduleDetailRedirect)
	g.Get("/:id/edit", authmw.RequirePerm("jadwal.update"), a.handleScheduleEdit)
	g.Post("/:id/edit", authmw.RequirePerm("jadwal.update"), a.handleScheduleUpdate)
	g.Post("/hapus", authmw.RequirePerm("jadwal.delete"), a.handleScheduleDelete)
	g.Post("/hapus-semua", authmw.RequirePerm("jadwal.delete"), a.handleScheduleDeleteAll)
	g.Post("/transfer", authmw.RequirePerm("jadwal.update"), a.handleScheduleTransfer)
	g.Post("/buka-sesi", authmw.RequirePerm("jadwal.update"), a.handleScheduleOpenBulk)
	g.Post("/:id/sesi", authmw.RequirePerm("jadwal.update"), a.handleScheduleOpen)
	g.Post("/:id/duplikat", authmw.RequirePerm("jadwal.create"), a.handleScheduleDuplicate)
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
				"schedules": strconv.FormatInt(e.ScheduleCount, 10),
				"status":    status,
			},
			Badge: map[string]string{"status": status},
			Comps: map[string]templ.Component{
				"name": web.LinkCell(paths.Admin+"/event/"+e.ID.String(), e.Name),
			},
		})
	}
	total := len(rows)
	rows, page, per := pageTableRows(c, rows)
	cfg := web.TableConfig{
		Title:             "Event",
		Subtitle:          "Kegiatan ujian. Di dalamnya ada ruang dan jadwal.",
		BasePath:          paths.Admin + "/event",
		CreateURL:         paths.Admin + "/event/baru",
		CreatePerm:        "event.create",
		CreateForm:        web.EventFields("new", &web.EventFormView{IsActive: true}),
		CreateTitle:       "Tambah event",
		Columns:           eventColumns(),
		Rows:              rows,
		Actions:           eventActions(),
		Selectable:        can("event.delete"),
		BulkActions:       []web.TableAction{{Label: "Hapus", Method: "POST", Perm: "event.delete", Danger: true}},
		Query:             q,
		Page:              page,
		PerPage:           per,
		PerPageChoice:     true,
		Total:             int64(total),
		Flash:             c.Query("ok"),
		Error:             c.Query("err"),
		CSRF:              csrf,
		EmptyText:         "Belum ada event",
		EmptyHint:         "Tambah event dulu, lalu buat ruang dan jadwal di dalamnya.",
		SearchPlaceholder: "Cari kode atau nama",
	}
	return renderHTML(c, web.EventListPage(sess, groups, can, cfg))
}

func eventColumns() []web.TableColumn {
	return []web.TableColumn{
		{Key: "code", Label: "Kode", Mono: true, Nowrap: true, Wide: true},
		{Key: "name", Label: "Nama"},
		{Key: "period", Label: "Periode"},
		{Key: "rooms", Label: "Ruang", Align: "right", Wide: true},
		{Key: "schedules", Label: "Jadwal", Align: "right", Wide: true},
		{Key: "status", Label: "Status"},
	}
}

func eventActions() []web.TableAction {
	return []web.TableAction{
		{Label: "Ruang", Href: paths.Admin + "/event/{id}", Perm: "event.view"},
		{Label: "Ubah", Href: paths.Admin + "/event/{id}/edit", Perm: "event.update", Modal: true},
	}
}

func eventPeriod(e service.Event) string { return dateRange(e.StartsOn, e.EndsOn) }

// dateRange menulis rentang tanggal seringkas mungkin, mis. "21 sampai 24
// Desember 2026".
func dateRange(from, to *time.Time) string {
	switch {
	case from == nil && to == nil:
		return "Tanggal belum diisi"
	case from == nil:
		return "Sampai " + web.TanggalPanjangID(*to)
	case to == nil:
		return "Mulai " + web.TanggalPanjangID(*from)
	}
	end := web.TanggalPanjangID(*to)
	start := web.TanggalPanjangID(*from)
	if start == end {
		return end
	}
	if from.Year() == to.Year() {
		start = strings.TrimSuffix(start, " "+strconv.Itoa(from.Year()))
		if from.Month() == to.Month() {
			start = strconv.Itoa(from.Day())
		}
	}
	return start + " sampai " + end
}

func (a *App) handleEventNew(c *fiber.Ctx) error {
	return a.renderEventForm(c, &web.EventFormView{IsActive: true}, "")
}

func (a *App) handleEventCreate(c *fiber.Ctx) error {
	in := eventInputFrom(c)
	id, err := a.events.CreateEvent(c.UserContext(), in)
	if err != nil {
		if fromModal(c) {
			return modalFail(c, eventErrMsg(err))
		}
		return a.renderEventForm(c, eventViewFrom(in, ""), eventErrMsg(err))
	}
	a.audit(c, "event.create", id.String(), map[string]any{"code": in.Code})
	return createDone(c, paths.Admin+"/event?ok="+url.QueryEscape("Event ditambahkan"))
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
		if fromModal(c) {
			return modalFail(c, eventErrMsg(err))
		}
		return a.renderEventForm(c, eventViewFrom(in, id.String()), eventErrMsg(err))
	}
	a.audit(c, "event.update", id.String(), map[string]any{"code": in.Code})
	return editDone(c, paths.Admin+"/event", "Event diperbarui")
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
	schedules, err := a.events.ListSchedules(c.UserContext(), id.String())
	if err != nil {
		return err
	}
	withoutRoom, err := a.events.CountStudentsWithoutRoom(c.UserContext(), id)
	if err != nil {
		return err
	}
	v := web.EventDetailView{Event: *eventViewFromService(e), Period: eventPeriod(*e), Schedules: int64(len(schedules)), WithoutRoom: withoutRoom}
	for _, r := range rooms {
		v.Rooms = append(v.Rooms, web.RoomFormView{
			ID:          r.ID.String(),
			EventID:     r.EventID.String(),
			Name:        r.Name,
			Capacity:    r.Capacity,
			Location:    r.Location,
			MemberCount: r.MemberCount,
		})
	}
	v.Flash = c.Query("ok")
	return renderHTML(c, web.EventDetailPage(sess, groups, can, v, c.Query("err"), csrf))
}

// handleEventPrintCards mengalihkan alamat cetak kartu lama (tautan yang
// tersimpan di bookmark) ke menu Kartu ujian dengan saringan yang sama.
func (a *App) handleEventPrintCards(c *fiber.Ctx) error {
	return c.Redirect(paths.Admin+"/kartu?"+legacyPrintQuery(c).Encode(), fiber.StatusMovedPermanently)
}

// handleEventPrintAttendance mengalihkan alamat daftar hadir lama ke menu
// Administrasi; daftar hadir kini dicetak per jadwal, ruang, dan sesi.
func (a *App) handleEventPrintAttendance(c *fiber.Ctx) error {
	return c.Redirect(paths.Admin+"/administrasi?"+legacyPrintQuery(c).Encode(), fiber.StatusMovedPermanently)
}

// legacyPrintQuery menerjemahkan query cetak lama (?ruang=, ?sesi=) ke nama
// saringan menu baru.
func legacyPrintQuery(c *fiber.Ctx) url.Values {
	v := url.Values{}
	if id, err := uuid.Parse(c.Params("id")); err == nil {
		v.Set("event_id", id.String())
	}
	for from, to := range map[string]string{"ruang": "room_id", "sesi": "session_id", "major_id": "major_id", "group_id": "group_id"} {
		if s := uuidQuery(c, from); s != "" {
			v.Set(to, s)
		}
	}
	return v
}

func (a *App) handleRoomCreate(c *fiber.Ctx) error {
	eventID, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return fiber.NewError(fiber.StatusNotFound, "event tidak ditemukan")
	}
	back := paths.Admin + "/event/" + eventID.String()
	capacity, _ := strconv.ParseInt(c.FormValue("capacity"), 10, 32)
	if _, err := a.events.CreateRoom(c.UserContext(), eventID, c.FormValue("name"), int32(capacity), c.FormValue("location")); err != nil { //nolint:gosec // dibatasi ParseInt 32 bit
		if fromModal(c) {
			return modalFail(c, eventErrMsg(err))
		}
		return c.Redirect(back+"?err="+url.QueryEscape(eventErrMsg(err)), fiber.StatusSeeOther)
	}
	a.audit(c, "event.room.create", eventID.String(), nil)
	return createDone(c, back+"?ok="+url.QueryEscape("Ruang ditambahkan"))
}

func (a *App) handleRoomDelete(c *fiber.Ctx) error {
	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return fiber.NewError(fiber.StatusNotFound, "ruang tidak ditemukan")
	}
	back := paths.Admin + "/event"
	if room, rerr := a.events.GetRoom(c.UserContext(), id); rerr == nil {
		back += "/" + room.EventID.String()
	}
	if err := a.events.DeleteRooms(c.UserContext(), []uuid.UUID{id}); err != nil {
		return c.Redirect(back+"?err="+url.QueryEscape(eventErrMsg(err)), fiber.StatusSeeOther)
	}
	a.audit(c, "event.room.delete", id.String(), nil)
	return c.Redirect(back+"?ok="+url.QueryEscape("Ruang dihapus"), fiber.StatusSeeOther)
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
	back := paths.Admin + "/event/" + room.EventID.String()
	ids := collectIDs(c)
	if len(ids) == 0 {
		return c.Redirect(back+"?err="+url.QueryEscape("Tidak ada peserta yang dicentang, tidak ada yang ditambahkan."), fiber.StatusSeeOther)
	}
	res, err := a.events.AddRoomMembers(c.UserContext(), roomID, ids)
	if err != nil {
		return c.Redirect(back+"?err="+url.QueryEscape(eventErrMsg(err)), fiber.StatusSeeOther)
	}
	a.audit(c, "event.room.member.add", roomID.String(), map[string]any{"added": res.Added, "moved": res.Moved})
	return c.Redirect(back+"?ok="+url.QueryEscape(room.Name+": "+roomAddMessage(res)), fiber.StatusSeeOther)
}

// handleRoomMemberCheck mencocokkan nomor ujian tempelan dengan data peserta
// dan menandai yang sudah di ruang ini atau akan pindah dari ruang lain.
func (a *App) handleRoomMemberCheck(c *fiber.Ctx) error {
	roomID, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return fiber.NewError(fiber.StatusNotFound, "ruang tidak ditemukan")
	}
	if _, err := a.events.GetRoom(c.UserContext(), roomID); err != nil {
		return a.eventNotFound(err)
	}
	_, _, _, csrf, ok := a.masterCtx(c, "event")
	if !ok {
		return fiber.ErrUnauthorized
	}
	nos, dup := splitExamNos(c.FormValue("raw"))
	if len(nos) == 0 {
		return modalFail(c, "Tempel minimal satu nomor ujian.")
	}
	if len(nos) > maxPasteNos {
		return modalFail(c, "Maksimal "+strconv.Itoa(maxPasteNos)+" nomor ujian sekali tempel.")
	}
	found, err := a.students.BriefByExamNo(c.UserContext(), nos)
	if err != nil {
		return err
	}
	ids := make([]uuid.UUID, 0, len(found))
	for _, b := range found {
		ids = append(ids, b.ID)
	}
	here, from, err := a.events.RoomsOfStudents(c.UserContext(), roomID, ids)
	if err != nil {
		return err
	}
	v := buildMemberCheck(nos, found, here, from)
	v.Action, v.HereText, v.Duplicates = paths.Admin+"/event/ruang/"+roomID.String()+"/anggota", "sudah di ruang ini", dup
	c.Set(fiber.HeaderContentType, fiber.MIMETextHTMLCharsetUTF8)
	return renderHTML(c, web.MemberCheckPanel(v, csrf))
}

func roomAddMessage(res service.RoomAddResult) string {
	msg := "Peserta ditambahkan: " + strconv.Itoa(res.Added)
	if res.Moved > 0 {
		msg += " (" + strconv.Itoa(res.Moved) + " dipindah dari ruang lain)"
	}
	if len(res.Missing) > 0 {
		msg += ", tidak ditemukan: " + strings.Join(res.Missing, ", ")
	}
	return msg
}

// handleRoomMembers mengirim isi modal daftar peserta satu ruang. Dibuka
// langsung tanpa modal, alamat ini diarahkan ke detail event.
func (a *App) handleRoomMembers(c *fiber.Ctx) error {
	roomID, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return fiber.NewError(fiber.StatusNotFound, "ruang tidak ditemukan")
	}
	room, err := a.events.GetRoom(c.UserContext(), roomID)
	if err != nil {
		return a.eventNotFound(err)
	}
	if !fromModal(c) {
		return c.Redirect(paths.Admin+"/event/"+room.EventID.String(), fiber.StatusSeeOther)
	}
	_, _, _, csrf, ok := a.masterCtx(c, "event")
	if !ok {
		return fiber.ErrUnauthorized
	}
	rows, err := a.events.ListRoomMembers(c.UserContext(), roomID)
	if err != nil {
		return err
	}
	members := make([]web.RoomMemberView, 0, len(rows))
	for _, m := range rows {
		members = append(members, web.RoomMemberView{StudentID: m.StudentID.String(), ExamNo: m.ExamNo, StudentName: m.StudentName, MajorName: m.MajorName})
	}
	return modalForm(c, web.RoomMembersDialog(room.Name, roomID.String(), members, csrf))
}

func (a *App) handleRoomMemberRemove(c *fiber.Ctx) error {
	roomID, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return fiber.NewError(fiber.StatusNotFound, "ruang tidak ditemukan")
	}
	room, err := a.events.GetRoom(c.UserContext(), roomID)
	if err != nil {
		return a.eventNotFound(err)
	}
	back := paths.Admin + "/event/" + room.EventID.String()
	ids := collectIDs(c)
	if len(ids) == 0 {
		err = fmt.Errorf("%w: belum ada peserta yang dicentang", service.ErrValidation)
	} else {
		err = a.events.RemoveRoomMembers(c.UserContext(), roomID, ids)
	}
	if err != nil {
		if fromModal(c) {
			return modalFail(c, eventErrMsg(err))
		}
		return c.Redirect(back+"?err="+url.QueryEscape(eventErrMsg(err)), fiber.StatusSeeOther)
	}
	a.audit(c, "event.room.member.remove", roomID.String(), map[string]any{"count": len(ids)})
	return editDone(c, back, strconv.Itoa(len(ids))+" peserta dikeluarkan dari "+room.Name)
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
	res, aerr := a.events.AddRoomMembersByExamNo(c.UserContext(), roomID, examNos)
	if aerr != nil {
		return c.Redirect(paths.Admin+"/event/"+room.EventID.String()+"?err="+url.QueryEscape(eventErrMsg(aerr)), fiber.StatusSeeOther)
	}
	a.audit(c, "event.room.member.upload", roomID.String(), map[string]any{"added": res.Added, "moved": res.Moved, "missing": len(res.Missing)})
	return c.Redirect(paths.Admin+"/event/"+room.EventID.String()+"?ok="+url.QueryEscape(roomAddMessage(res)), fiber.StatusSeeOther)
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
	if fromModal(c) {
		return modalForm(c, web.EventEditDialog(e, csrf))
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
		return validationMsg(err)
	default:
		return "Gagal menyimpan data"
	}
}

// upperFirst membuat huruf pertama pesan menjadi kapital (pesan validasi
// service ditulis huruf kecil).
func upperFirst(s string) string {
	r, n := utf8.DecodeRuneInString(s)
	if n == 0 {
		return s
	}
	return string(unicode.ToUpper(r)) + s[n:]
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
	schedules := all[:0]
	for _, s := range all {
		if q != "" && !strings.Contains(strings.ToLower(s.Name), q) {
			continue
		}
		if status == "dibuka" && !s.IsActive || status == "tertutup" && s.IsActive {
			continue
		}
		if date != "" && (s.ExamDate == nil || s.ExamDate.Format("2006-01-02") != date) {
			continue
		}
		schedules = append(schedules, s)
	}
	// Sesi master untuk menu Sesi di tiap baris dan aksi massal.
	sessOpts := a.sessionOptions(c, "")
	canOpen := can("jadwal.update")
	rows := make([]web.TableRow, 0, len(schedules))
	for _, s := range schedules {
		open := ""
		if s.OpenSessionID != nil {
			open = s.OpenSessionID.String()
		}
		rows = append(rows, web.TableRow{
			ID: s.ID.String(),
			Cells: map[string]string{
				"name":     s.Name,
				"room":     scheduleRoomName(s),
				"duration": strconv.FormatInt(int64(s.DurationMin), 10) + " menit",
			},
			Comps: map[string]templ.Component{
				"when":    web.ScheduleWhenCell(scheduleDate(s), strings.ReplaceAll(s.StartTime, ":", ".")),
				"session": web.ScheduleSessionMenu(s.ID.String(), open, s.SessionName, sessOpts, canOpen),
				"name":    web.ScheduleNameCell(s.Name, scheduleBank(s)+", "+s.EventName, scheduleRetakeBadge(s)),
			},
		})
	}
	total := len(rows)
	rows, page, per := pageTableRows(c, rows)
	bulk := web.ScheduleBulkView{CSRF: csrf, EventFilter: eventID, Total: len(all), Back: c.OriginalURL(), Sessions: sessOpts}
	events, _ := a.events.ListEvents(c.UserContext(), "")
	for _, e := range events {
		if e.ID.String() == eventID {
			bulk.EventLabel = e.Name
		}
		bulk.Targets = append(bulk.Targets, web.SelectOption{Value: e.ID.String(), Label: e.Name})
	}
	cfg := web.TableConfig{
		Title:             "Jadwal",
		BasePath:          paths.Admin + "/jadwal",
		CreateURL:         paths.Admin + "/jadwal/baru",
		CreatePerm:        "jadwal.create",
		CreateTitle:       "Tambah jadwal",
		Columns:           scheduleColumns(),
		Rows:              rows,
		Actions:           scheduleActions(),
		Selectable:        can("jadwal.delete") || canOpen,
		BulkActions:       []web.TableAction{{Label: "Hapus", Method: "POST", Perm: "jadwal.delete", Danger: true}},
		Query:             c.Query("q"),
		Page:              page,
		PerPage:           per,
		PerPageChoice:     true,
		Total:             int64(total),
		Flash:             c.Query("ok"),
		Error:             c.Query("err"),
		CSRF:              csrf,
		EmptyText:         "Belum ada jadwal",
		EmptyHint:         "Siapkan event, group, dan bank soal dulu, lalu tambah jadwal.",
		SearchPlaceholder: "Cari jadwal",
		Filters: []web.TableFilter{
			{Name: "event_id", Label: "event", Value: eventID, Options: a.eventFilterOpts(c)},
			{Name: "status", Label: "sesi", Value: status, Options: []web.SelectOption{{Value: "dibuka", Label: "Dibuka"}, {Value: "tertutup", Label: "Tertutup"}}},
			{Name: "tanggal", Label: "Tanggal", Type: "date", Value: date},
		},
	}
	if canOpen {
		cfg.BulkExtra = web.ScheduleBulkActions(bulk)
	}
	if can("jadwal.delete") {
		cfg.HeadExtra = web.ScheduleMoreMenu(bulk)
	}
	return renderHTML(c, web.ScheduleListPage(sess, groups, can, cfg, bulk))
}

func scheduleColumns() []web.TableColumn {
	return []web.TableColumn{
		{Key: "when", Label: "Waktu", Nowrap: true},
		{Key: "name", Label: "Jadwal"},
		{Key: "room", Label: "Ruang", Wide: true},
		{Key: "duration", Label: "Durasi", Nowrap: true, Wide: true},
		{Key: "session", Label: "Sesi dibuka"},
	}
}

// scheduleRetakeBadge adalah badge ulang otomatis di daftar jadwal.
func scheduleRetakeBadge(s service.Schedule) string {
	if !s.RetakeEnabled {
		return ""
	}
	return "Ulang, KKM " + fmtScore(s.KKM)
}

// scheduleBank menulis kode bank soal jadwal. Jadwal lama bisa punya lebih
// dari satu bank; yang tampil bank pertama beserta jumlah sisanya.
func scheduleBank(s service.Schedule) string {
	if s.BankCode == "" {
		return "Tanpa bank soal"
	}
	if s.PartCount > 1 {
		return s.BankCode + " +" + strconv.FormatInt(s.PartCount-1, 10)
	}
	return s.BankCode
}

// scheduleDate menulis tanggal ujian, mis. "Sel 22 Des". Tahun ditulis bila
// bukan tahun berjalan.
func scheduleDate(s service.Schedule) string {
	if s.ExamDate == nil {
		return "Tanpa tanggal"
	}
	out := indoDay(s.ExamDate.Weekday()) + " " + strconv.Itoa(s.ExamDate.Day()) + " " + indoMonth(s.ExamDate.Month())
	if s.ExamDate.Year() != time.Now().Year() {
		out += " " + strconv.Itoa(s.ExamDate.Year())
	}
	return out
}

func indoDay(d time.Weekday) string {
	return [...]string{"Min", "Sen", "Sel", "Rab", "Kam", "Jum", "Sab"}[d]
}

func indoMonth(m time.Month) string {
	return [...]string{"Jan", "Feb", "Mar", "Apr", "Mei", "Jun", "Jul", "Agu", "Sep", "Okt", "Nov", "Des"}[m-1]
}

func scheduleActions() []web.TableAction {
	return []web.TableAction{
		{Label: "Ubah", Href: paths.Admin + "/jadwal/{id}/edit", Perm: "jadwal.update"},
		{Label: "Duplikat", Href: paths.Admin + "/jadwal/{id}/duplikat", Method: "POST", Perm: "jadwal.create"},
	}
}

func scheduleRoomName(s service.Schedule) string {
	if s.RoomName == "" {
		return "Semua ruang"
	}
	return s.RoomName
}

func (a *App) handleScheduleNew(c *fiber.Ctx) error {
	v := &web.ScheduleFormView{EventID: c.Query("event_id"), StartTime: "07:30", DurationMin: 90, UseToken: true, AllowVoid: true}
	// Event diganti di form baru: ui.js (data-nav-keep) membawa isian yang
	// sudah ada lewat query keep=1. Ruang dikosongkan karena milik event lama.
	if c.Query("keep") == "1" {
		v = scheduleViewFrom(scheduleInputFrom(c), "")
		v.RoomID = ""
	}
	return a.renderScheduleForm(c, v, "")
}

func (a *App) handleScheduleCreate(c *fiber.Ctx) error {
	in := scheduleInputFrom(c)
	id, err := a.events.CreateSchedule(c.UserContext(), in)
	if err != nil {
		a.log.Error("schedule create", "err", err)
		return a.renderScheduleForm(c, scheduleViewFrom(in, ""), eventErrMsg(err))
	}
	a.audit(c, "jadwal.create", id.String(), map[string]any{"name": in.Name})
	return c.Redirect(paths.Admin+"/jadwal?ok="+url.QueryEscape("Jadwal ditambahkan dalam keadaan Tertutup. Buka sesinya dari kolom Sesi saat ujian dimulai."), fiber.StatusSeeOther)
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
	if len(parts) > 0 {
		v.BankID = parts[0].BankID.String()
	}
	v.PartBanks = partBankCodes(parts)
	grps, err := a.events.ListScheduleGroups(c.UserContext(), id)
	if err != nil {
		return err
	}
	for _, g := range grps {
		v.GroupIDs = append(v.GroupIDs, g.ID.String())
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
		v := scheduleViewFrom(in, id.String())
		if parts, perr := a.events.ListParts(c.UserContext(), id); perr == nil {
			v.PartBanks = partBankCodes(parts)
		}
		return a.renderScheduleForm(c, v, eventErrMsg(err))
	}
	// Paket soal tersimpan di Redis sampai 6 jam; bank atau pengaturan jadwal
	// yang berubah harus langsung dipakai.
	a.invalidateSchedulePaket(c, id)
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
	evRaw, _, _ := strings.Cut(c.FormValue("target"), "|")
	eventID, err := uuid.Parse(evRaw)
	if err != nil {
		return c.Redirect(paths.Admin+"/jadwal?err="+url.QueryEscape("Event tujuan tidak valid"), fiber.StatusSeeOther)
	}
	n, err := a.events.TransferSchedules(c.UserContext(), ids, eventID)
	if err != nil {
		return c.Redirect(paths.Admin+"/jadwal?err="+url.QueryEscape(eventErrMsg(err)), fiber.StatusSeeOther)
	}
	a.invalidateSchedulePaket(c, ids...)
	a.audit(c, "jadwal.transfer", eventID.String(), map[string]any{"count": n})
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

// handleScheduleDetailRedirect mengarahkan alamat detail jadwal lama ke form
// Ubah jadwal (halaman detail dihapus 2026-12-03).
func (a *App) handleScheduleDetailRedirect(c *fiber.Ctx) error {
	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return fiber.NewError(fiber.StatusNotFound, "jadwal tidak ditemukan")
	}
	return c.Redirect(paths.Admin+"/jadwal/"+id.String()+"/edit", fiber.StatusMovedPermanently)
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
	if st, aerr := a.ai.Settings(c.UserContext()); aerr == nil {
		s.AIEnabled = st.Enabled
	}
	// Ruang mengikuti event yang terpilih; form baru tanpa event memakai event
	// pertama (yang tampil terpilih di dropdown).
	if s.EventID == "" && len(events) > 0 {
		s.EventID = events[0].ID.String()
	}
	eventOpts := make([]web.SelectOption, 0, len(events))
	for _, e := range events {
		eventOpts = append(eventOpts, web.SelectOption{Value: e.ID.String(), Label: e.Code + " - " + e.Name, Selected: e.ID.String() == s.EventID})
		if e.ID.String() == s.EventID {
			s.EventStartsOn, s.EventEndsOn = dateInput(e.StartsOn), dateInput(e.EndsOn)
			s.EventName = e.Name
			if e.StartsOn != nil && e.EndsOn != nil {
				s.EventPeriod = eventPeriod(e)
			}
		}
	}
	var roomOpts []web.SelectOption
	if s.EventID != "" {
		if eid, perr := uuid.Parse(s.EventID); perr == nil {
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
	picked := make(map[string]bool, len(s.GroupIDs))
	for _, id := range s.GroupIDs {
		picked[id] = true
	}
	groupOpts := make([]web.GroupPick, 0, len(grpList))
	for _, g := range grpList {
		groupOpts = append(groupOpts, web.GroupPick{ID: g.ID.String(), Name: g.Name, Members: g.MemberCount, Selected: picked[g.ID.String()]})
	}
	banks, err := a.banks.List(c.UserContext(), service.BankFilter{})
	if err != nil {
		return err
	}
	bankOpts := make([]web.SelectOption, 0, len(banks))
	for _, b := range banks {
		bankOpts = append(bankOpts, web.SelectOption{Value: b.ID.String(), Label: b.Code + " - " + b.Name, Selected: b.ID.String() == s.BankID})
	}
	return renderHTML(c, web.ScheduleFormPage(sess, groups, can, s, eventOpts, roomOpts, groupOpts, bankOpts, errMsg, csrf))
}

// invalidateSchedulePaket menghapus cache paket soal jadwal yang berubah.
func (a *App) invalidateSchedulePaket(c *fiber.Ctx, ids ...uuid.UUID) {
	if err := a.exams.InvalidatePaket(c.UserContext(), ids...); err != nil {
		a.log.Warn("invalidasi paket jadwal gagal", "err", err)
	}
}

// partBankCodes mengembalikan kode bank jadwal yang memakai lebih dari satu
// bank (jadwal lama), untuk catatan di form Ubah jadwal.
func partBankCodes(parts []service.SchedulePart) []string {
	if len(parts) < 2 {
		return nil
	}
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		out = append(out, p.BankCode)
	}
	return out
}

// dateInput menulis tanggal untuk input type=date (kosong bila nil).
func dateInput(t *time.Time) string {
	if t == nil {
		return ""
	}
	return t.Format("2006-01-02")
}

func scheduleInputFrom(c *fiber.Ctx) service.ScheduleInput {
	duration, _ := strconv.ParseInt(c.FormValue("duration_min"), 10, 32)
	minSubmit, _ := strconv.ParseInt(c.FormValue("min_submit_min"), 10, 32)
	transition, _ := strconv.ParseInt(c.FormValue("transition_sec"), 10, 32)
	in := service.ScheduleInput{
		AllowVoid:        c.FormValue("allow_void") == "1",
		UseToken:         c.FormValue("use_token") == "1",
		EventID:          strings.TrimSpace(c.FormValue("event_id")),
		ExamDate:         strings.TrimSpace(c.FormValue("exam_date")),
		StartTime:        strings.TrimSpace(c.FormValue("start_time")),
		BankID:           strings.TrimSpace(c.FormValue("bank_id")),
		RoomID:           strings.TrimSpace(c.FormValue("room_id")),
		Name:             strings.TrimSpace(c.FormValue("name")),
		DurationMin:      int32(duration),  //nolint:gosec // dibatasi ParseInt 32 bit
		MinSubmitMin:     int32(minSubmit), //nolint:gosec // dibatasi ParseInt 32 bit
		ShuffleQuestions: c.FormValue("shuffle_questions") == "1",
		ShuffleOptions:   c.FormValue("shuffle_options") == "1",
		ShowResult:       c.FormValue("show_result") == "1",
		TransitionSec:    int32(transition), //nolint:gosec // dibatasi ParseInt 32 bit
		RetakeEnabled:    c.FormValue("retake_enabled") == "1",
		KKM:              strings.TrimSpace(c.FormValue("kkm")),
		AIGrading:        c.FormValue("ai_grading") == "1",
	}
	if v, err := strconv.ParseInt(strings.TrimSpace(c.FormValue("max_retakes")), 10, 32); err == nil {
		in.MaxRetakes = int32(v)
	}
	args := c.Context().PostArgs()
	if c.Method() == fiber.MethodGet {
		args = c.Context().QueryArgs() // form baru yang dimuat ulang (keep=1)
	}
	for _, raw := range args.PeekMulti("group_ids") {
		if id := strings.TrimSpace(string(raw)); id != "" {
			in.GroupIDs = append(in.GroupIDs, id)
		}
	}
	return in
}

func scheduleViewFrom(in service.ScheduleInput, id string) *web.ScheduleFormView {
	v := &web.ScheduleFormView{
		ID:               id,
		EventID:          in.EventID,
		ExamDate:         in.ExamDate,
		StartTime:        in.StartTime,
		BankID:           in.BankID,
		GroupIDs:         in.GroupIDs,
		RoomID:           in.RoomID,
		Name:             in.Name,
		DurationMin:      in.DurationMin,
		MinSubmitMin:     in.MinSubmitMin,
		ShuffleQuestions: in.ShuffleQuestions,
		ShuffleOptions:   in.ShuffleOptions,
		ShowResult:       in.ShowResult,
		AllowVoid:        in.AllowVoid,
		UseToken:         in.UseToken,
		TransitionSec:    in.TransitionSec,
		RetakeEnabled:    in.RetakeEnabled,
		KKM:              in.KKM,
		MaxRetakes:       in.MaxRetakes,
		AIGrading:        in.AIGrading,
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
		AllowVoid:        s.AllowVoid,
		UseToken:         s.UseToken,
		ExamDate:         dateInput(s.ExamDate),
		StartTime:        s.StartTime,
		EventName:        s.EventName,
		SessionName:      s.SessionName,
		TransitionSec:    s.TransitionSec,
		RetakeEnabled:    s.RetakeEnabled,
		MaxRetakes:       s.MaxRetakes,
		AIGrading:        s.AIGrading,
	}
	if s.RetakeEnabled || s.KKM > 0 {
		v.KKM = strconv.FormatFloat(s.KKM, 'f', -1, 64)
	}
	if s.RoomID != nil {
		v.RoomID = s.RoomID.String()
	}
	return v
}

// handleScheduleAISummary menghitung soal Uraian dan Setuju/Tidak bank
// terpilih di form jadwal, dan berapa yang tetap dikoreksi guru.
func (a *App) handleScheduleAISummary(c *fiber.Ctx) error {
	id, err := uuid.Parse(c.Query("bank_id"))
	if err != nil {
		return apiErr(c, fiber.StatusBadRequest, "BAD_REQUEST", "Bank soal tidak valid")
	}
	ctx := c.UserContext()
	sum, err := a.ai.QuestionSummary(ctx, []uuid.UUID{id})
	if err != nil {
		return apiErr(c, fiber.StatusInternalServerError, "SERVER", "Gagal menghitung soal")
	}
	st, err := a.ai.Settings(ctx)
	if err != nil {
		return apiErr(c, fiber.StatusInternalServerError, "SERVER", "Gagal memuat Koreksi AI")
	}
	return apiOK(c, fiber.Map{"summary": sum, "vision": st.Vision})
}

func (a *App) scheduleNotFound(err error) error {
	if errors.Is(err, service.ErrNotFound) {
		return fiber.NewError(fiber.StatusNotFound, "jadwal tidak ditemukan")
	}
	return err
}
