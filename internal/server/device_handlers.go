package server

import (
	"strconv"
	"strings"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"

	"nalar/internal/http/authmw"
	"nalar/internal/service"
	"nalar/internal/web"
)

// registerDeviceRoutes mendaftarkan rute verifikasi perangkat peserta.
func (a *App) registerDeviceRoutes(admin fiber.Router) {
	admin.Get("/devices", a.requirePerm("setting.device"), a.handleDeviceList)
	admin.Post("/devices/verify", a.requirePerm("setting.device"), a.handleDeviceVerify)
	admin.Post("/devices/delete", a.requirePerm("setting.device"), a.handleDeviceDelete)
}

// handleDeviceList mengembalikan satu halaman perangkat. Pencarian dan status
// disaring di sini supaya berlaku untuk semua halaman.
func (a *App) handleDeviceList(c *fiber.Ctx) error {
	page, _ := strconv.Atoi(c.Query("page", "1"))
	if page < 1 {
		page = 1
	}
	perPage := web.ParsePerPage(c.Query("per"), 25)
	f := service.DeviceFilter{Q: strings.TrimSpace(c.Query("q"))}
	if st := c.Query("state"); st != "" {
		ok := st == "ok"
		f.Verified = &ok
	}
	rows, total, err := a.devices.List(c.UserContext(), f, page, perPage)
	if err != nil {
		return apiErr(c, fiber.StatusInternalServerError, "SERVER", "Gagal memuat perangkat")
	}
	return apiOK(c, fiber.Map{
		"devices":  rows,
		"total":    total,
		"page":     page,
		"per_page": perPage,
	})
}

// handleDeviceVerify menyetujui atau menolak perangkat.
func (a *App) handleDeviceVerify(c *fiber.Ctx) error {
	id, err := uuid.Parse(c.FormValue("id"))
	if err != nil {
		return apiErr(c, fiber.StatusBadRequest, "BAD_REQUEST", "Perangkat tidak valid")
	}
	verified := c.FormValue("verified") == "true"
	var by uuid.UUID
	if sess, ok := authmw.SessionFrom(c); ok {
		if uid, perr := uuid.Parse(sess.UserID); perr == nil {
			by = uid
		}
	}
	if err := a.devices.SetVerified(c.UserContext(), id, verified, by); err != nil {
		return apiErr(c, fiber.StatusInternalServerError, "SERVER", "Gagal memperbarui perangkat")
	}
	a.audit(c, "device.verify", id.String(), map[string]any{"verified": verified})
	return apiOK(c, fiber.Map{"verified": verified})
}

// handleDeviceDelete menghapus perangkat.
func (a *App) handleDeviceDelete(c *fiber.Ctx) error {
	id, err := uuid.Parse(c.FormValue("id"))
	if err != nil {
		return apiErr(c, fiber.StatusBadRequest, "BAD_REQUEST", "Perangkat tidak valid")
	}
	if err := a.devices.Delete(c.UserContext(), id); err != nil {
		return apiErr(c, fiber.StatusInternalServerError, "SERVER", "Gagal menghapus perangkat")
	}
	a.audit(c, "device.delete", id.String(), nil)
	return apiOK(c, fiber.Map{"deleted": true})
}
