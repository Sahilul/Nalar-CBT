package server

import (
	"bytes"
	"compress/gzip"
	"io"
	"net/http/httptest"
	"testing"

	"github.com/gofiber/fiber/v2"
	"github.com/valyala/fasthttp"

	"nalar/internal/web"
)

func TestHandleStatic(t *testing.T) {
	app := fiber.New()
	app.Get("/static/*", handleStatic)

	cases := []struct {
		name, path, accept string
		status             int
		gzip               bool
	}{
		{"browser", "/static/exam.js", "gzip, deflate, br", 200, true},
		{"tanpa gzip", "/static/exam.js", "", 200, false},
		{"gzip ditolak", "/static/exam.js", "gzip;q=0", 200, false},
		{"font", "/static/vendor/fonts/atkinson-next-latin-wght-normal.woff2", "gzip", 200, false},
		{"tidak ada", "/static/tidak-ada.js", "gzip", 404, false},
		{"folder", "/static/vendor", "gzip", 404, false},
		{"keluar folder", "/static/..%2fembed.go", "gzip", 404, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest("GET", tc.path, nil)
			if tc.accept != "" {
				req.Header.Set("Accept-Encoding", tc.accept)
			}
			res, err := app.Test(req)
			if err != nil {
				t.Fatal(err)
			}
			defer res.Body.Close()
			if res.StatusCode != tc.status {
				t.Fatalf("status %d, mau %d", res.StatusCode, tc.status)
			}
			if tc.status != 200 {
				return
			}
			if got := res.Header.Get("Content-Encoding") == "gzip"; got != tc.gzip {
				t.Fatalf("gzip = %v, mau %v", got, tc.gzip)
			}
			var body io.Reader = res.Body
			if tc.gzip {
				if res.Header.Get("Vary") != "Accept-Encoding" {
					t.Errorf("Vary = %q", res.Header.Get("Vary"))
				}
				if body, err = gzip.NewReader(res.Body); err != nil {
					t.Fatal(err)
				}
			}
			got, err := io.ReadAll(body)
			if err != nil {
				t.Fatal(err)
			}
			want, _ := web.ReadStatic(tc.path[len("/static/"):])
			if len(got) == 0 || !bytes.Equal(got, want.Data) {
				t.Errorf("isi berkas berbeda: %d byte, mau %d", len(got), len(want.Data))
			}
		})
	}
}

// Memori per permintaan tidak boleh ikut ukuran berkas: ribuan siswa mengunduh
// berkas yang sama bersamaan.
func TestHandleStaticTidakMenyalinBerkas(t *testing.T) {
	const file = "vendor/katex/katex.min.js"
	want, ok := web.ReadStatic(file)
	if !ok {
		t.Fatal("berkas uji tidak ada")
	}
	app := fiber.New()
	app.Get("/static/*", handleStatic)
	h := app.Handler()
	for _, enc := range []string{"", "gzip"} {
		res := testing.Benchmark(func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				var c fasthttp.RequestCtx
				c.Request.SetRequestURI("/static/" + file)
				c.Request.Header.Set("Accept-Encoding", enc)
				h(&c)
				if c.Response.StatusCode() != 200 {
					b.Fatalf("status %d", c.Response.StatusCode())
				}
			}
		})
		if n := res.AllocedBytesPerOp(); n > int64(len(want.Data)/10) {
			t.Errorf("Accept-Encoding %q: %d byte per permintaan untuk berkas %d byte", enc, n, len(want.Data))
		}
	}
}
