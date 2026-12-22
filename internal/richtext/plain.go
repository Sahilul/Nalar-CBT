package richtext

import (
	"regexp"
	"strconv"
	"strings"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

// ImageRef adalah gambar di teks soal: ID media (data-media-id) atau src.
type ImageRef struct {
	MediaID string
	Src     string
}

var (
	spaceRun   = regexp.MustCompile(`[ \t\r\f\v]+`)
	newlineRun = regexp.MustCompile(`\n{3,}`)
)

// PlainText mengubah HTML soal menjadi teks biasa untuk Koreksi AI. Rumus
// tetap dalam bentuk teksnya, pangkat ditulis ^ dan indeks bawah _. Gambar
// diganti penanda [gambar N] dan sumbernya dikembalikan sesuai urutan.
func PlainText(s string) (string, []ImageRef) { return PlainTextFrom(s, 0) }

// PlainTextFrom sama dengan PlainText, tetapi penanda gambar dimulai dari
// start+1 (untuk beberapa teks yang gambarnya dinomori bersambung).
func PlainTextFrom(s string, start int) (string, []ImageRef) {
	if !strings.Contains(s, "<") {
		return strings.TrimSpace(html.UnescapeString(s)), nil
	}
	var b strings.Builder
	var imgs []ImageRef
	z := html.NewTokenizer(strings.NewReader(s))
	skip := 0
	for {
		tt := z.Next()
		switch tt {
		case html.ErrorToken:
			return tidy(b.String()), imgs
		case html.TextToken:
			if skip == 0 {
				b.WriteString(strings.ReplaceAll(string(z.Text()), "\n", " "))
			}
		case html.StartTagToken, html.SelfClosingTagToken:
			tok := z.Token()
			switch tok.DataAtom {
			case atom.Script, atom.Style:
				if tt == html.StartTagToken {
					skip++
				}
			case atom.Br:
				b.WriteByte('\n')
			case atom.P, atom.Div, atom.H1, atom.H2, atom.H3, atom.H4, atom.H5, atom.H6,
				atom.Ul, atom.Ol, atom.Table, atom.Tr, atom.Blockquote, atom.Pre:
				b.WriteByte('\n')
			case atom.Li:
				b.WriteString("\n- ")
			case atom.Td, atom.Th:
				b.WriteString(" | ")
			case atom.Sup:
				b.WriteByte('^')
			case atom.Sub:
				b.WriteByte('_')
			case atom.Img:
				ref := ImageRef{}
				for _, a := range tok.Attr {
					switch a.Key {
					case "data-media-id":
						ref.MediaID = a.Val
					case "src":
						ref.Src = a.Val
					}
				}
				imgs = append(imgs, ref)
				b.WriteString(" [gambar " + strconv.Itoa(start+len(imgs)) + "] ")
			}
		case html.EndTagToken:
			tok := z.Token()
			switch tok.DataAtom {
			case atom.Script, atom.Style:
				if skip > 0 {
					skip--
				}
			case atom.P, atom.Div, atom.H1, atom.H2, atom.H3, atom.H4, atom.H5, atom.H6,
				atom.Ul, atom.Ol, atom.Table, atom.Tr, atom.Blockquote, atom.Pre:
				b.WriteByte('\n')
			}
		}
	}
}

func tidy(s string) string {
	lines := strings.Split(s, "\n")
	for i, l := range lines {
		lines[i] = strings.TrimSpace(spaceRun.ReplaceAllString(l, " "))
	}
	s = strings.Join(lines, "\n")
	return strings.TrimSpace(newlineRun.ReplaceAllString(s, "\n\n"))
}
