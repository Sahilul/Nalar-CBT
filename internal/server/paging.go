package server

import (
	"strconv"

	"github.com/gofiber/fiber/v2"

	"nalar/internal/web"
)

// pageOffset menghitung offset paginasi sebagai int32 dengan batas aman.
func pageOffset(page, perPage int) int32 {
	if page < 1 {
		page = 1
	}
	off := (page - 1) * perPage
	if off < 0 || off > 1<<30 {
		return 0
	}
	return int32(off)
}

// pageTableRows memotong baris DataTable yang sudah dimuat utuh sesuai ?page=
// dan ?per= (pola paginasi Acuan UI). Halaman di luar jangkauan dipindah ke
// halaman terakhir.
func pageTableRows(c *fiber.Ctx, rows []web.TableRow, def int) (out []web.TableRow, page, per int) {
	per = web.ParsePerPage(c.Query("per"), def)
	page, _ = strconv.Atoi(c.Query("page", "1"))
	if page < 1 {
		page = 1
	}
	if last := (len(rows) + per - 1) / per; last > 0 && page > last {
		page = last
	}
	start := min((page-1)*per, len(rows))
	end := min(start+per, len(rows))
	return rows[start:end], page, per
}
