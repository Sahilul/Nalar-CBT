package server

import (
	"github.com/gofiber/fiber/v2"
)

// handleExamConfig mengembalikan konfigurasi tampilan ujian untuk klien peserta.
// Endpoint publik (tanpa login) agar halaman login peserta bisa memakai tema.
func (a *App) handleExamConfig(c *fiber.Ctx) error {
	ctx := c.UserContext()
	out := fiber.Map{
		"theme":         "terang",
		"color":         "#2563eb",
		"welcome_text":  "",
		"finish_text":   "",
		"school_name":   "",
		"school_city":   "",
		"school_logo":   "",
		"logout_code":   false,
		"fullscreen":    false,
		"answer_upload": true,
	}
	if a.settings == nil {
		return apiOK(c, out)
	}
	if v, err := a.settings.Get(ctx, "exam.theme"); err == nil && v != "" {
		out["theme"] = v
	}
	if v, err := a.settings.Get(ctx, "exam.color"); err == nil && v != "" {
		out["color"] = v
	}
	if v, err := a.settings.Get(ctx, "exam.welcome_text"); err == nil {
		out["welcome_text"] = v
	}
	if v, err := a.settings.Get(ctx, "exam.finish_text"); err == nil {
		out["finish_text"] = v
	}
	if v, err := a.settings.Get(ctx, "school.name"); err == nil {
		out["school_name"] = v
	}
	if v, err := a.settings.Get(ctx, "school.city"); err == nil {
		out["school_city"] = v
	}
	if v, err := a.settings.Get(ctx, "school.logo"); err == nil {
		out["school_logo"] = v
	}
	if v, err := a.settings.Get(ctx, "security.logout_code"); err == nil {
		out["logout_code"] = v != ""
	}
	out["fullscreen"] = a.settings.GetBool(ctx, "security.fullscreen")
	out["answer_upload"] = a.settings.GetBool(ctx, "security.answer_upload")
	return apiOK(c, out)
}
