package server

import (
	"crypto/rand"
	"encoding/hex"
	"nalar/internal/paths"
	"time"

	"github.com/gofiber/fiber/v2"
)

// flashCookie menyimpan ID pesan flash sekali-baca (isi pesan di Redis).
const flashCookie = "nalar_flash"

// flashTTL adalah umur pesan flash yang belum dibaca.
const flashTTL = 5 * time.Minute

// setFlash menyimpan pesan sensitif (mis. password baru) untuk dibaca sekali
// pada request berikutnya, sehingga tidak muncul di URL, riwayat browser,
// log proxy, maupun header Referer.
func (a *App) setFlash(c *fiber.Ctx, msg string) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		a.log.Warn("buat id flash gagal", "err", err)
		return
	}
	id := hex.EncodeToString(b[:])
	if err := a.rdb.Set(c.UserContext(), "flash:"+id, msg, flashTTL).Err(); err != nil {
		a.log.Warn("simpan flash gagal", "err", err)
		return
	}
	c.Cookie(&fiber.Cookie{
		Name:     flashCookie,
		Value:    id,
		Path:     paths.Admin,
		HTTPOnly: true,
		Secure:   a.cfg.IsProduction(),
		SameSite: fiber.CookieSameSiteStrictMode,
		MaxAge:   int(flashTTL.Seconds()),
	})
}

// takeFlash membaca lalu menghapus pesan flash. Bila tidak ada, fallback
// dikembalikan (mis. ?ok= untuk pesan non-sensitif).
func (a *App) takeFlash(c *fiber.Ctx, fallback string) string {
	id := c.Cookies(flashCookie)
	if id == "" {
		return fallback
	}
	c.Cookie(&fiber.Cookie{Name: flashCookie, Value: "", Path: paths.Admin, MaxAge: -1})
	msg, err := a.rdb.GetDel(c.UserContext(), "flash:"+id).Result()
	if err != nil || msg == "" {
		return fallback
	}
	// Halaman berisi rahasia tidak boleh disimpan di cache browser/proxy.
	c.Set(fiber.HeaderCacheControl, "no-store")
	return msg
}
