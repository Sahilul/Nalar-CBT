package web

import (
	"context"
	"regexp"
	"strings"
	"testing"
)

func TestThemeCSS(t *testing.T) {
	if got := (Theme{Color: "#2140B5"}).CSS(); got != "" {
		t.Fatalf("warna bawaan tidak perlu ditulis ulang: %q", got)
	}
	for _, bad := range []string{"", "biru", "#12345", "red;}</style><script>"} {
		if got := (Theme{Color: bad}).CSS(); got != "" {
			t.Fatalf("warna %q harus diabaikan, dapat %q", bad, got)
		}
	}
	// Angka acuan dihitung dengan applyColor di exam.js.
	want := ":root{--tinta:rgb(37,99,235);--tinta-tua:rgb(30,79,188);--tipis:rgb(240,244,254);--garis:rgb(185,205,249);--kotak:rgb(135,169,244);--di-tinta:rgb(214,225,251)}"
	if got := (Theme{Color: "#2563eb"}).CSS(); got != want {
		t.Fatalf("dapat %s\nmau   %s", got, want)
	}
}

func TestThemeCSSKontras(t *testing.T) {
	re := regexp.MustCompile(`--tinta:rgb\((\d+),(\d+),(\d+)\)`)
	for _, v := range []string{"#ffffff", "#f59e0b", "#a3e635", "#0f766e", "#7c2d12"} {
		m := re.FindStringSubmatch((Theme{Color: v}).CSS())
		if m == nil {
			t.Fatalf("%s: tidak ada --tinta", v)
		}
		var c rgb
		for i := range c {
			for _, d := range m[i+1] {
				c[i] = c[i]*10 + float64(d-'0')
			}
		}
		if k := c.onWhite(); k < 5 {
			t.Fatalf("%s: kontras teks putih %.2f, mau 5", v, k)
		}
	}
}

func TestThemeFrom(t *testing.T) {
	if got := themeFrom(context.Background()); got != (Theme{}) {
		t.Fatalf("tanpa tema harus kosong: %+v", got)
	}
	ctx := WithTheme(context.Background(), func(context.Context) Theme { return Theme{Color: "#0f766e", SchoolName: "SMA Contoh"} })
	if got := themeFrom(ctx); got.SchoolName != "SMA Contoh" || !strings.Contains(got.styleTag(), "<style>:root{") {
		t.Fatalf("tema tidak terbaca: %+v", got)
	}
}
