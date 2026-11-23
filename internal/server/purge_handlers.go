package server

import (
	"errors"

	"github.com/gofiber/fiber/v2"

	"nalar/internal/service"
)

// registerPurgeRoutes mendaftarkan route hapus data transaksi.
func (a *App) registerPurgeRoutes(admin fiber.Router) {
	admin.Get("/purge", a.requirePerm("setting.backup"), a.handlePurgePreview)
	admin.Post("/purge", a.requirePerm("setting.backup"), a.handlePurgeRun)
}

// handlePurgePreview menampilkan jumlah data transaksi yang akan dihapus.
func (a *App) handlePurgePreview(c *fiber.Ctx) error {
	res, err := a.purges.Preview(c.UserContext())
	if err != nil {
		a.log.Error("pratinjau hapus data gagal", "err", err)
		return apiErr(c, fiber.StatusInternalServerError, "SERVER", "Gagal menghitung data")
	}
	return apiOK(c, fiber.Map{"counts": res, "confirm_text": service.PurgeConfirmText})
}

// handlePurgeRun menghapus data transaksi setelah konfirmasi teks.
func (a *App) handlePurgeRun(c *fiber.Ctx) error {
	var in struct {
		Confirm string `json:"confirm"`
	}
	if err := c.BodyParser(&in); err != nil {
		return apiErr(c, fiber.StatusBadRequest, "BAD_REQUEST", "Permintaan tidak valid")
	}
	res, err := a.purges.Purge(c.UserContext(), in.Confirm)
	if err != nil {
		if errors.Is(err, service.ErrPurgeConfirm) {
			return apiErr(c, fiber.StatusBadRequest, "CONFIRM", "Teks konfirmasi tidak cocok")
		}
		a.log.Error("hapus data transaksi gagal", "err", err)
		return apiErr(c, fiber.StatusInternalServerError, "SERVER", "Gagal menghapus data")
	}
	a.audit(c, "purge.transaction", "", map[string]any{"deleted": res})
	return apiOK(c, fiber.Map{"ok": true, "deleted": res})
}
