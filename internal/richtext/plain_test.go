package richtext

import (
	"reflect"
	"testing"
)

func TestPlainText(t *testing.T) {
	cases := []struct {
		name, in, want string
		imgs           []ImageRef
	}{
		{"teks biasa", "  Hujan &amp; banjir ", "Hujan & banjir", nil},
		{"paragraf dan br", "<p>Baris satu</p><p>Baris <b>dua</b><br>tiga</p>", "Baris satu\n\nBaris dua\ntiga", nil},
		{"daftar", "<ul><li>Hujan</li><li>Sampah</li></ul>", "- Hujan\n- Sampah", nil},
		{"pangkat dan indeks", "x<sup>2</sup> + H<sub>2</sub>O", "x^2 + H_2O", nil},
		{"tabel", "<table><tr><td>a</td><td>b</td></tr></table>", "| a | b", nil},
		{"skrip dibuang", "Soal<script>alert(1)</script><style>p{}</style> ini", "Soal ini", nil},
		{"gambar", `Lihat <img data-media-id="11111111-2222-3333-4444-555555555555"> dan <img src="data:image/png;base64,AQID">.`,
			"Lihat [gambar 1] dan [gambar 2] .", []ImageRef{{MediaID: "11111111-2222-3333-4444-555555555555"}, {Src: "data:image/png;base64,AQID"}}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, imgs := PlainText(c.in)
			if got != c.want || !reflect.DeepEqual(imgs, c.imgs) {
				t.Fatalf("PlainText(%q) = %q %v, mau %q %v", c.in, got, imgs, c.want, c.imgs)
			}
		})
	}
}

func TestPlainTextFromNumbering(t *testing.T) {
	got, imgs := PlainTextFrom(`Pernyataan <img src="data:image/png;base64,AQID">`, 2)
	if got != "Pernyataan [gambar 3]" || len(imgs) != 1 {
		t.Fatalf("PlainTextFrom = %q %v", got, imgs)
	}
}
