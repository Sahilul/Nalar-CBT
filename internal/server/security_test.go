package server

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gofiber/fiber/v2"

	"nalar/internal/config"
)

func ipApp(t *testing.T, proxies []string) *fiber.App {
	t.Helper()
	cfg := config.Default()
	cfg.HTTP.TrustedProxies = proxies
	app := fiber.New(fiberConfig(cfg, nil))
	app.Use(securityHeaders)
	app.Get("/ip", func(c *fiber.Ctx) error { return c.SendString(c.IP()) })
	return app
}

// result adalah respons yang body-nya sudah dibaca dan ditutup.
type result struct {
	StatusCode int
	Header     http.Header
}

func get(t *testing.T, app *fiber.App, req *http.Request) (result, string) {
	t.Helper()
	res, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return result{StatusCode: res.StatusCode, Header: res.Header}, string(b)
}

// L2: X-Forwarded-For hanya dipercaya dari proxy di TRUSTED_PROXIES. Koneksi
// app.Test datang dari 0.0.0.0.
func TestClientIPBehindProxy(t *testing.T) {
	req := func() *http.Request {
		r := httptest.NewRequest(http.MethodGet, "/ip", nil)
		r.Header.Set("X-Forwarded-For", "203.0.113.7, 10.0.0.2")
		return r
	}
	if _, ip := get(t, ipApp(t, nil), req()); ip != "0.0.0.0" {
		t.Errorf("tanpa TRUSTED_PROXIES header klien harus diabaikan, IP = %q", ip)
	}
	if _, ip := get(t, ipApp(t, []string{"0.0.0.0/32"}), req()); ip != "203.0.113.7" {
		t.Errorf("dari proxy tepercaya IP = %q, mau 203.0.113.7", ip)
	}
	if _, ip := get(t, ipApp(t, []string{"10.0.0.0/8"}), req()); ip != "0.0.0.0" {
		t.Errorf("dari alamat di luar TRUSTED_PROXIES header harus diabaikan, IP = %q", ip)
	}
}

// L2: /metrics tetap terlindungi saat header proxy dipercaya.
func TestMetricsGuardWithProxy(t *testing.T) {
	cfg := config.Default()
	cfg.HTTP.TrustedProxies = []string{"0.0.0.0/32"}
	a := &App{cfg: cfg}
	app := fiber.New(fiberConfig(cfg, nil))
	app.Get("/metrics", a.metricsGuard(), func(c *fiber.Ctx) error { return c.SendString("ok") })

	r := httptest.NewRequest(http.MethodGet, "/metrics", nil)
	r.Header.Set("X-Forwarded-For", "127.0.0.1")
	if res, _ := get(t, app, r); res.StatusCode != fiber.StatusNotFound {
		t.Errorf("tanpa token, request lewat proxy harus ditolak, status %d", res.StatusCode)
	}

	cfg.HTTP.MetricsToken = "rahasia"
	a = &App{cfg: cfg}
	app = fiber.New(fiberConfig(cfg, nil))
	app.Get("/metrics", a.metricsGuard(), func(c *fiber.Ctx) error { return c.SendString("ok") })
	r = httptest.NewRequest(http.MethodGet, "/metrics", nil)
	r.Header.Set("X-Forwarded-For", "203.0.113.7")
	if res, _ := get(t, app, r); res.StatusCode != fiber.StatusNotFound {
		t.Errorf("token salah harus ditolak, status %d", res.StatusCode)
	}
	r.Header.Set("Authorization", "Bearer rahasia")
	if res, body := get(t, app, r); res.StatusCode != fiber.StatusOK || body != "ok" {
		t.Errorf("token benar harus lolos, status %d", res.StatusCode)
	}
}

// L11: header keamanan terpasang di semua respons.
func TestSecurityHeaders(t *testing.T) {
	res, _ := get(t, ipApp(t, nil), httptest.NewRequest(http.MethodGet, "/ip", nil))
	want := map[string]string{
		"X-Frame-Options":         "DENY",
		"X-Content-Type-Options":  "nosniff",
		"Referrer-Policy":         "same-origin",
		"Content-Security-Policy": "frame-ancestors 'none'; object-src 'none'; base-uri 'self'",
	}
	for k, v := range want {
		if got := res.Header.Get(k); got != v {
			t.Errorf("%s = %q, mau %q", k, got, v)
		}
	}
}

// L10: field yang dikirim kosong tetap terdeteksi, baik urlencoded maupun
// multipart, supaya setting bisa dikosongkan.
func TestFormHas(t *testing.T) {
	app := fiber.New()
	app.Post("/", func(c *fiber.Ctx) error {
		if formHas(c, "security.logout_code") && !formHas(c, "exam.theme") {
			return c.SendString("ya")
		}
		return c.SendString("tidak")
	})
	r := httptest.NewRequest(http.MethodPost, "/", strings.NewReader("security.logout_code=&school.name=X"))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if _, body := get(t, app, r); body != "ya" {
		t.Errorf("urlencoded: %s", body)
	}
	mp := "--b\r\nContent-Disposition: form-data; name=\"security.logout_code\"\r\n\r\n\r\n--b--\r\n"
	r = httptest.NewRequest(http.MethodPost, "/", strings.NewReader(mp))
	r.Header.Set("Content-Type", "multipart/form-data; boundary=b")
	if _, body := get(t, app, r); body != "ya" {
		t.Errorf("multipart: %s", body)
	}
}

// Q1: batas body 220 MB, dan galat 413 untuk fetch dijawab JSON yang bisa
// dibaca layar (bukan halaman HTML).
func TestBodyLimitAndJSONErrors(t *testing.T) {
	cfg := config.Default()
	if fc := fiberConfig(cfg, nil); fc.BodyLimit != maxBodyBytes || maxBodyBytes < 200<<20 {
		t.Fatalf("BodyLimit = %d", fc.BodyLimit)
	}
	a := &App{cfg: cfg}
	app := fiber.New(fiberConfig(cfg, func(c *fiber.Ctx, err error) error {
		return a.renderError(c, fiber.StatusRequestEntityTooLarge, err)
	}))
	app.Post("/dapur/x", func(*fiber.Ctx) error { return fiber.ErrRequestEntityTooLarge })
	r := httptest.NewRequest(http.MethodPost, "/dapur/x", strings.NewReader("a"))
	r.Header.Set("Sec-Fetch-Dest", "empty")
	res, body := get(t, app, r)
	if res.StatusCode != fiber.StatusRequestEntityTooLarge || !strings.Contains(body, `"ok":false`) || !strings.Contains(body, "220 MB") {
		t.Errorf("413 dari fetch harus JSON: %d %s", res.StatusCode, body)
	}
}
