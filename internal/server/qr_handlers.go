package server

import (
	"net"
	"strings"

	"github.com/gofiber/fiber/v2"
	qrcode "github.com/skip2/go-qrcode"

	"nalar/internal/lan"
	"nalar/internal/web"
)

// registerQRRoutes mendaftarkan kode QR alamat ujian (Setting > Perangkat).
func (a *App) registerQRRoutes(admin fiber.Router) {
	admin.Get("/devices/qr", a.requirePerm("setting.device"), a.handleDeviceQR)
	admin.Get("/devices/qr/cetak", a.requirePerm("setting.device"), a.handleDeviceQRPrint)
}

// examHost adalah host (dan port) yang dibuka siswa. Di varian PC, admin sering
// membuka lewat localhost yang tidak bisa dibuka dari HP siswa, jadi diganti IP
// jaringan lokal.
func (a *App) examHost(c *fiber.Ctx) string {
	if a.cfg.HTTP.LANAddress == "" {
		return c.Hostname()
	}
	return lanHost(c.Hostname(), lan.Pilih(a.cfg.HTTP.LANAddress))
}

func lanHost(dibuka, alamat string) string {
	host, port := dibuka, ""
	if h, p, err := net.SplitHostPort(dibuka); err == nil {
		host, port = h, p
	}
	if ip := net.ParseIP(strings.Trim(host, "[]")); alamat == "" || (ip != nil && !ip.IsLoopback()) {
		return dibuka
	}
	if port == "" {
		return alamat
	}
	return net.JoinHostPort(alamat, port)
}

// examURL adalah alamat aplikasi ujian yang dibuka siswa.
func (a *App) examURL(c *fiber.Ctx) string { return c.Protocol() + "://" + a.examHost(c) + "/" }

func (a *App) handleDeviceQR(c *fiber.Ctx) error {
	png, err := qrcode.Encode(a.examURL(c), qrcode.Medium, 640)
	if err != nil {
		return apiErr(c, fiber.StatusInternalServerError, "SERVER", "Gagal membuat QR")
	}
	c.Set(fiber.HeaderContentType, "image/png")
	c.Set(fiber.HeaderCacheControl, "no-store")
	return c.Send(png)
}

func (a *App) handleDeviceQRPrint(c *fiber.Ctx) error {
	return renderHTML(c, web.ExamQRPage(a.printSchool(c), a.examURL(c)))
}
