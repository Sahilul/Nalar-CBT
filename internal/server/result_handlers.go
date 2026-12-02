package server

import (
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

// handleResultList menampilkan hasil ujian satu jadwal.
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
	var (
		rows  []service.ResultRow
		total int64
	)
	q := strings.ToLower(strings.TrimSpace(c.Query("q")))
	if f := studentFilterFromQuery(c); !f.IsEmpty() || q != "" {
		var set map[uuid.UUID]bool
		if !f.IsEmpty() {
			var ferr error
			set, ferr = a.students.IDSet(c.UserContext(), f)
			if ferr != nil {
				return apiErr(c, fiber.StatusInternalServerError, "SERVER", "Gagal memuat filter")
			}
		}
		all, _, lerr := a.results.ListBySchedule(c.UserContext(), sid, 100000, 0)
		if lerr != nil {
			return apiErr(c, fiber.StatusInternalServerError, "SERVER", "Gagal memuat hasil")
		}
		kept := make([]service.ResultRow, 0, len(all))
		for _, r := range all {
			if set != nil && !set[r.StudentID] {
				continue
			}
			if q != "" && !strings.Contains(strings.ToLower(r.ExamNo), q) && !strings.Contains(strings.ToLower(r.StudentName), q) {
				continue
			}
			kept = append(kept, r)
		}
		total = int64(len(kept))
		start := min((page-1)*perPage, len(kept))
		end := min(start+perPage, len(kept))
		rows = kept[start:end]
	} else {
		var lerr error
		rows, total, lerr = a.results.ListBySchedule(c.UserContext(), sid, int32(perPage), pageOffset(page, perPage)) //nolint:gosec // perPage dibatasi ParsePerPage
		if lerr != nil {
			return apiErr(c, fiber.StatusInternalServerError, "SERVER", "Gagal memuat hasil")
		}
	}
	return apiOK(c, fiber.Map{
		"results":  rows,
		"total":    total,
		"page":     page,
		"per_page": perPage,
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
	return apiOK(c, fiber.Map{"detail": detail})
}
