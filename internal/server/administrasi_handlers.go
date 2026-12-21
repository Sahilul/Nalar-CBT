package server

import (
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/a-h/templ"
	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"

	"nalar/internal/http/authmw"
	"nalar/internal/paths"
	"nalar/internal/service"
	"nalar/internal/web"
)

// registerAdministrasiRoutes mendaftarkan menu Pelaksanaan > Administrasi:
// berita acara dan daftar hadir per jadwal, ruang, dan sesi.
func (a *App) registerAdministrasiRoutes(admin fiber.Router) {
	g := admin.Group("/administrasi", authmw.RequirePerm("administrasi.view"))
	g.Get("/", a.handleAdministrasiList)
	g.Get("/berita-acara", a.handleMinutesPrint)
	g.Post("/berita-acara", a.handleMinutesPrint)
	g.Get("/daftar-hadir", a.handleAttendancePrint)
	g.Post("/daftar-hadir", a.handleAttendancePrint)
}

const dateKey = "2006-01-02"

// adminDate membaca saringan tanggal. Tanpa parameter tanggal sama sekali
// (halaman baru dibuka): hari ini bila ada jadwal hari ini. Parameter kosong
// berarti semua tanggal.
func adminDate(c *fiber.Ctx, dates []time.Time) *time.Time {
	if !c.Context().QueryArgs().Has("tanggal") {
		now := time.Now()
		for _, d := range dates {
			if d.Year() == now.Year() && d.Month() == now.Month() && d.Day() == now.Day() {
				t := d
				return &t
			}
		}
		return nil
	}
	t, err := time.Parse(dateKey, c.Query("tanggal"))
	if err != nil {
		return nil
	}
	return &t
}

