package server

import (
	"errors"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"

	"nalar/internal/http/authmw"
	"nalar/internal/service"
)

// registerSummaryRoutes mendaftarkan rute summary bank soal.
func (a *App) registerSummaryRoutes(admin fiber.Router) {
	admin.Get("/summary/banks", a.requirePerm("summary.view"), a.handleSummaryBanks)
	admin.Post("/summary/generate", a.requirePerm("summary.generate"), a.handleSummaryGenerate)
	admin.Get("/summary/items", a.requirePerm("summary.view"), a.handleSummaryItems)
	admin.Get("/summary/bank", a.requirePerm("summary.view"), a.handleSummaryBank)
}

// handleSummaryBanks menampilkan daftar bank soal untuk summary.
// Guru hanya melihat bank miliknya sendiri.
func (a *App) handleSummaryBanks(c *fiber.Ctx) error {
	sess, ok := authmw.SessionFrom(c)
	if !ok {
		return apiErr(c, fiber.StatusUnauthorized, "UNAUTHORIZED", "Sesi tidak valid")
	}
	var authorID *uuid.UUID
	if sess.RoleCode == "guru" {
		uid, err := uuid.Parse(sess.UserID)
		if err != nil {
			return apiErr(c, fiber.StatusUnauthorized, "UNAUTHORIZED", "Sesi tidak valid")
		}
		authorID = &uid
	}
	banks, err := a.statistics.ListBanks(c.UserContext(), authorID)
	if err != nil {
		return apiErr(c, fiber.StatusInternalServerError, "SERVER", "Gagal memuat bank soal")
	}
	return apiOK(c, fiber.Map{"banks": banks})
}

// handleSummaryGenerate menghitung ulang statistik satu bank.
func (a *App) handleSummaryGenerate(c *fiber.Ctx) error {
	bid, err := uuid.Parse(c.FormValue("bank_id"))
	if err != nil {
		return apiErr(c, fiber.StatusBadRequest, "BAD_REQUEST", "Bank soal tidak valid")
	}
	if ok, err := a.summaryBankAccess(c, bid); !ok {
		return err
	}
	stat, err := a.statistics.Generate(c.UserContext(), bid)
	if err != nil {
		return apiErr(c, fiber.StatusInternalServerError, "SERVER", "Gagal menghitung statistik")
	}
	a.audit(c, "summary.generate", bid.String(), nil)
	return apiOK(c, fiber.Map{"statistic": stat})
}

// handleSummaryItems menampilkan statistik butir satu bank.
func (a *App) handleSummaryItems(c *fiber.Ctx) error {
	bid, err := uuid.Parse(c.Query("bank_id"))
	if err != nil {
		return apiErr(c, fiber.StatusBadRequest, "BAD_REQUEST", "Bank soal tidak valid")
	}
	if ok, err := a.summaryBankAccess(c, bid); !ok {
		return err
	}
	items, err := a.statistics.Items(c.UserContext(), bid)
	if err != nil {
		return apiErr(c, fiber.StatusInternalServerError, "SERVER", "Gagal memuat statistik butir")
	}
	return apiOK(c, fiber.Map{"items": items})
}

// handleSummaryBank menampilkan statistik ringkas satu bank.
func (a *App) handleSummaryBank(c *fiber.Ctx) error {
	bid, err := uuid.Parse(c.Query("bank_id"))
	if err != nil {
		return apiErr(c, fiber.StatusBadRequest, "BAD_REQUEST", "Bank soal tidak valid")
	}
	if ok, err := a.summaryBankAccess(c, bid); !ok {
		return err
	}
	ctx := c.UserContext()
	scheds, err := a.statistics.Schedules(ctx, bid)
	if err != nil {
		return apiErr(c, fiber.StatusInternalServerError, "SERVER", "Gagal memuat jadwal")
	}
	out := fiber.Map{"schedules": scheds, "statistic": nil}
	stat, err := a.statistics.Bank(ctx, bid)
	since := time.Time{}
	if err == nil {
		out["statistic"] = stat
		since = stat.Generated
	}
	// Hasil baru sejak dihitung (atau semua hasil bila belum pernah dihitung).
	if n, nerr := a.statistics.ResultsSince(ctx, bid, since); nerr == nil {
		out["new_results"] = n
	}
	return apiOK(c, out)
}

// summaryBankAccess menolak guru membuka statistik (berisi isi dan kunci
// soal) bank milik guru lain. ok=false berarti respons galat sudah ditulis;
// pemanggil wajib berhenti dan mengembalikan err.
func (a *App) summaryBankAccess(c *fiber.Ctx, bankID uuid.UUID) (bool, error) {
	_, err := a.bankByID(c, bankID, service.BankRead)
	switch {
	case err == nil:
		return true, nil
	case errors.Is(err, service.ErrNotFound):
		return false, apiErr(c, fiber.StatusNotFound, "NOT_FOUND", "Bank soal tidak ditemukan")
	case errors.Is(err, service.ErrBankNotOwner):
		return false, apiErr(c, fiber.StatusForbidden, "FORBIDDEN", bankErrMsg(err))
	}
	return false, apiErr(c, fiber.StatusInternalServerError, "SERVER", "Gagal memuat bank soal")
}
