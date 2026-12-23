package server

import (
	"context"
	"time"

	"github.com/gofiber/fiber/v2"

	"nalar/internal/web"
)

// withTheme menyediakan warna dasar dan identitas sekolah bagi semua halaman.
func (a *App) withTheme(c *fiber.Ctx) error {
	c.SetUserContext(web.WithTheme(c.UserContext(), a.theme))
	return c.Next()
}

func (a *App) theme(ctx context.Context) web.Theme {
	var t web.Theme
	if a.settings == nil {
		return t
	}
	// Halaman galat juga memakai tema: jangan ikut menggantung bila database macet.
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	items, err := a.settings.All(ctx)
	if err != nil {
		a.log.Error("muat tema halaman gagal", "err", err)
		return t
	}
	for _, it := range items {
		switch it.Key {
		case "exam.color":
			t.Color = it.Value
		case "school.name":
			t.SchoolName = it.Value
		case "school.city":
			t.SchoolCity = it.Value
		case "school.logo":
			t.Logo = it.Value
		}
	}
	return t
}
