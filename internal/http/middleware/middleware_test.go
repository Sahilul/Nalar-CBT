package middleware

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gofiber/fiber/v2"

	"nalar/internal/logx"
)

func newApp(buf *bytes.Buffer) *fiber.App {
	logger := slog.New(slog.NewJSONHandler(buf, &slog.HandlerOptions{Level: slog.LevelDebug}))
	app := fiber.New()
	app.Use(func(c *fiber.Ctx) error {
		c.SetUserContext(logx.WithLogger(c.UserContext(), logger))
		return c.Next()
	})
	app.Use(RequestID(), Recover(), Logger())
	return app
}

func TestRequestIDGenerated(t *testing.T) {
	var buf bytes.Buffer
	app := newApp(&buf)
	app.Get("/x", func(c *fiber.Ctx) error { return c.SendString("ok") })

	resp, err := app.Test(httptest.NewRequest("GET", "/x", nil))
	if err != nil {
		t.Fatalf("app.Test() error = %v", err)
	}
	if got := resp.Header.Get(HeaderRequestID); got == "" {
		t.Error("header X-Request-ID kosong")
	}
}

func TestRequestIDPassthrough(t *testing.T) {
	var buf bytes.Buffer
	app := newApp(&buf)
	app.Get("/x", func(c *fiber.Ctx) error { return c.SendString(RequestIDFrom(c)) })

	req := httptest.NewRequest("GET", "/x", nil)
	req.Header.Set(HeaderRequestID, "abc123")
	resp, err := app.Test(req)
	if err != nil {
		t.Fatalf("app.Test() error = %v", err)
	}
	if got := resp.Header.Get(HeaderRequestID); got != "abc123" {
		t.Errorf("header = %q, want abc123", got)
	}
}

func TestLoggerWritesJSON(t *testing.T) {
	var buf bytes.Buffer
	app := newApp(&buf)
	app.Get("/log", func(c *fiber.Ctx) error { return c.SendStatus(fiber.StatusTeapot) })

	if _, err := app.Test(httptest.NewRequest("GET", "/log", nil)); err != nil {
		t.Fatalf("app.Test() error = %v", err)
	}

	var entry map[string]any
	if err := json.Unmarshal(bytes.TrimSpace(buf.Bytes()), &entry); err != nil {
		t.Fatalf("log bukan JSON: %v (%q)", err, buf.String())
	}
	for _, key := range []string{"request_id", "method", "path", "status", "duration"} {
		if _, ok := entry[key]; !ok {
			t.Errorf("log tidak punya field %q: %v", key, entry)
		}
	}
	if entry["status"] != float64(fiber.StatusTeapot) {
		t.Errorf("status = %v, want %d", entry["status"], fiber.StatusTeapot)
	}
	if entry["path"] != "/log" {
		t.Errorf("path = %v, want /log", entry["path"])
	}
}

func TestLoggerSkipsOrdinaryRequests(t *testing.T) {
	for _, tc := range []struct {
		name   string
		status int
		wait   time.Duration
		want   bool
	}{
		{"berhasil", fiber.StatusOK, 0, false},
		{"dialihkan", fiber.StatusSeeOther, 0, false},
		{"ditolak", fiber.StatusConflict, 0, true},
		{"gagal", fiber.StatusInternalServerError, 0, true},
		{"lambat", fiber.StatusOK, slowRequest, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var buf bytes.Buffer
			logger := slog.New(slog.NewJSONHandler(&buf, nil))
			app := fiber.New()
			app.Use(func(c *fiber.Ctx) error {
				c.SetUserContext(logx.WithLogger(c.UserContext(), logger))
				return c.Next()
			})
			app.Use(Logger())
			app.Get("/x", func(c *fiber.Ctx) error {
				time.Sleep(tc.wait)
				return c.SendStatus(tc.status)
			})
			if _, err := app.Test(httptest.NewRequest("GET", "/x", nil), 5000); err != nil {
				t.Fatalf("app.Test() error = %v", err)
			}
			if got := buf.Len() > 0; got != tc.want {
				t.Errorf("tercatat = %v, want %v (%q)", got, tc.want, buf.String())
			}
		})
	}
}

func TestRecoverReturns500(t *testing.T) {
	var buf bytes.Buffer
	app := newApp(&buf)
	app.Get("/panic", func(c *fiber.Ctx) error { panic("boom") })

	resp, err := app.Test(httptest.NewRequest("GET", "/panic", nil))
	if err != nil {
		t.Fatalf("app.Test() error = %v", err)
	}
	if resp.StatusCode != fiber.StatusInternalServerError {
		t.Errorf("status = %d, want 500", resp.StatusCode)
	}
}
