package server

import (
	"net/url"
	"strings"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"

	"nalar/internal/http/authmw"
	"nalar/internal/paths"
	"nalar/internal/service"
	"nalar/internal/web"
)

// registerKartuRoutes mendaftarkan menu Pelaksanaan > Kartu ujian.
func (a *App) registerKartuRoutes(admin fiber.Router) {
	g := admin.Group("/kartu", authmw.RequirePerm("kartu.view"))
	g.Get("/", a.handleKartuList)
	// Foto lewat izin kartu: Operator mencetak kartu tanpa izin menu Peserta.
	g.Get("/foto/:id", a.handleStudentPhoto)
	g.Get("/cetak", authmw.RequirePerm("kartu.print"), a.handleKartuPrint)
	g.Post("/cetak", authmw.RequirePerm("kartu.print"), a.handleKartuPrint)
	g.Post("/cetak-password", authmw.RequirePerm("kartu.print"), authmw.RequirePerm("peserta.regenerate"), a.handleKartuPrintPassword)
}

// pickEvent memilih event dari ?event_id. Bila kosong atau tidak dikenal:
// event aktif pertama (daftar urut tanggal mulai terbaru), lalu event pertama.
func pickEvent(c *fiber.Ctx, events []service.Event) *service.Event {
	want := c.Query("event_id")
	for i := range events {
		if events[i].ID.String() == want {
			return &events[i]
		}
	}
	for i := range events {
		if events[i].IsActive {
			return &events[i]
		}
	}
	if len(events) > 0 {
		return &events[0]
	}
	return nil
}

// roomInEvent mengembalikan ruang dari query bila milik event, selain itu
// uuid.Nil (saringan ruang dari event lain diabaikan setelah event diganti).
func roomInEvent(raw string, rooms []service.Room) uuid.UUID {
	for _, r := range rooms {
		if r.ID.String() == raw {
			return r.ID
		}
	}
	return uuid.Nil
}

func eventOpts(events []service.Event) []web.SelectOption {
	out := make([]web.SelectOption, 0, len(events))
	for _, e := range events {
		out = append(out, web.SelectOption{Value: e.ID.String(), Label: e.Name})
	}
	return out
}

func roomOpts(rooms []service.Room) []web.SelectOption {
	out := make([]web.SelectOption, 0, len(rooms))
	for _, r := range rooms {
		out = append(out, web.SelectOption{Value: r.ID.String(), Label: r.Name})
	}
	return out
}

// kartuFilter adalah saringan halaman Kartu ujian yang sudah diperiksa.
type kartuFilter struct {
	Event     *service.Event
	Rooms     []service.Room
	RoomID    uuid.UUID
	SessionID uuid.UUID
}

// query menyusun ulang query saringan untuk tautan cetak.
func (f kartuFilter) query(c *fiber.Ctx) url.Values {
	v := url.Values{}
	v.Set("event_id", f.Event.ID.String())
	if f.RoomID != uuid.Nil {
		v.Set("room_id", f.RoomID.String())
	}
	if f.SessionID != uuid.Nil {
		v.Set("session_id", f.SessionID.String())
	}
	for _, k := range []string{"major_id", "group_id"} {
		if s := uuidQuery(c, k); s != "" {
			v.Set(k, s)
		}
	}
	if q := strings.TrimSpace(c.Query("q")); q != "" {
		v.Set("q", q)
	}
	return v
}

// kartuFilterFrom membaca saringan event, ruang, dan sesi. Event nil berarti
// belum ada event sama sekali.
func (a *App) kartuFilterFrom(c *fiber.Ctx) (kartuFilter, []service.Event, error) {
	events, err := a.events.ListEvents(c.UserContext(), "")
	if err != nil {
		return kartuFilter{}, nil, err
	}
	f := kartuFilter{Event: pickEvent(c, events)}
	if f.Event == nil {
		return f, events, nil
	}
	if f.Rooms, err = a.events.ListRooms(c.UserContext(), f.Event.ID); err != nil {
		return f, events, err
	}
	f.RoomID = roomInEvent(c.Query("room_id"), f.Rooms)
	f.SessionID = queryUUID(c, "session_id")
	return f, events, nil
}

// kartuParticipants mengambil peserta event sesuai saringan halaman (ruang,
// sesi, jurusan, group, pencarian no ujian/nama).
func (a *App) kartuParticipants(c *fiber.Ctx, f kartuFilter) ([]service.Participant, error) {
	parts, err := a.events.ListParticipants(c.UserContext(), f.Event.ID, f.RoomID, f.SessionID)
	if err != nil {
		return nil, err
	}
	sf := service.StudentFilter{MajorID: uuidQuery(c, "major_id"), GroupID: uuidQuery(c, "group_id")}
	var set map[uuid.UUID]bool
	if !sf.IsEmpty() {
		if set, err = a.students.IDSet(c.UserContext(), sf); err != nil {
			return nil, err
		}
	}
	q := strings.ToLower(strings.TrimSpace(c.Query("q")))
	out := parts[:0]
	for _, p := range parts {
		if set != nil && !set[p.StudentID] {
			continue
		}
		if q != "" && !strings.Contains(strings.ToLower(p.ExamNo), q) && !strings.Contains(strings.ToLower(p.StudentName), q) {
			continue
		}
		out = append(out, p)
	}
	return out, nil
}

