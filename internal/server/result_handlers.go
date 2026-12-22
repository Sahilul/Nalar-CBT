package server

import (
	"fmt"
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
	admin.Post("/hasil/nilai-ulang", a.requirePerm("koreksi.save"), a.handleResultRegrade)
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
	if !a.canCorrect(c, sid) {
		return apiErr(c, fiber.StatusForbidden, "FORBIDDEN", "Jadwal ini bukan mapel yang Anda koreksi")
	}
	v, err := a.resultRoster(c, sid)
	if err != nil {
		return apiErr(c, fiber.StatusInternalServerError, "SERVER", "Gagal memuat hasil")
	}
	start := min((page-1)*perPage, len(v.kept))
	end := min(start+perPage, len(v.kept))
	return apiOK(c, fiber.Map{
		"results":  v.kept[start:end],
		"total":    len(v.kept),
		"page":     page,
		"per_page": perPage,
		"summary":  service.Summarize(v.base),
		"counts":   v.counts,
		"rooms":    v.rooms,
	})
}

// rosterView adalah daftar hasil satu jadwal setelah disaring.
type rosterView struct {
	// base: tersaring jurusan/grup/ruang (dasar ringkasan).
	base []service.RosterRow
	// kept: base yang lolos pencarian q dan tab state (isi tabel dan ekspor).
	kept   []service.RosterRow
	counts map[string]int
	rooms  []string
}

// resultRoster menyusun daftar hasil dengan saringan yang sama untuk layar
// dan ekspor: jurusan/grup (studentFilterFromQuery), room, q, dan state
// (done|pending|running|absent).
func (a *App) resultRoster(c *fiber.Ctx, sid uuid.UUID) (rosterView, error) {
	ctx := c.UserContext()
	all, err := a.results.Roster(ctx, sid)
	if err != nil {
		return rosterView{}, err
	}
	var set map[uuid.UUID]bool
	if f := studentFilterFromQuery(c); !f.IsEmpty() {
		f.Q = "" // pencarian teks disaring di bawah
		if !f.IsEmpty() {
			if set, err = a.students.IDSet(ctx, f); err != nil {
				return rosterView{}, err
			}
		}
	}
	room := c.Query("room")
	q := strings.ToLower(strings.TrimSpace(c.Query("q")))
	state := c.Query("state")
	rooms := map[string]bool{}
	v := rosterView{
		base:   make([]service.RosterRow, 0, len(all)),
		counts: map[string]int{"all": 0, "done": 0, "pending": 0, "running": 0, "absent": 0},
	}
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
		v.base = append(v.base, r)
	}
	v.kept = make([]service.RosterRow, 0, len(v.base))
	for _, r := range v.base {
		if q != "" && !strings.Contains(strings.ToLower(r.ExamNo), q) && !strings.Contains(strings.ToLower(r.StudentName), q) {
			continue
		}
		v.counts["all"]++
		v.counts[r.State]++
		if state != "" && r.State != state {
			continue
		}
		v.kept = append(v.kept, r)
	}
	v.rooms = make([]string, 0, len(rooms))
	for n := range rooms {
		v.rooms = append(v.rooms, n)
	}
	sort.Strings(v.rooms)
	return v, nil
}

// handleResultDetail menampilkan detail hasil satu peserta.
func (a *App) handleResultDetail(c *fiber.Ctx) error {
	aid, err := uuid.Parse(c.Query("attempt_id"))
	if err != nil {
		return apiErr(c, fiber.StatusBadRequest, "BAD_REQUEST", "Attempt tidak valid")
	}
	if !a.canSeeAttempt(c, aid) {
		return apiErr(c, fiber.StatusForbidden, "FORBIDDEN", "Jadwal ini bukan mapel yang Anda koreksi")
	}
	detail, err := a.results.Detail(c.UserContext(), aid)
	if err != nil {
		return apiErr(c, fiber.StatusNotFound, "NOT_FOUND", "Hasil tidak ditemukan")
	}
	// Nilai per bagian dan skor tiap soal (untuk saringan Salah saja).
	out := fiber.Map{"detail": detail}
	ev, eerr := a.exams.Evaluate(c.UserContext(), aid)
	if eerr == nil {
		items := make(map[string]float64, len(ev.Items))
		for id, v := range ev.Items {
			items[id.String()] = v
		}
		out["parts"] = ev.Parts
		out["items"] = items
	}
	// Ulang otomatis: riwayat percobaan sebelumnya ditambah percobaan
	// berjalan. Jawaban yang tampil adalah jawaban percobaan terakhir.
	if tries, terr := a.exams.ListTries(c.UserContext(), aid); terr == nil && len(tries) > 0 {
		cur := service.AttemptTry{
			TryNo:       int32(len(tries)) + 1, //nolint:gosec // jumlah percobaan kecil
			StartedAt:   detail.StartedAt,
			SubmittedAt: detail.SubmittedAt,
			BlurCount:   detail.BlurCount,
		}
		if att, aerr := a.exams.GetAttempt(c.UserContext(), aid); aerr == nil {
			cur.TryNo = att.TryNo
		}
		if eerr == nil && !ev.NeedsManual && (detail.Status == "graded" || detail.Status == "submitted") {
			v := ev.Score
			cur.Score = &v
		}
		out["tries"] = append(tries, cur)
	}
	return apiOK(c, out)
}

// handleResultRegrade menilai ulang semua attempt jadwal yang sudah
// dikumpulkan dengan kunci jawaban terbaru (modal Nilai ulang di Hasil ujian).
func (a *App) handleResultRegrade(c *fiber.Ctx) error {
	sid, err := uuid.Parse(c.FormValue("schedule_id"))
	if err != nil {
		return modalFail(c, "Pilih jadwal yang akan dinilai ulang.")
	}
	if !a.canCorrect(c, sid) {
		return modalFail(c, "Jadwal ini bukan mapel yang Anda koreksi.")
	}
	res, err := a.exams.RegradeSchedule(c.UserContext(), sid)
	if err != nil {
		a.log.Warn("nilai ulang gagal", "schedule_id", sid, "err", err)
		return modalFail(c, "Nilai ulang terhenti karena galat server. Coba lagi.")
	}
	a.audit(c, "hasil.regrade", sid.String(), map[string]any{
		"graded": res.Graded, "pending": res.Pending, "failed": res.Failed,
	})
	return c.JSON(fiber.Map{"notice": regradeNotice(res)})
}

// regradeNotice merangkum hasil Nilai ulang untuk pengguna.
func regradeNotice(r service.RegradeResult) string {
	if r.Graded+r.Pending+r.Failed == 0 {
		return "Belum ada peserta yang mengumpulkan di jadwal ini, jadi tidak ada nilai yang diubah."
	}
	msg := fmt.Sprintf("%d nilai peserta dihitung ulang dengan kunci terbaru.", r.Graded)
	if r.Pending > 0 {
		msg += fmt.Sprintf(" %d peserta masih menunggu koreksi uraian; nilainya dihitung setelah dikoreksi.", r.Pending)
	}
	if r.Failed > 0 {
		msg += fmt.Sprintf(" %d peserta gagal dinilai; jalankan Nilai ulang sekali lagi.", r.Failed)
	}
	return msg
}
