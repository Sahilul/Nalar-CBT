package server

import (
	"sort"
	"strconv"
	"strings"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"

	"nalar/internal/service"
	"nalar/internal/web"
)

// registerResultRoutes mendaftarkan rute hasil ujian.
func (a *App) registerResultRoutes(admin fiber.Router) {
	admin.Get("/hasil/list", a.requirePerm("hasil.view"), a.handleResultList)
	admin.Get("/hasil/detail", a.requirePerm("hasil.detail"), a.handleResultDetail)
}

// handleResultList menampilkan hasil ujian satu jadwal: semua peserta
// terdaftar (termasuk yang belum ikut), ringkasan, hitungan per tab, dan
// daftar ruang. Saringan: q, room, state (done|pending|running|absent),
// jurusan/grup (studentFilterFromQuery).
func (a *App) handleResultList(c *fiber.Ctx) error {
	sid, err := uuid.Parse(c.Query("schedule_id"))
	if err != nil {
		return apiErr(c, fiber.StatusBadRequest, "BAD_REQUEST", "Jadwal tidak valid")
	}
	page, _ := strconv.Atoi(c.Query("page", "1"))
	if page < 1 {
		page = 1
	}
	perPage := web.ParsePerPage(c.Query("per"), 50)
	ctx := c.UserContext()
	all, err := a.results.Roster(ctx, sid)
	if err != nil {
		return apiErr(c, fiber.StatusInternalServerError, "SERVER", "Gagal memuat hasil")
	}
	var set map[uuid.UUID]bool
	if f := studentFilterFromQuery(c); !f.IsEmpty() {
		f.Q = "" // pencarian teks disaring di bawah
		if !f.IsEmpty() {
			if set, err = a.students.IDSet(ctx, f); err != nil {
				return apiErr(c, fiber.StatusInternalServerError, "SERVER", "Gagal memuat filter")
			}
		}
	}
	room := c.Query("room")
	q := strings.ToLower(strings.TrimSpace(c.Query("q")))
	state := c.Query("state")
	rooms := map[string]bool{}
	base := make([]service.RosterRow, 0, len(all))
	for _, r := range all {
		if r.RoomName != "" {
			rooms[r.RoomName] = true
		}
		if set != nil && !set[r.StudentID] {
			continue
		}
		if room != "" && r.RoomName != room {
			continue
		}
		base = append(base, r)
	}
	counts := map[string]int{"all": 0, "done": 0, "pending": 0, "running": 0, "absent": 0}
	kept := make([]service.RosterRow, 0, len(base))
	for _, r := range base {
		if q != "" && !strings.Contains(strings.ToLower(r.ExamNo), q) && !strings.Contains(strings.ToLower(r.StudentName), q) {
			continue
		}
		counts["all"]++
		counts[r.State]++
		if state != "" && r.State != state {
			continue
		}
		kept = append(kept, r)
	}
	roomList := make([]string, 0, len(rooms))
	for n := range rooms {
		roomList = append(roomList, n)
	}
	sort.Strings(roomList)
	start := min((page-1)*perPage, len(kept))
	end := min(start+perPage, len(kept))
	return apiOK(c, fiber.Map{
		"results":  kept[start:end],
		"total":    len(kept),
		"page":     page,
		"per_page": perPage,
		"summary":  service.Summarize(base),
		"counts":   counts,
		"rooms":    roomList,
	})
}

// handleResultDetail menampilkan detail hasil satu peserta.
func (a *App) handleResultDetail(c *fiber.Ctx) error {
	aid, err := uuid.Parse(c.Query("attempt_id"))
	if err != nil {
		return apiErr(c, fiber.StatusBadRequest, "BAD_REQUEST", "Attempt tidak valid")
	}
	detail, err := a.results.Detail(c.UserContext(), aid)
	if err != nil {
		return apiErr(c, fiber.StatusNotFound, "NOT_FOUND", "Hasil tidak ditemukan")
	}
	// Nilai per bagian dan skor tiap soal (untuk saringan Salah saja).
	out := fiber.Map{"detail": detail}
	if ev, eerr := a.exams.Evaluate(c.UserContext(), aid); eerr == nil {
		items := make(map[string]float64, len(ev.Items))
		for id, v := range ev.Items {
			items[id.String()] = v
		}
		out["parts"] = ev.Parts
		out["items"] = items
	}
	return apiOK(c, out)
}
