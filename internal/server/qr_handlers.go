package server

import (
	"github.com/gofiber/fiber/v2"
	qrcode "github.com/skip2/go-qrcode"
)

// registerQRRoutes mendaftarkan rute QR setup exam browser.
func (a *App) registerQRRoutes(admin fiber.Router) {
	admin.Get("/devices/qr", a.requirePerm("setting.device"), a.handleDeviceQR)
}

// handleDeviceQR menghasilkan QR berisi host + secret exam browser.
func (a *App) handleDeviceQR(c *fiber.Ctx) error {
	host := c.Query("host", c.BaseURL())
	secret := a.cfg.Exam.ExoSecret
	content := "nalar://setup?host=" + host + "&secret=" + secret
	png, err := qrcode.Encode(content, qrcode.Medium, 320)
	if err != nil {
		return apiErr(c, fiber.StatusInternalServerError, "SERVER", "Gagal membuat QR")
	}
	c.Set(fiber.HeaderContentType, "image/png")
	c.Set(fiber.HeaderCacheControl, "no-store")
	return c.Send(png)
}
