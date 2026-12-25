package server

import (
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gofiber/fiber/v2"
	"github.com/jackc/pgx/v5"
	"github.com/redis/go-redis/v9"

	"nalar/internal/domain/attempt"
	"nalar/internal/exam"
)

// Redis yang mati tidak boleh membuat siswa yang sedang ujian terlempar ke
// halaman login.
func TestSesiPesertaSaatRedisMati(t *testing.T) {
	rdb := redis.NewClient(&redis.Options{Addr: "127.0.0.1:1", MaxRetries: -1})
	defer func() { _ = rdb.Close() }()
	a := &App{examStore: exam.NewStore(rdb), log: slog.New(slog.NewTextHandler(io.Discard, nil))}
	f := fiber.New()
	a.registerPesertaRoutes(f)

	for _, tc := range []struct {
		nama, cookie string
		kode         int
	}{
		{"belum login", "", fiber.StatusUnauthorized},
		{"Redis mati", "token-lama", fiber.StatusServiceUnavailable},
	} {
		req := httptest.NewRequest(http.MethodPost, "/api/peserta/jawab", strings.NewReader("{}"))
		req.Header.Set("Content-Type", "application/json")
		if tc.cookie != "" {
			req.AddCookie(&http.Cookie{Name: pesertaCookie, Value: tc.cookie})
		}
		res, err := f.Test(req, 5000)
		if err != nil {
			t.Fatal(err)
		}
		_ = res.Body.Close()
		if res.StatusCode != tc.kode {
			t.Errorf("%s: kode %d, mau %d", tc.nama, res.StatusCode, tc.kode)
		}
	}
}

// Database yang putus sebentar dibalas 503, bukan "ujian sudah ditutup", karena
// halaman ujian hanya mengirim ulang setelah galat server.
func TestGagalDataMembedakanDatabaseMati(t *testing.T) {
	a := &App{log: slog.New(slog.NewTextHandler(io.Discard, nil))}
	for _, tc := range []struct {
		nama string
		err  error
		kode int
	}{
		{"tidak ada", fmt.Errorf("baca: %w", pgx.ErrNoRows), fiber.StatusConflict},
		{"status tidak cocok", attempt.ErrInvalidTransition, fiber.StatusConflict},
		{"koneksi putus", errors.New("unexpected EOF"), fiber.StatusServiceUnavailable},
	} {
		f := fiber.New()
		f.Get("/", func(c *fiber.Ctx) error {
			return a.gagalData(c, tc.err, fiber.StatusConflict, "INVALID_STATE", "Ujian sudah ditutup")
		})
		res, err := f.Test(httptest.NewRequest(http.MethodGet, "/", nil), 5000)
		if err != nil {
			t.Fatal(err)
		}
		_ = res.Body.Close()
		if res.StatusCode != tc.kode {
			t.Errorf("%s: kode %d, mau %d", tc.nama, res.StatusCode, tc.kode)
		}
	}
}
