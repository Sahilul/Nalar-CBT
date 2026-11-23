package metrics

import (
	"io"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gofiber/fiber/v2"
)

func TestMiddlewareAndHandler(t *testing.T) {
	m := New()
	app := fiber.New()
	app.Use(m.Middleware())
	app.Get("/hello", func(c *fiber.Ctx) error { return c.SendString("ok") })
	app.Get("/metrics", m.Handler())

	if _, err := app.Test(httptest.NewRequest("GET", "/hello", nil)); err != nil {
		t.Fatalf("app.Test(/hello) error = %v", err)
	}

	resp, err := app.Test(httptest.NewRequest("GET", "/metrics", nil))
	if err != nil {
		t.Fatalf("app.Test(/metrics) error = %v", err)
	}
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("baca body /metrics error = %v", err)
	}
	out := string(raw)

	for _, want := range []string{
		"nalar_http_requests_total",
		"nalar_http_request_duration_seconds",
		`route="/hello"`,
		`status="200"`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("output /metrics tidak mengandung %q", want)
		}
	}
}