func (a *App) handleAdministrasiList(c *fiber.Ctx) error {
	view, groups, can, csrf, ok := a.masterCtx(c, "administrasi")
	if !ok {
		return fiber.ErrUnauthorized
	}
	ctx := c.UserContext()
	events, err := a.events.ListEvents(ctx, "")
	if err != nil {
		return err
	}
	page := max(c.QueryInt("page", 1), 1)
	perPage := web.ParsePerPage(c.Query("per"), 100)
	cfg := web.TableConfig{
		Title:    "Administrasi",
		BasePath: paths.Admin + "/administrasi",
		Columns: []web.TableColumn{
			{Key: "date", Label: "Tanggal", Nowrap: true},
			{Key: "time", Label: "Jam", Nowrap: true},
			{Key: "schedule", Label: "Jadwal"},
			{Key: "room", Label: "Ruang", Nowrap: true},
			{Key: "session", Label: "Sesi", Nowrap: true},
			{Key: "total", Label: "Peserta", Align: "right"},
			{Key: "present", Label: "Hadir", Align: "right"},
			{Key: "print", Label: "Cetak", Align: "right"},
		},
		Selectable:        true,
		Query:             c.Query("q"),
		Page:              page,
		PerPage:           perPage,
		PerPageChoice:     true,
		CSRF:              csrf,
		SearchPlaceholder: "Cari jadwal atau ruang",
		Error:             c.Query("err"),
	}
	ev := pickEvent(c, events)
	if ev == nil {
		cfg.EmptyText = "Belum ada event. Buat event dan jadwalnya lewat menu Pelaksanaan > Event."
		return renderHTML(c, web.AdministrasiPage(view, groups, can, cfg))
	}
	rooms, err := a.events.ListRooms(ctx, ev.ID)
	if err != nil {
		return err
	}
	dates, err := a.events.ExamDates(ctx, ev.ID)
	if err != nil {
		return err
	}
	date := adminDate(c, dates)
	roomID := roomInEvent(c.Query("room_id"), rooms)
	sessionID := queryUUID(c, "session_id")
	sheets, err := a.events.AdminSheets(ctx, ev.ID, date, roomID, sessionID)
	if err != nil {
		return err
	}
	if q := strings.ToLower(strings.TrimSpace(c.Query("q"))); q != "" {
		kept := sheets[:0]
		for _, sh := range sheets {
			if strings.Contains(strings.ToLower(sh.ScheduleName), q) || strings.Contains(strings.ToLower(sh.RoomName), q) {
				kept = append(kept, sh)
			}
		}
		sheets = kept
	}
	dateOpts := make([]web.SelectOption, 0, len(dates))
	for _, d := range dates {
		dateOpts = append(dateOpts, web.SelectOption{Value: d.Format(dateKey), Label: web.TanggalID(d)})
	}
	dateValue := ""
	if date != nil {
		dateValue = date.Format(dateKey)
	}
	cfg.Filters = []web.TableFilter{
		{Name: "event_id", Label: "event", Value: ev.ID.String(), Options: eventOpts(events), Required: true},
		{Name: "tanggal", Label: "tanggal", Value: dateValue, Options: dateOpts},
		{Name: "room_id", Label: "ruang", Value: uuidString(roomID), Options: roomOpts(rooms)},
		{Name: "session_id", Label: "sesi", Value: uuidString(sessionID), Options: a.sessionFilterOpts(c)},
	}
	switch {
	case len(dates) == 0 && len(sheets) == 0:
		cfg.EmptyText = "Event ini belum punya jadwal ujian. Tambahkan jadwal lewat menu Pelaksanaan > Jadwal."
	case date != nil && roomID == uuid.Nil && sessionID == uuid.Nil && c.Query("q") == "":
		cfg.EmptyText = "Tidak ada jadwal berpeserta pada tanggal ini. Pilih tanggal lain atau Semua tanggal."
	default:
		cfg.EmptyText = "Tidak ada jadwal berpeserta yang cocok dengan saringan."
	}
	cfg.Total = int64(len(sheets))
	start := min((page-1)*perPage, len(sheets))
	end := min(start+perPage, len(sheets))
	base := paths.Admin + "/administrasi"
	for _, sh := range sheets[start:end] {
		key := sh.Key().String()
		dateText := "-"
		if sh.ExamDate != nil {
			dateText = web.TanggalID(*sh.ExamDate)
		}
		room := sh.RoomName
		if sh.RoomID == uuid.Nil {
			room = "Tanpa ruang"
		}
		session := sh.SessionName
		if sh.SessionID == uuid.Nil {
			session = "-"
		}
		present := "-"
		if sh.Started() {
			present = strconv.Itoa(sh.PresentCount())
		}
		row := web.TableRow{
			ID: key,
			Cells: map[string]string{
				"date": dateText, "time": orDash(sh.StartTime), "schedule": sh.ScheduleName,
				"room": room, "session": session,
				"total": strconv.Itoa(len(sh.Roster)), "present": present,
			},
			Comps: map[string]templ.Component{
				"print": web.RowMenu("Cetak", "printer", []web.TableMenuItem{
					{Label: "Berita acara", Icon: "filecheck", Href: base + "/berita-acara?rows=" + url.QueryEscape(key), NewTab: true},
					{Label: "Berita acara kosong", Icon: "pen", Href: base + "/berita-acara?kosong=1&rows=" + url.QueryEscape(key), NewTab: true},
					{Label: "Daftar hadir", Icon: "users", Href: base + "/daftar-hadir?rows=" + url.QueryEscape(key), NewTab: true},
				}),
			},
		}
		if sh.RoomID == uuid.Nil {
			row.Badge = map[string]string{"room": "badge-warn"}
		}
		cfg.Rows = append(cfg.Rows, row)
	}
	cfg.Menus = []web.TableMenu{{
		Label: "Cetak terpilih", Icon: "printer",
		Items: []web.TableMenuItem{
			{Label: "Berita acara", Icon: "filecheck", Href: base + "/berita-acara", Selected: true, NewTab: true},
			{Label: "Berita acara kosong", Icon: "pen", Href: base + "/berita-acara?kosong=1", Selected: true, NewTab: true},
			{Label: "Daftar hadir", Icon: "users", Href: base + "/daftar-hadir", Selected: true, NewTab: true},
		},
	}}
	return renderHTML(c, web.AdministrasiPage(view, groups, can, cfg))
}

func orDash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}

