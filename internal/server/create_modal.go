package server

import (
	"github.com/gofiber/fiber/v2"
)

// Form "Tambah" di modal (ui.js data-create-form) dikirim via fetch dengan
// header X-Nalar-Modal. Respons JSON agar galat tampil di dalam modal tanpa
// memuat ulang halaman; tanpa header, handler tetap memakai alur halaman penuh.
func fromModal(c *fiber.Ctx) bool {
	return c.Get("X-Nalar-Modal") == "1"
}

// modalFail mengembalikan pesan galat untuk modal (422).
func modalFail(c *fiber.Ctx, msg string) error {
	return c.Status(fiber.StatusUnprocessableEntity).JSON(fiber.Map{"error": msg})
}

// createDone menutup alur create: JSON berisi tujuan untuk modal, redirect 303 untuk form biasa.
func createDone(c *fiber.Ctx, to string) error {
	if fromModal(c) {
		return c.JSON(fiber.Map{"redirect": to})
	}
	return c.Redirect(to, fiber.StatusSeeOther)
}
