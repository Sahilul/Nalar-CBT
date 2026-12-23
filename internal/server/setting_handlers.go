package server

import (
	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"

	"nalar/internal/http/authmw"
	"nalar/internal/service"
)

// registerSettingRoutes mendaftarkan rute setting (khusus admin).
func (a *App) registerSettingRoutes(admin fiber.Router) {
	admin.Get("/setting/data", a.requirePerm("setting.view"), a.handleSettingList)
	admin.Post("/setting/save", a.requirePerm("setting.update"), a.handleSettingSave)
	admin.Post("/setting/logo", a.requirePerm("setting.update"), a.handleSettingLogo)
	admin.Get("/setting/shortcuts", a.requirePerm("setting.shortcut"), a.handleShortcutList)
	admin.Post("/setting/shortcuts", a.requirePerm("setting.shortcut"), a.handleShortcutCreate)
	admin.Post("/setting/shortcuts/delete", a.requirePerm("setting.shortcut"), a.handleShortcutDelete)
}

// handleSettingList menampilkan semua setting bertipe.
func (a *App) handleSettingList(c *fiber.Ctx) error {
	items, err := a.settings.All(c.UserContext())
	if err != nil {
		return apiErr(c, fiber.StatusInternalServerError, "SERVER", "Gagal memuat setting")
	}
	groups := map[string][]any{}
	for _, it := range items {
		groups[it.Group] = append(groups[it.Group], it)
	}
	return apiOK(c, fiber.Map{"settings": items, "groups": groups})
}

// handleSettingSave menyimpan setting dari form.
func (a *App) handleSettingSave(c *fiber.Ctx) error {
	sess, ok := authmw.SessionFrom(c)
	if !ok {
		return apiErr(c, fiber.StatusUnauthorized, "UNAUTHORIZED", "Sesi tidak valid")
	}
	by, _ := uuid.Parse(sess.UserID)
	values := map[string]string{}
	for _, def := range a.settings.Registry() {
		if !formHas(c, def.Key) {
			continue
		}
		v := c.FormValue(def.Key)
		// Teks dan warna boleh dikosongkan (mis. mematikan kode logout).
		// Angka, boolean, dan JSON kosong berarti tidak diubah.
		if v == "" && def.Kind != service.SettingText && def.Kind != service.SettingColor {
			continue
		}
		values[def.Key] = v
	}
	if len(values) == 0 {
		return apiErr(c, fiber.StatusBadRequest, "BAD_REQUEST", "Tidak ada setting yang dikirim")
	}
	if err := a.settings.SaveMany(c.UserContext(), values, by); err != nil {
		return apiErr(c, fiber.StatusBadRequest, "BAD_REQUEST", validationMsg(err))
	}
	a.audit(c, "setting.save", "", nil)
	return apiOK(c, fiber.Map{"saved": len(values)})
}

// handleShortcutList menampilkan shortcut dashboard.
func (a *App) handleShortcutList(c *fiber.Ctx) error {
	rows, err := a.settings.Shortcuts(c.UserContext(), c.Query("role"))
	if err != nil {
		return apiErr(c, fiber.StatusInternalServerError, "SERVER", "Gagal memuat shortcut")
	}
	return apiOK(c, fiber.Map{"shortcuts": rows})
}

// handleShortcutCreate menambah shortcut dashboard.
func (a *App) handleShortcutCreate(c *fiber.Ctx) error {
	id, err := a.settings.AddShortcut(c.UserContext(),
		c.FormValue("role_code"), c.FormValue("label"), c.FormValue("href"),
		c.FormValue("icon"), service.ClampInt32(c.QueryInt("position", 0)))
	if err != nil {
		return apiErr(c, fiber.StatusBadRequest, "BAD_REQUEST", validationMsg(err))
	}
	a.audit(c, "setting.shortcut.create", id.String(), nil)
	return apiOK(c, fiber.Map{"id": id})
}

// handleShortcutDelete menghapus shortcut dashboard.
func (a *App) handleShortcutDelete(c *fiber.Ctx) error {
	id, err := uuid.Parse(c.FormValue("id"))
	if err != nil {
		return apiErr(c, fiber.StatusBadRequest, "BAD_REQUEST", "Shortcut tidak valid")
	}
	if err := a.settings.DeleteShortcut(c.UserContext(), id); err != nil {
		return apiErr(c, fiber.StatusInternalServerError, "SERVER", "Gagal menghapus shortcut")
	}
	a.audit(c, "setting.shortcut.delete", id.String(), nil)
	return apiOK(c, fiber.Map{"deleted": true})
}

// formHas melaporkan apakah body form (urlencoded atau multipart) membawa
// field key, termasuk yang nilainya kosong.
func formHas(c *fiber.Ctx, key string) bool {
	if c.Request().PostArgs().Has(key) {
		return true
	}
	if mf, err := c.MultipartForm(); err == nil && mf != nil {
		_, ok := mf.Value[key]
		return ok
	}
	return false
}