// sheetKeys membaca kunci lembar dari baris terpilih (POST ids) dan tautan
// per baris (?rows=). Kunci rusak dan kunci ganda dilewati.
func sheetKeys(c *fiber.Ctx) []service.SheetKey {
	var raw []string
	c.Request().PostArgs().VisitAll(func(k, v []byte) {
		if string(k) == "ids" {
			raw = append(raw, string(v))
		}
	})
	c.Context().QueryArgs().VisitAll(func(k, v []byte) {
		if string(k) == "rows" {
			raw = append(raw, string(v))
		}
	})
	seen := map[service.SheetKey]bool{}
	out := make([]service.SheetKey, 0, len(raw))
	for _, r := range raw {
		k, err := service.ParseSheetKey(r)
		if err != nil || seen[k] {
			continue
		}
		seen[k] = true
		out = append(out, k)
	}
	return out
}

// loadSheets membaca lembar yang diminta beserta tautan kembali ke daftar.
func (a *App) loadSheets(c *fiber.Ctx) ([]service.AdminSheet, string, error) {
	sheets, err := a.events.SheetsByKeys(c.UserContext(), sheetKeys(c))
	back := paths.Admin + "/administrasi"
	if len(sheets) > 0 {
		back += "?event_id=" + sheets[0].EventID.String()
	}
	return sheets, back, err
}

// printSheet menyiapkan data cetak satu lembar. filled = isian dari data
// ujian (jumlah hadir, nomor tidak hadir, jam pelaksanaan, tanggal tanda
// tangan); selain itu titik-titik untuk ditulis tangan.
func printSheet(sh service.AdminSheet, filled bool) web.PrintSheet {
	ps := web.PrintSheet{
		EventName:    sh.EventName,
		ScheduleName: sh.ScheduleName,
		RoomName:     sh.RoomName,
		SessionName:  sh.SessionName,
		Total:        len(sh.Roster),
		Filled:       filled,
	}
	if sh.ExamDate != nil {
		ps.DayName = web.HariID(*sh.ExamDate)
		ps.DateText = web.TanggalPanjangID(*sh.ExamDate)
	}
	if filled {
		ps.Present = sh.PresentCount()
		for _, r := range sh.Absent() {
			ps.AbsentNos = append(ps.AbsentNos, r.ExamNo)
		}
		if t := sh.FirstStart(); t != nil {
			ps.StartClock = t.In(time.Local).Format("15.04")
		}
		if t := sh.LastSubmit(); t != nil {
			ps.EndClock = t.In(time.Local).Format("15.04")
		}
	}
	for i, r := range sh.Roster {
		ps.Rows = append(ps.Rows, web.PrintSheetRow{
			Number: i + 1, ExamNo: r.ExamNo, StudentName: r.StudentName, MajorName: r.MajorName,
		})
	}
	return ps
}

// handleMinutesPrint mencetak berita acara. ?kosong=1: jumlah hadir, nomor
// tidak hadir, jam, dan tanggal tanda tangan dibiarkan titik-titik.
func (a *App) handleMinutesPrint(c *fiber.Ctx) error {
	sheets, back, err := a.loadSheets(c)
	if err != nil {
		return err
	}
	blank := c.Query("kosong") == "1"
	p := web.PrintSheets{School: a.printSchool(c), Title: "Berita Acara", Back: back}
	for _, sh := range sheets {
		// Lembar yang belum dimulai tidak punya data kehadiran: dicetak kosong.
		p.Sheets = append(p.Sheets, printSheet(sh, !blank && sh.Started()))
	}
	if len(p.Sheets) == 1 {
		p.Title = "Berita Acara " + p.Sheets[0].ScheduleName + " " + strings.TrimSpace(p.Sheets[0].RoomName)
	}
	return renderHTML(c, web.PrintMinutesPage(p))
}

func (a *App) handleAttendancePrint(c *fiber.Ctx) error {
	sheets, back, err := a.loadSheets(c)
	if err != nil {
		return err
	}
	p := web.PrintSheets{School: a.printSchool(c), Title: "Daftar Hadir", Back: back}
	for _, sh := range sheets {
		p.Sheets = append(p.Sheets, printSheet(sh, false))
	}
	if len(p.Sheets) == 1 {
		p.Title = "Daftar Hadir " + p.Sheets[0].ScheduleName + " " + strings.TrimSpace(p.Sheets[0].RoomName)
	}
	return renderHTML(c, web.PrintAttendancePage(p))
}
