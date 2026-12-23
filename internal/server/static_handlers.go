package server

import (
	"strings"

	"github.com/gofiber/fiber/v2"

	"nalar/internal/web"
)

// handleStatic menyajikan aset tampilan, versi gzip bila browser menerimanya.
func handleStatic(c *fiber.Ctx) error {
	name := strings.TrimPrefix(c.Params("*"), "/")
	if name == "" || strings.Contains(name, "..") {
		return fiber.ErrNotFound
	}
	f, ok := web.ReadStatic(name)
	if !ok {
		return fiber.ErrNotFound
	}
	c.Set(fiber.HeaderContentType, contentTypeFor(name))
	if web.DiskStatic() {
		c.Set(fiber.HeaderCacheControl, "no-store")
	} else {
		c.Set(fiber.HeaderCacheControl, "public, max-age=3600")
	}
	body := f.Data
	if f.Gzip != nil {
		c.Vary(fiber.HeaderAcceptEncoding)
		if c.Request().Header.HasAcceptEncoding("gzip") {
			c.Set(fiber.HeaderContentEncoding, "gzip")
			body = f.Gzip
		}
	}
	// Send memakai body apa adanya tanpa menyalin.
	return c.Send(body)
}
