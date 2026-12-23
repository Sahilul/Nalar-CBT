package server

import (
	"github.com/gofiber/fiber/v2"
	qrcode "github.com/skip2/go-qrcode"

	"nalar/internal/web"
)

// registerQRRoutes mendaftarkan kode QR alamat ujian (Setting > Perangkat).
func (a *App) registerQRRoutes(admin fiber.Router) {
	admin.Get("/devices/qr", a.requirePerm("setting.device"), a.handleDeviceQR)
	admin.Get("/devices/qr/cetak", a.requirePerm("setting.device"), a.handleDeviceQRPrint)
}

// examURL adalah alamat aplikasi ujian yang dibuka siswa.
func examURL(c *fiber.Ctx) string { return c.BaseURL() + "/" }

func (a *App) handleDeviceQR(c *fiber.Ctx) error {
	png, err := qrcode.Encode(examURL(c), qrcode.Medium, 640)
	if err != nil {
		return apiErr(c, fiber.StatusInternalServerError, "SERVER", "Gagal membuat QR")
	}
	c.Set(fiber.HeaderContentType, "image/png")
	c.Set(fiber.HeaderCacheControl, "no-store")
	return c.Send(png)
}

func (a *App) handleDeviceQRPrint(c *fiber.Ctx) error {
	return renderHTML(c, web.ExamQRPage(a.printSchool(c), examURL(c)))
}