func (a *App) handleKartuList(c *fiber.Ctx) error {
	view, groups, can, csrf, ok := a.masterCtx(c, "kartu")
	if !ok {
		return fiber.ErrUnauthorized
	}
	f, events, err := a.kartuFilterFrom(c)
	if err != nil {
		return err
	}
	page := max(c.QueryInt("page", 1), 1)
	perPage := web.ParsePerPage(c.Query("per"), 25)
	cfg := web.TableConfig{
		Title:    "Kartu ujian",
		BasePath: paths.Admin + "/kartu",
		Columns: []web.TableColumn{
			{Key: "exam_no", Label: "No ujian", Mono: true, Nowrap: true},
			{Key: "name", Label: "Nama"},
			{Key: "major", Label: "Jurusan"},
			{Key: "room", Label: "Ruang", Nowrap: true},
			{Key: "session", Label: "Sesi", Nowrap: true},
			{Key: "photo", Label: "Foto", Align: "center"},
		},
		Selectable:        true,
		Query:             c.Query("q"),
		Page:              page,
		PerPage:           perPage,
		PerPageChoice:     true,
		CSRF:              csrf,
		SearchPlaceholder: "Cari no ujian atau nama",
		Error:             c.Query("err"),
	}
	if f.Event == nil {
		cfg.EmptyText = "Belum ada event. Buat event dan ruangnya lewat menu Pelaksanaan > Event."
		return renderHTML(c, web.KartuPage(view, groups, can, cfg))
	}
	parts, err := a.kartuParticipants(c, f)
	if err != nil {
		return err
	}
	eventID := f.Event.ID.String()
	cfg.Filters = []web.TableFilter{
		{Name: "event_id", Label: "event", Value: eventID, Options: eventOpts(events), Required: true},
		{Name: "room_id", Label: "ruang", Value: uuidString(f.RoomID), Options: roomOpts(f.Rooms)},
		{Name: "session_id", Label: "sesi", Value: uuidString(f.SessionID), Options: a.sessionFilterOpts(c)},
		{Name: "major_id", Label: "jurusan", Value: uuidQuery(c, "major_id"), Options: a.majorFilterOpts(c)},
		{Name: "group_id", Label: "group", Value: uuidQuery(c, "group_id"), Options: a.groupFilterOpts(c)},
	}
	if len(f.Rooms) == 0 {
		cfg.EmptyText = "Event ini belum punya ruang. Tambahkan ruang dan pesertanya di detail event."
	} else {
		cfg.EmptyText = "Tidak ada peserta yang cocok dengan saringan."
	}
	cfg.Total = int64(len(parts))
	noPhoto := 0
	for _, p := range parts {
		if p.PhotoPath == "" {
			noPhoto++
		}
	}
	start := min((page-1)*perPage, len(parts))
	end := min(start+perPage, len(parts))
	for _, p := range parts[start:end] {
		photo := "Ada"
		if p.PhotoPath == "" {
			photo = "Belum"
		}
		cfg.Rows = append(cfg.Rows, web.TableRow{
			ID: p.StudentID.String(),
			Cells: map[string]string{
				"exam_no": p.ExamNo, "name": p.StudentName, "major": p.MajorName,
				"room": p.RoomName, "session": p.SessionName, "photo": photo,
			},
			Badge: map[string]string{"photo": photoBadge(p.PhotoPath)},
		})
	}
	printURL := paths.Admin + "/kartu/cetak"
	cfg.Menus = []web.TableMenu{{
		Label: "Cetak kartu", Icon: "printer", Perm: "kartu.print",
		Items: []web.TableMenuItem{
			{Label: "Semua hasil saringan", Icon: "users", Href: printURL + "?" + f.query(c).Encode(), NewTab: true},
			{Label: "Peserta terpilih", Icon: "check", Href: printURL + "?event_id=" + eventID, Selected: true, NewTab: true},
			{Label: "Peserta terpilih dengan password baru", Icon: "key", Perm: "peserta.regenerate",
				Href: paths.Admin + "/kartu/cetak-password?event_id=" + eventID, Selected: true,
				Confirm: "Buat password baru untuk peserta terpilih lalu cetak kartunya? Password lama dan kartu yang sudah dicetak tidak berlaku lagi."},
		},
	}}
	withoutRoom, err := a.events.CountStudentsWithoutRoom(c.UserContext(), f.Event.ID)
	if err != nil {
		return err
	}
	if withoutRoom > 0 || noPhoto > 0 {
		cfg.Notice = web.KartuNoticeText(web.KartuNotice{EventID: eventID, WithoutRoom: withoutRoom, WithoutPhoto: noPhoto}, can)
	}
	return renderHTML(c, web.KartuPage(view, groups, can, cfg))
}

func uuidString(id uuid.UUID) string {
	if id == uuid.Nil {
		return ""
	}
	return id.String()
}

