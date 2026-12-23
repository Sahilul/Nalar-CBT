package web

import (
	"bytes"
	"context"
	"os"
	"regexp"
	"strings"
	"testing"
)

// Halaman ujian hanya boleh meminta berkas yang benar-benar ada, dan jumlahnya
// dijaga tetap sedikit (lihat bundles).
func TestExamAppAset(t *testing.T) {
	var buf bytes.Buffer
	if err := ExamApp().Render(context.Background(), &buf); err != nil {
		t.Fatal(err)
	}
	urls := regexp.MustCompile(`(?:src|href)="/static/([^"?]+)`).FindAllStringSubmatch(buf.String(), -1)
	if len(urls) != 3 {
		t.Errorf("halaman ujian meminta %d berkas, mau 3", len(urls))
	}
	rumus := regexp.MustCompile(`data-rumus="/static/([^"?]+)`).FindStringSubmatch(buf.String())
	if rumus == nil {
		t.Fatal("alamat KaTeX tidak ada di halaman ujian")
	}
	urls = append(urls, rumus)
	for _, u := range urls {
		if _, ok := ReadStatic(u[1]); !ok {
			t.Errorf("berkas %s tidak ada", u[1])
		}
	}
}

func TestBundleBerisiSemuaBagian(t *testing.T) {
	for name, parts := range bundles {
		b, ok := ReadStatic(name)
		if !ok {
			t.Fatalf("%s tidak ada", name)
		}
		for _, p := range parts {
			f, ok := ReadStatic(p)
			if !ok {
				t.Fatalf("%s tidak ada", p)
			}
			if strings.HasSuffix(p, ".js") && !bytes.Contains(b.Data, f.Data) {
				t.Errorf("%s tidak memuat %s utuh", name, p)
			}
		}
	}
}

func TestUjianCSSFontAda(t *testing.T) {
	css, _ := ReadStatic("ujian.css")
	urls := regexp.MustCompile(`url\("?([^")]+)"?\)`).FindAllStringSubmatch(string(css.Data), -1)
	woff2 := 0
	for _, u := range urls {
		if !strings.HasSuffix(u[1], ".woff2") {
			continue
		}
		woff2++
		if _, ok := ReadStatic(u[1]); !ok {
			t.Errorf("font %s tidak ada", u[1])
		}
	}
	if woff2 < 20 {
		t.Errorf("hanya %d font woff2 di ujian.css", woff2)
	}
}

// Mode development membaca dari disk; hasilnya harus sama dengan yang di-embed.
func TestReadStaticDariDisk(t *testing.T) {
	want := map[string][]byte{}
	for _, n := range []string{"ujian.js", "ujian.css", "matematika.js", "exam.css"} {
		f, _ := ReadStatic(n)
		want[n] = f.Data
	}
	if _, err := os.Stat("static"); err != nil {
		t.Skip("folder static tidak ada")
	}
	devDir = "static"
	defer func() { devDir = "" }()
	for n, w := range want {
		if f, ok := ReadStatic(n); !ok || !bytes.Equal(f.Data, w) {
			t.Errorf("%s dari disk berbeda", n)
		}
	}
	if _, ok := ReadStatic("tidak-ada.js"); ok {
		t.Error("berkas yang tidak ada dianggap ada")
	}
}
