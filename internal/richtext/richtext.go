// Package richtext menormalkan dan menyaring HTML teks soal.
//
// Teks soal disimpan sebagai fragmen HTML (dari editor admin) atau teks polos
// (dari import). Peserta merendernya dengan innerHTML, sehingga server wajib
// menyaring tag/atribut berbahaya (script, on*, javascript:) sebelum disimpan
// dan sebelum dikirim.
package richtext

import (
	"html"
	"regexp"
	"strings"

	"github.com/microcosm-cc/bluemonday"
)

var policy = newPolicy()

func newPolicy() *bluemonday.Policy {
	p := bluemonday.UGCPolicy()
	p.AllowRelativeURLs(true)
	p.AllowURLSchemes("http", "https")
	p.AllowDataURIImages()
	p.AllowStyles("text-align").
		MatchingEnum("left", "center", "right", "justify").
		Globally()
	p.AllowAttrs("class").Matching(regexp.MustCompile(`^[a-zA-Z0-9 _-]{1,64}$`)).Globally()
	p.AllowElements("u", "s", "sub", "sup", "span", "div")
	// Arah teks untuk soal berbahasa Arab.
	p.AllowAttrs("dir").Matching(regexp.MustCompile(`^(rtl|ltr|auto)$`)).Globally()
	p.AllowAttrs("lang").Matching(regexp.MustCompile(`^[a-zA-Z]{2,3}(-[a-zA-Z0-9]{2,8})?$`)).Globally()
	// Editor menandai gambar sisipan dengan ID media (pelacakan pemakaian).
	p.AllowAttrs("data-media-id").Matching(regexp.MustCompile(`^[0-9a-fA-F-]{36}$`)).OnElements("img")
	return p
}

// escapedWhole mendeteksi teks yang seluruhnya berupa markup ter-escape,
// mis. "&lt;p&gt;Teks&lt;/p&gt;" (HTML yang ditempel/diketik sebagai teks).
var escapedWhole = regexp.MustCompile(`(?is)^&(amp;)*lt;(p|div|h[1-6]|ul|ol|table|span|b|strong|i|em|u|br|img)\b.*&(amp;)*gt;$`)

var realTag = regexp.MustCompile(`<[a-zA-Z/!]`)

// Normalize memperbaiki HTML ter-escape ganda lalu menyaring hasilnya.
// Teks yang sengaja memuat "&lt;" di tengah kalimat (mis. soal tentang tag
// HTML) tidak diubah karena tidak diawali markup ter-escape.
func Normalize(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return s
	}
	for i := 0; i < 2 && !realTag.MatchString(s) && escapedWhole.MatchString(s); i++ {
		s = strings.TrimSpace(html.UnescapeString(s))
	}
	return Sanitize(s)
}

// Field menyaring isian pendek yang juga dicocokkan dengan kunci jawaban
// lewat teksnya (pasangan, item urutan, kategori, kolom, label baris).
// Isian yang sudah aman dikembalikan apa adanya, termasuk yang hanya beda
// penulisan entitas (mis. ' lawan &#39;), supaya kunci soal lama tetap
// cocok dengan teks yang dikirim ke peserta. Fungsi ini idempoten.
func Field(s string) string {
	if !strings.Contains(s, "<") {
		// Tanpa "<" tidak ada tag; entitas seperti &lt; tetap teks.
		return s
	}
	t := policy.Sanitize(s)
	if html.UnescapeString(t) == html.UnescapeString(s) {
		return s
	}
	return t
}

// Sanitize membuang tag/atribut berbahaya; teks polos tetap aman.
func Sanitize(s string) string {
	if s == "" {
		return s
	}
	return policy.Sanitize(s)
}
