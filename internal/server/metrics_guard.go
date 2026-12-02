package server

import (
	"crypto/subtle"
	"net"
	"strings"

	"github.com/gofiber/fiber/v2"
)

// metricsGuard melindungi /metrics agar tidak terbuka ke publik.
//
//   - Bila METRICS_TOKEN diisi: wajib header `Authorization: Bearer <token>`.
//   - Bila kosong: hanya koneksi langsung dari IP loopback/privat tanpa
//     header forwarding (scrape Prometheus di jaringan internal). Request yang
//     lewat reverse proxy publik (membawa X-Forwarded-For/Forwarded) ditolak.
func (a *App) metricsGuard() fiber.Handler {
	token := strings.TrimSpace(a.cfg.HTTP.MetricsToken)
	return func(c *fiber.Ctx) error {
		if token != "" {
			got := strings.TrimSpace(strings.TrimPrefix(c.Get(fiber.HeaderAuthorization), "Bearer "))
			if subtle.ConstantTimeCompare([]byte(got), []byte(token)) == 1 {
				return c.Next()
			}
			return fiber.ErrNotFound
		}
		if c.Get(fiber.HeaderXForwardedFor) != "" || c.Get("Forwarded") != "" || c.Get("X-Real-Ip") != "" {
			return fiber.ErrNotFound
		}
		ip := net.ParseIP(c.Context().RemoteIP().String())
		if ip != nil && (ip.IsLoopback() || ip.IsPrivate()) {
			return c.Next()
		}
		return fiber.ErrNotFound
	}
}
