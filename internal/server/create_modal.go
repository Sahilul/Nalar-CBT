package server

import (
	"net/url"

	"github.com/a-h/templ"
	"github.com/gofiber/fiber/v2"
)

// Form "Tambah" dan "Ubah" di modal (ui.js data-create-form) dikirim via fetch
// dengan header X-Nalar-Modal. Respons JSON agar galat tampil di dalam modal
// tanpa memuat ulang halaman; tanpa header, handler tetap memakai alur halaman penuh.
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

// editDone menutup alur ubah. Modal memuat ulang halaman asalnya (pencarian dan
// nomor halaman tetap) dengan pesan msg; form biasa diarahkan ke list?ok=msg.
func editDone(c *fiber.Ctx, list, msg string) error {
	if fromModal(c) {
		return c.JSON(fiber.Map{"ok": msg})
	}
	return c.Redirect(list+"?ok="+url.QueryEscape(msg), fiber.StatusSeeOther)
}

// modalForm mengirim isi modal Ubah tanpa layout. URL-nya sama dengan halaman
// edit, jadi respons diberi Vary dan no-store agar tidak dipakai ulang sebagai halaman.
func modalForm(c *fiber.Ctx, comp templ.Component) error {
	c.Set(fiber.HeaderVary, "X-Nalar-Modal")
	c.Set(fiber.HeaderCacheControl, "no-store")
	c.Set(fiber.HeaderContentType, fiber.MIMETextHTMLCharsetUTF8)
	return renderHTML(c, comp)
}
