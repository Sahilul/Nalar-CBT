package web

import (
	"context"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
	"sync"
)

// Theme adalah identitas sekolah dan warna dasar yang dipakai kerangka halaman.
type Theme struct {
	Color      string // setting exam.color, mis. "#2140b5"
	SchoolName string
	SchoolCity string
	Logo       string
}

type themeKey struct{}

// WithTheme menitipkan pembaca tema di ctx. load dipanggil paling banyak sekali
// dan baru saat sebuah halaman dirender, jadi permintaan API tidak membacanya.
func WithTheme(ctx context.Context, load func(context.Context) Theme) context.Context {
	return context.WithValue(ctx, themeKey{}, sync.OnceValue(func() Theme { return load(ctx) }))
}

func themeFrom(ctx context.Context) Theme {
	if load, ok := ctx.Value(themeKey{}).(func() Theme); ok {
		return load()
	}
	return Theme{}
}

var hexColor = regexp.MustCompile(`^#[0-9a-f]{6}$`)

type rgb [3]float64

func (c rgb) mix(to, t float64) rgb {
	for i := range c {
		c[i] = math.Round(c[i] + (to-c[i])*t)
	}
	return c
}

func (c rgb) css() string { return fmt.Sprintf("rgb(%d,%d,%d)", int(c[0]), int(c[1]), int(c[2])) }

// onWhite adalah kontras warna terhadap putih (rumus WCAG).
func (c rgb) onWhite() float64 {
	var l [3]float64
	for i, x := range c {
		x /= 255
		if x <= 0.03928 {
			l[i] = x / 12.92
		} else {
			l[i] = math.Pow((x+0.055)/1.055, 2.4)
		}
	}
	return 1.05 / (0.2126*l[0] + 0.7152*l[1] + 0.0722*l[2] + 0.05)
}

// CSS mengembalikan kumpulan warna turunan warna dasar. Rumusnya sama dengan
// applyColor di exam.js supaya admin dan aplikasi siswa serasi; warna terlalu
// terang digelapkan sampai teks putih di atasnya terbaca. Kosong = warna bawaan
// di app.css.
func (t Theme) CSS() string {
	v := strings.ToLower(strings.TrimSpace(t.Color))
	if !hexColor.MatchString(v) || v == "#2140b5" {
		return ""
	}
	n, _ := strconv.ParseUint(v[1:], 16, 32)
	c := rgb{float64(n >> 16), float64(n >> 8 & 255), float64(n & 255)}
	for i := 0; i < 60 && c.onWhite() < 5; i++ {
		c = c.mix(0, 0.05)
	}
	return ":root{--tinta:" + c.css() +
		";--tinta-tua:" + c.mix(0, 0.2).css() +
		";--tipis:" + c.mix(255, 0.93).css() +
		";--garis:" + c.mix(255, 0.68).css() +
		";--kotak:" + c.mix(255, 0.45).css() +
		";--di-tinta:" + c.mix(255, 0.81).css() + "}"
}

// styleTag membungkus CSS tema; isinya hanya angka hasil hitungan.
func (t Theme) styleTag() string {
	if css := t.CSS(); css != "" {
		return "<style>" + css + "</style>"
	}
	return ""
}

func (t Theme) school() string {
	if t.SchoolName != "" {
		return t.SchoolName
	}
	return "Computer Based Test"
}