// kartuSheet menyiapkan data lembar kartu tanpa daftar kartu.
func (a *App) kartuSheet(c *fiber.Ctx, ev *service.Event) web.PrintCards {
	p := web.PrintCards{
		School:    a.printSchool(c),
		EventName: ev.Name,
		LoginHost: c.Hostname(),
		Back:      paths.Admin + "/kartu?event_id=" + ev.ID.String(),
	}
	if a.settings != nil {
		ctx := c.UserContext()
		p.HeadTitle, _ = a.settings.Get(ctx, "school.head_title")
		p.HeadName, _ = a.settings.Get(ctx, "school.head_name")
		p.HeadNIP, _ = a.settings.Get(ctx, "school.head_nip")
	}
	if strings.TrimSpace(p.HeadTitle) == "" {
		p.HeadTitle = "Kepala Sekolah"
	}
	return p
}

func printCard(p service.Participant) web.PrintCard {
	pc := web.PrintCard{
		ExamNo:      p.ExamNo,
		StudentName: p.StudentName,
		MajorName:   p.MajorName,
		RoomName:    p.RoomName,
		SessionName: p.SessionName,
	}
	if p.PhotoPath != "" {
		pc.PhotoURL = paths.Admin + "/kartu/foto/" + p.StudentID.String()
	}
	return pc
}

// handleKartuPrint mencetak kartu: peserta terpilih (POST ids) atau semua
// hasil saringan (GET dengan query saringan halaman Kartu ujian).
func (a *App) handleKartuPrint(c *fiber.Ctx) error {
	f, _, err := a.kartuFilterFrom(c)
	if err != nil {
		return err
	}
	if f.Event == nil {
		return fiber.NewError(fiber.StatusNotFound, "event tidak ditemukan")
	}
	p := a.kartuSheet(c, f.Event)
	var parts []service.Participant
	if c.Method() == fiber.MethodPost {
		parts, err = a.selectedParticipants(c, f.Event.ID, collectIDs(c))
	} else {
		parts, err = a.kartuParticipants(c, f)
	}
	if err != nil {
		return err
	}
	for _, pt := range parts {
		p.Cards = append(p.Cards, printCard(pt))
	}
	a.audit(c, "kartu.print", f.Event.ID.String(), map[string]any{"count": len(p.Cards)})
	return renderHTML(c, web.PrintCardsPage(p))
}

// selectedParticipants mengambil peserta event yang dipilih, urut seperti
// daftar ruang. ID yang bukan peserta ruang event ini diabaikan.
func (a *App) selectedParticipants(c *fiber.Ctx, eventID uuid.UUID, ids []uuid.UUID) ([]service.Participant, error) {
	all, err := a.events.ListParticipants(c.UserContext(), eventID, uuid.Nil, uuid.Nil)
	if err != nil {
		return nil, err
	}
	want := make(map[uuid.UUID]bool, len(ids))
	for _, id := range ids {
		want[id] = true
	}
	out := all[:0]
	for _, p := range all {
		if want[p.StudentID] {
			out = append(out, p)
		}
	}
	return out, nil
}

// handleKartuPrintPassword membuat password baru untuk peserta terpilih lalu
// mencetak kartunya beserta password itu. Password tidak tersimpan dalam
// bentuk terbaca, jadi lembar ini satu-satunya salinan; halaman tidak boleh
// disimpan di cache.
func (a *App) handleKartuPrintPassword(c *fiber.Ctx) error {
	f, _, err := a.kartuFilterFrom(c)
	if err != nil {
		return err
	}
	if f.Event == nil {
		return fiber.NewError(fiber.StatusNotFound, "event tidak ditemukan")
	}
	parts, err := a.selectedParticipants(c, f.Event.ID, collectIDs(c))
	if err != nil {
		return err
	}
	back := paths.Admin + "/kartu?event_id=" + f.Event.ID.String()
	if len(parts) == 0 {
		return c.Redirect(back+"&err="+url.QueryEscape("Pilih peserta yang kartunya mau dicetak dengan password baru."), fiber.StatusSeeOther)
	}
	ids := make([]uuid.UUID, 0, len(parts))
	for _, p := range parts {
		ids = append(ids, p.StudentID)
	}
	creds, err := a.students.RegeneratePasswords(c.UserContext(), ids)
	if err != nil {
		return err
	}
	pass := make(map[string]string, len(creds))
	for _, cr := range creds {
		pass[cr.ExamNo] = cr.Password
	}
	a.audit(c, "student.regenerate_password", f.Event.ID.String(), map[string]any{"count": len(creds), "source": "kartu"})
	p := a.kartuSheet(c, f.Event)
	p.WithPassword = true
	for _, pt := range parts {
		card := printCard(pt)
		card.Password = pass[pt.ExamNo]
		p.Cards = append(p.Cards, card)
	}
	c.Set(fiber.HeaderCacheControl, "no-store")
	return renderHTML(c, web.PrintCardsPage(p))
}

func photoBadge(path string) string {
	if path == "" {
		return "badge-off"
	}
	return "badge-ok"
}
