package server

import (
	"github.com/a-h/templ"
	"github.com/gofiber/fiber/v2"
)

// renderHTML merender komponen templ sebagai HTML dengan Content-Type yang benar.
// Tanpa ini Fiber mengirim text/plain sehingga browser menampilkan markup mentah.
func renderHTML(c *fiber.Ctx, comp templ.Component) error {
	c.Set(fiber.HeaderContentType, fiber.MIMETextHTMLCharsetUTF8)
	return comp.Render(c.UserContext(), c.Response().BodyWriter())
}
