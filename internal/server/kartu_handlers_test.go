package server

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"

	"nalar/internal/paths"
)

// Alamat cetak lama di detail event dialihkan ke menu baru dengan saringan
// yang diterjemahkan; nilai bukan UUID dibuang.
func TestLegacyEventPrintRedirect(t *testing.T) {
	a := &App{}
	app := fiber.New()
	app.Get("/event/:id/kartu", a.handleEventPrintCards)
	app.Get("/event/:id/hadir", a.handleEventPrintAttendance)
	ev, room := uuid.NewString(), uuid.NewString()

	res, _ := get(t, app, httptest.NewRequest(http.MethodGet, "/event/"+ev+"/kartu?ruang="+room+"&sesi=bukan-uuid", nil))
	if res.StatusCode != fiber.StatusMovedPermanently {
		t.Fatalf("status = %d", res.StatusCode)
	}
	loc, err := url.Parse(res.Header.Get("Location"))
	if err != nil || loc.Path != paths.Admin+"/kartu" {
		t.Fatalf("Location = %q", res.Header.Get("Location"))
	}
	q := loc.Query()
	if q.Get("event_id") != ev || q.Get("room_id") != room || q.Has("session_id") {
		t.Fatalf("query = %v", q)
	}

	res, _ = get(t, app, httptest.NewRequest(http.MethodGet, "/event/"+ev+"/hadir", nil))
	if loc, _ := url.Parse(res.Header.Get("Location")); loc == nil || loc.Path != paths.Admin+"/administrasi" || loc.Query().Get("event_id") != ev {
		t.Fatalf("Location daftar hadir = %q", res.Header.Get("Location"))
	}
}

// Kunci lembar dibaca dari baris terpilih (POST ids) dan ?rows=, tanpa ganda
// dan tanpa kunci rusak.
func TestSheetKeys(t *testing.T) {
	k1 := uuid.NewString() + ":" + uuid.NewString() + ":" + uuid.Nil.String()
	k2 := uuid.NewString() + ":" + uuid.Nil.String() + ":" + uuid.NewString()
	app := fiber.New()
	var n int
	app.Post("/x", func(c *fiber.Ctx) error {
		n = len(sheetKeys(c))
		return nil
	})
	body := url.Values{"ids": {k1, k1, "rusak"}}.Encode()
	req := httptest.NewRequest(http.MethodPost, "/x?rows="+url.QueryEscape(k2), strings.NewReader(body))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	get(t, app, req)
	if n != 2 {
		t.Fatalf("jumlah kunci = %d, mau 2", n)
	}
}
