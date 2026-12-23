// Package middleware berisi middleware HTTP bersama (request-id, logging, recover).
package middleware

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"log/slog"
	"time"

	"github.com/gofiber/fiber/v2"

	"nalar/internal/logx"
)

// HeaderRequestID adalah nama header request id.
const HeaderRequestID = "X-Request-ID"

// RequestID memastikan setiap request punya id (dari header atau dibuat baru),
// menyimpannya di context Fiber dan di response header.
func RequestID() fiber.Handler {
	return func(c *fiber.Ctx) error {
		id := c.Get(HeaderRequestID)
		if id == "" {
			id = newID()
		}
		c.Locals("requestid", id)
		c.Set(HeaderRequestID, id)
		return c.Next()
	}
}

// RequestIDFrom mengambil request id dari context Fiber.
func RequestIDFrom(c *fiber.Ctx) string {
	if v, ok := c.Locals("requestid").(string); ok {
		return v
	}
	return ""
}

// slowRequest adalah lama permintaan berhasil yang tetap dicatat.
const slowRequest = time.Second

// Logger mencatat permintaan yang gagal (status 400 ke atas) atau lambat:
// id, method, path, status, dan durasi. Permintaan lain hanya dicatat pada
// LOG_LEVEL debug, karena saat ujian ramai ada ratusan per detik.
func Logger() fiber.Handler {
	return func(c *fiber.Ctx) error {
		start := time.Now()
		err := c.Next()
		status := c.Response().StatusCode()
		if err != nil {
			var fe *fiber.Error
			if errors.As(err, &fe) {
				status = fe.Code
			} else {
				status = fiber.StatusInternalServerError
			}
		}
		took := time.Since(start)
		level := slog.LevelDebug
		switch {
		case err != nil:
			level = slog.LevelError
		case status >= fiber.StatusBadRequest || took >= slowRequest:
			level = slog.LevelInfo
		}
		log := logx.FromContext(c.UserContext())
		if !log.Enabled(c.UserContext(), level) {
			return err
		}
		attrs := []any{
			slog.String("request_id", RequestIDFrom(c)),
			slog.String("method", c.Method()),
			slog.String("path", c.Path()),
			slog.Int("status", status),
			slog.Duration("duration", took),
			slog.String("ip", c.IP()),
		}
		if err != nil {
			attrs = append(attrs, slog.String("error", err.Error()))
		}
		log.Log(c.UserContext(), level, "request", attrs...)
		return err
	}
}

// Recover mengubah panic menjadi 500 tanpa mematikan proses.
func Recover() fiber.Handler {
	return func(c *fiber.Ctx) (err error) {
		defer func() {
			if r := recover(); r != nil {
				logx.FromContext(c.UserContext()).Error("panic",
					slog.String("request_id", RequestIDFrom(c)),
					slog.Any("panic", r),
				)
				err = fiber.NewError(fiber.StatusInternalServerError, "internal server error")
			}
		}()
		return c.Next()
	}
}

func newID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "unknown"
	}
	return hex.EncodeToString(b[:])
}
