package importer

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"html"
	"image"
	_ "image/gif"  // ukuran gambar GIF
	_ "image/jpeg" // ukuran gambar JPEG
	_ "image/png"  // ukuran gambar PNG
	"regexp"
	"strconv"
	"strings"

	"github.com/google/uuid"
	xhtml "golang.org/x/net/html"

	"nalar/internal/domain/question"
)

// TemplateSlot adalah satu nomor soal di templat Word.
type TemplateSlot struct {
	Number      int
	Type        question.Type
	Question    *question.Question // nil bila nomor masih kosong
	OptionCount int                // baris opsi PG/PGX/Listening bila kosong
}

// TemplateInput adalah bahan templat Word satu bank soal.
type TemplateInput struct {
	BankName string
	BankCode string
	Slots    []TemplateSlot
	// LoadImage mengambil isi gambar Media (untuk soal yang sudah ada).
	LoadImage func(mediaID string) (data []byte, mime string, err error)
}

// Lebar kolom tabel soal (twip). Halaman A4 margin 2 cm: lebar isi 9638.
const (
	tplLeftW  = 1300
	tplRightW = 8338
	tplMaxImg = 560 // lebar gambar maksimal (px)
	emuPerPx  = 9525
)

// mediaDescPrefix menandai gambar Word yang berasal dari Media Nalar,
// supaya unggah ulang tanpa mengganti gambar tidak membuat salinan baru.
const mediaDescPrefix = "nalar-media:"

// BuildWordTemplate membuat berkas .docx templat soal untuk satu bank.
func BuildWordTemplate(in TemplateInput) ([]byte, error) {
	w := &docWriter{in: in, mediaRel: map[string]string{}}
	w.intro()
	for _, s := range in.Slots {
		w.slot(s)
	}
	return w.pack()
}

type docWriter struct {
	in       TemplateInput
	body     strings.Builder
	rels     []string
	media    []docMedia
	mediaRel map[string]string // media ID -> rId
	nextID   int
	numbers  []string // <w:num> tambahan (daftar bernomor yang mulai dari 1)
}

type docMedia struct {
	name string
	data []byte
}

func (w *docWriter) id() int { w.nextID++; return w.nextID }

// Paragraf sederhana.

func esc(s string) string { return html.EscapeString(s) }

func run(text string, bold bool, size int, color string) string {
	pr := ""
	if bold {
		pr += "<w:b/>"
	}
	if color != "" {
		pr += `<w:color w:val="` + color + `"/>`
	}
	if size > 0 {
		pr += fmt.Sprintf(`<w:sz w:val="%d"/>`, size)
	}
	if pr != "" {
		pr = "<w:rPr>" + pr + "</w:rPr>"
	}
	return "<w:r>" + pr + `<w:t xml:space="preserve">` + esc(text) + "</w:t></w:r>"
}

func para(runs string) string { return "<w:p>" + runs + "</w:p>" }

func paraStyle(style, runs string) string {
	return `<w:p><w:pPr><w:pStyle w:val="` + style + `"/></w:pPr>` + runs + "</w:p>"
}

func (w *docWriter) numbered(text string) string {
	return `<w:p><w:pPr><w:numPr><w:ilvl w:val="0"/><w:numId w:val="2"/></w:numPr><w:spacing w:after="60"/></w:pPr>` + run(text, false, 0, "") + "</w:p>"
}

// Halaman petunjuk.

func (w *docWriter) intro() {
	b := &w.body
	b.WriteString(paraStyle("Title", run("Templat Soal: "+w.in.BankName, false, 0, "")))
	b.WriteString(para(run(fmt.Sprintf("Kode bank: %s. Berisi %d nomor sesuai komposisi bank soal.", w.in.BankCode, len(w.in.Slots)), false, 0, "475569")))
	b.WriteString(paraStyle("Heading1", run("Cara mengisi", false, 0, "")))
	for _, s := range []string{
		"Setiap nomor soal adalah satu tabel. Jangan mengubah baris Tipe dan nomor soal; keduanya mengikuti komposisi bank.",
		"Kolom kiri berisi penanda atau kunci, kolom kanan berisi isi.",
		"Tulis teks soal di kolom kanan baris nomor. Boleh berisi teks tebal, miring, garis bawah, daftar, gambar, dan rumus.",
		"Gambar: Sisipkan > Gambar, lalu atur Tata Letak menjadi Sejajar dengan Teks. Rumus: Sisipkan > Persamaan.",
		"Baris opsi atau pernyataan boleh ditambah atau dihapus. Baris yang dibiarkan kosong dilewati saat impor.",
		"Nomor yang sudah berisi soal di Nalar ikut tertulis di sini. Saat diunggah, isinya menggantikan soal di nomor yang sama.",
		"Teks di luar tabel, termasuk halaman ini, tidak ikut diimpor.",
	} {
		b.WriteString(w.numbered(s))
	}
	b.WriteString(paraStyle("Heading1", run("Cara menulis kunci", false, 0, "")))
	seen := map[question.Type]bool{}
	for _, s := range w.in.Slots {
		if seen[s.Type] {
			continue
		}
		seen[s.Type] = true
		code := typeCode(s.Type)
		b.WriteString("<w:p><w:pPr><w:spacing w:after=\"80\"/></w:pPr>" + run(code+" ("+s.Type.String()+"): ", true, 0, "") + run(keyGuide(s.Type), false, 0, "") + "</w:p>")
	}
	b.WriteString(`<w:p><w:r><w:br w:type="page"/></w:r></w:p>`)
}

func keyGuide(t question.Type) string {
	switch t {
	case question.TypeSingleChoice:
		return "isi baris Kunci dengan satu huruf opsi, mis. B. Opsi boleh berupa gambar."
	case question.TypeMultipleChoice:
		return "isi baris Kunci dengan huruf opsi yang benar dipisah koma, mis. A, C."
	case question.TypeListening:
		return "isi baris Kunci dengan satu huruf opsi. Audio diunggah di editor soal setelah impor."
	case question.TypeEssay:
		return "baris Kunci berisi jawaban rujukan untuk korektor (boleh kosong)."
	case question.TypeShortAnswer:
		return "baris Kunci berisi jawaban yang diterima; beberapa jawaban dipisah titik koma, mis. 1945; seribu sembilan ratus empat puluh lima."
	case question.TypeMatching:
		return "kolom kiri 1, 2, 3 untuk sisi kiri dan a, b, c untuk sisi kanan. Baris Kunci berisi pasangan, mis. 1-b, 2-a, 3-c."
	case question.TypeMatchingMany:
		return "seperti menjodohkan; huruf di sisi kanan yang tidak dipasangkan di baris Kunci menjadi pengecoh."
	case question.TypeOrdering:
		return "tulis item urut dari atas sesuai urutan yang benar; kolom kiri dibiarkan kosong. Saat ujian urutannya diacak."
	case question.TypeTrueFalseMulti:
		return "kolom kiri setiap pernyataan diisi B bila benar atau S bila salah."
	case question.TypeAgreeDisagree:
		return "satu argumen per baris; baris Kunci berisi rujukan untuk korektor (boleh kosong)."
	case question.TypeMatrixCheck:
		return "baris Kolom berisi nama kolom dipisah titik koma. Kolom kiri setiap pernyataan berisi huruf kolom yang benar, mis. a atau a,c."
	case question.TypeMatrixText:
		return "baris Kolom berisi nama kolom dipisah titik koma. Kolom kiri berisi nama baris, kolom kanan berisi jawaban tiap kolom dipisah titik koma."
	case question.TypeCategorize:
		return "baris Kelompok berisi nama kelompok dipisah titik koma. Kolom kiri setiap item berisi huruf kelompoknya (a, b, ...)."
	case question.TypeCloze:
		return "tulis jawaban di dalam [[ ]] langsung di teks soal, mis. Ibu kota Indonesia adalah [[Jakarta]]."
	case question.TypeImageLabel:
		return "sisipkan satu gambar di sel soal, lalu satu label per baris. Posisi titik label diatur di editor soal setelah impor."
	}
	return ""
}

// Tabel soal.

type tplRow struct {
	label  string
	right  string // isi kanan berupa HTML editor
	header bool   // baris pengaturan (Tipe, Kunci, Kolom, Kelompok)
}

func plainHTML(s string) string { return esc(s) }

func (w *docWriter) slot(s TemplateSlot) {
	rows := slotRows(s)
	w.body.WriteString("<w:p><w:pPr><w:keepNext/><w:spacing w:before=\"240\" w:after=\"60\"/></w:pPr>" +
		run(fmt.Sprintf("Soal %d (%s)", s.Number, s.Type.String()), false, 18, "64748B") + "</w:p>")
	w.body.WriteString(`<w:tbl><w:tblPr><w:tblW w:w="5000" w:type="pct"/><w:tblBorders>` +
		`<w:top w:val="single" w:sz="4" w:space="0" w:color="A6AEBB"/><w:left w:val="single" w:sz="4" w:space="0" w:color="A6AEBB"/>` +
		`<w:bottom w:val="single" w:sz="4" w:space="0" w:color="A6AEBB"/><w:right w:val="single" w:sz="4" w:space="0" w:color="A6AEBB"/>` +
		`<w:insideH w:val="single" w:sz="4" w:space="0" w:color="A6AEBB"/><w:insideV w:val="single" w:sz="4" w:space="0" w:color="A6AEBB"/>` +
		`</w:tblBorders><w:tblLayout w:type="fixed"/><w:tblCellMar><w:top w:w="40" w:type="dxa"/><w:left w:w="100" w:type="dxa"/><w:bottom w:w="40" w:type="dxa"/><w:right w:w="100" w:type="dxa"/></w:tblCellMar></w:tblPr>`)
	w.body.WriteString(fmt.Sprintf(`<w:tblGrid><w:gridCol w:w="%d"/><w:gridCol w:w="%d"/></w:tblGrid>`, tplLeftW, tplRightW))
	for _, r := range rows {
		shade := ""
		if r.header {
			shade = `<w:shd w:val="clear" w:color="auto" w:fill="EEF2F7"/>`
		}
		w.body.WriteString("<w:tr><w:trPr><w:cantSplit/></w:trPr>")
		w.body.WriteString(fmt.Sprintf(`<w:tc><w:tcPr><w:tcW w:w="%d" w:type="dxa"/>%s</w:tcPr>`, tplLeftW, shade))
		w.body.WriteString(para(run(r.label, r.header || r.label != "", 0, "")))
		w.body.WriteString("</w:tc>")
		w.body.WriteString(fmt.Sprintf(`<w:tc><w:tcPr><w:tcW w:w="%d" w:type="dxa"/>%s</w:tcPr>`, tplRightW, shade))
		w.body.WriteString(w.htmlParas(r.right))
		w.body.WriteString("</w:tc></w:tr>")
	}
	w.body.WriteString("</w:tbl>")
}

// letterOf dan lowerOf hanya dipakai untuk indeks opsi atau kolom yang kecil.
func letterOf(i int) string { return string(rune('A' + i)) } //nolint:gosec // indeks kecil (A-Z)
func lowerOf(i int) string  { return string(rune('a' + i)) } //nolint:gosec // indeks kecil (a-z)

// slotRows menyusun baris tabel satu nomor: kosong (siap diisi) atau berisi
// soal yang sudah ada.
func slotRows(s TemplateSlot) []tplRow {
	q := s.Question
	if q == nil {
		q = &question.Question{Type: s.Type}
	}
	empty := s.Question == nil
	rows := []tplRow{{label: "Tipe", right: "<b>" + typeCode(s.Type) + "</b>", header: true}}
	stem := tplRow{label: fmt.Sprintf("%d.", s.Number), right: q.Payload.Text}
	key := func(v string) { rows = append(rows, tplRow{label: "Kunci", right: v, header: true}) }
	blankRows := func(n int, label func(int) string) {
		for i := 0; i < n; i++ {
			rows = append(rows, tplRow{label: label(i)})
		}
	}
	none := func(int) string { return "" }
	switch s.Type {
	case question.TypeSingleChoice, question.TypeMultipleChoice, question.TypeListening:
		if s.Type == question.TypeMultipleChoice {
			key(plainHTML(strings.Join(q.AnswerKey.Choices, ", ")))
		} else {
			key(plainHTML(q.AnswerKey.Choice))
		}
		rows = append(rows, stem)
		if s.Type == question.TypeListening && q.Payload.AudioID != "" {
			rows = append(rows, tplRow{label: "Audio", right: plainHTML("Audio sudah ada di Nalar dan tidak berubah saat diunggah.")})
		}
		if empty {
			n := s.OptionCount
			if n < 2 {
				n = 5
			}
			blankRows(n, letterOf)
		}
		for _, o := range q.Payload.Options {
			rows = append(rows, tplRow{label: o.Key, right: o.Text + question.ImageHTML(o.MediaID)})
		}
	case question.TypeEssay:
		key(q.AnswerKey.Reference)
		rows = append(rows, stem)
	case question.TypeShortAnswer:
		key(plainHTML(strings.Join(q.AnswerKey.Texts, "; ")))
		rows = append(rows, stem)
	case question.TypeMatching, question.TypeMatchingMany:
		var pairs []string
		for i := range q.Payload.Pairs {
			pairs = append(pairs, fmt.Sprintf("%d-%s", i+1, lowerOf(i)))
		}
		key(plainHTML(strings.Join(pairs, ", ")))
		rows = append(rows, stem)
		if empty {
			blankRows(4, func(i int) string { return strconv.Itoa(i + 1) })
			blankRows(4, lowerOf)
		}
		for i, pr := range q.Payload.Pairs {
			rows = append(rows, tplRow{label: strconv.Itoa(i + 1), right: pr.Left})
		}
		for i, pr := range q.Payload.Pairs {
			rows = append(rows, tplRow{label: lowerOf(i), right: pr.Right})
		}
		for i, d := range q.Payload.Distractors {
			rows = append(rows, tplRow{label: lowerOf(len(q.Payload.Pairs) + i), right: d})
		}
	case question.TypeOrdering:
		rows = append(rows, stem)
		if empty {
			blankRows(4, none)
		}
		for _, it := range q.AnswerKey.Order {
			rows = append(rows, tplRow{right: it})
		}
	case question.TypeTrueFalseMulti:
		rows = append(rows, stem)
		if empty {
			blankRows(4, none)
		}
		for i, st := range q.Payload.Statements {
			lbl := "S"
			if i < len(q.AnswerKey.Booleans) && q.AnswerKey.Booleans[i] {
				lbl = "B"
			}
			rows = append(rows, tplRow{label: lbl, right: st.Text})
		}
	case question.TypeAgreeDisagree:
		key(q.AnswerKey.Reference)
		rows = append(rows, stem)
		if empty {
			blankRows(4, none)
		}
		for _, st := range q.Payload.Statements {
			rows = append(rows, tplRow{right: st.Text})
		}
	case question.TypeMatrixCheck:
		rows = append(rows, stem, tplRow{label: "Kolom", right: plainHTML(strings.Join(q.Payload.Columns, "; ")), header: true})
		if empty {
			blankRows(4, none)
		}
		for ri, r := range q.Payload.Rows {
			var marks []string
			for ci := range q.Payload.Columns {
				k := ri*len(q.Payload.Columns) + ci
				if k < len(q.AnswerKey.Checks) && q.AnswerKey.Checks[k] {
					marks = append(marks, lowerOf(ci))
				}
			}
			rows = append(rows, tplRow{label: strings.Join(marks, ","), right: r.Label})
		}
	case question.TypeMatrixText:
		rows = append(rows, stem, tplRow{label: "Kolom", right: plainHTML(strings.Join(q.Payload.Columns, "; ")), header: true})
		if empty {
			blankRows(4, none)
		}
		n := len(q.Payload.Columns)
		for ri, r := range q.Payload.Rows {
			var cells []string
			if n > 0 && (ri+1)*n <= len(q.AnswerKey.Cells) {
				cells = q.AnswerKey.Cells[ri*n : (ri+1)*n]
			}
			rows = append(rows, tplRow{label: stripTags(r.Label), right: plainHTML(strings.Join(cells, "; "))})
		}
	case question.TypeCategorize:
		var names []string
		for _, c := range q.Payload.Categories {
			names = append(names, c.Name)
		}
		rows = append(rows, stem, tplRow{label: "Kelompok", right: plainHTML(strings.Join(names, "; ")), header: true})
		if empty {
			blankRows(4, none)
		}
		for ci, c := range q.Payload.Categories {
			for _, it := range c.Items {
				rows = append(rows, tplRow{label: lowerOf(ci), right: it})
			}
		}
	case question.TypeCloze:
		stem.right = plainHTML(clozeSlotRe.ReplaceAllStringFunc(q.Payload.ClozeText, func(m string) string {
			n, _ := strconv.Atoi(strings.Trim(m, "{}[] "))
			if n < 1 || n > len(q.AnswerKey.Blanks) {
				return m
			}
			return "[[" + q.AnswerKey.Blanks[n-1] + "]]"
		}))
		rows = append(rows, stem)
	case question.TypeImageLabel:
		stem.right = q.Payload.Text + question.ImageHTML(q.Payload.ImageID)
		rows = append(rows, stem)
		if !empty {
			rows = append(rows, tplRow{label: "Catatan", right: plainHTML("Posisi titik label sudah diatur di Nalar dan tetap dipakai selama jumlah label sama.")})
		}
		if empty {
			blankRows(4, none)
		}
		for _, l := range q.AnswerKey.Labels {
			rows = append(rows, tplRow{right: plainHTML(l)})
		}
	default:
		rows = append(rows, stem)
	}
	return rows
}

// HTML editor ke paragraf Word.

var mediaSrcRe = regexp.MustCompile(`/(?:adm|dapur)/media/([0-9a-fA-F-]{36})/file`)

type htmlState struct {
	w       *docWriter
	paras   strings.Builder
	runs    strings.Builder
	numID   string
	b, i, u int
	s       int
	sup     int
	sub     int
	lists   []string // numId per tingkat daftar
}

// htmlParas mengubah HTML editor menjadi paragraf Word untuk isi sel.
func (w *docWriter) htmlParas(h string) string {
	st := &htmlState{w: w}
	z := xhtml.NewTokenizer(strings.NewReader(h))
	for {
		tt := z.Next()
		if tt == xhtml.ErrorToken {
			break
		}
		tok := z.Token()
		switch tt {
		case xhtml.TextToken:
			st.text(tok.Data)
		case xhtml.StartTagToken, xhtml.SelfClosingTagToken:
			st.start(tok)
		case xhtml.EndTagToken:
			st.end(tok.Data)
		}
	}
	st.flush(false)
	if st.paras.Len() == 0 {
		return "<w:p/>"
	}
	return st.paras.String()
}

func (st *htmlState) start(t xhtml.Token) {
	switch t.Data {
	case "p", "div", "h1", "h2", "h3", "h4", "h5", "h6", "blockquote":
		st.flush(false)
	case "li":
		st.flush(false)
		if len(st.lists) > 0 {
			st.numID = st.lists[len(st.lists)-1]
		}
	case "ul":
		st.flush(false)
		st.lists = append(st.lists, "1")
	case "ol":
		st.flush(false)
		st.lists = append(st.lists, st.w.newOrderedList())
	case "br":
		st.runs.WriteString("<w:r><w:br/></w:r>")
	case "b", "strong":
		st.b++
	case "i", "em":
		st.i++
	case "u":
		st.u++
	case "s", "strike", "del":
		st.s++
	case "sup":
		st.sup++
	case "sub":
		st.sub++
	case "img":
		st.runs.WriteString(st.w.image(t))
	}
}

func (st *htmlState) end(tag string) {
	switch tag {
	case "p", "div", "h1", "h2", "h3", "h4", "h5", "h6", "blockquote", "li":
		st.flush(tag == "p")
		st.numID = ""
	case "ul", "ol":
		st.flush(false)
		if len(st.lists) > 0 {
			st.lists = st.lists[:len(st.lists)-1]
		}
	case "b", "strong":
		st.b--
	case "i", "em":
		st.i--
	case "u":
		st.u--
	case "s", "strike", "del":
		st.s--
	case "sup":
		st.sup--
	case "sub":
		st.sub--
	}
}

// flush menutup paragraf berjalan. keepEmpty: <p></p> kosong tetap ditulis.
func (st *htmlState) flush(keepEmpty bool) {
	if st.runs.Len() == 0 && !keepEmpty {
		return
	}
	pr := ""
	if st.numID != "" {
		pr = `<w:pPr><w:numPr><w:ilvl w:val="0"/><w:numId w:val="` + st.numID + `"/></w:numPr></w:pPr>`
	}
	st.paras.WriteString("<w:p>" + pr + st.runs.String() + "</w:p>")
	st.runs.Reset()
}

func (st *htmlState) rPr() string {
	pr := ""
	if st.b > 0 {
		pr += "<w:b/>"
	}
	if st.i > 0 {
		pr += "<w:i/>"
	}
	if st.s > 0 {
		pr += "<w:strike/>"
	}
	if st.u > 0 {
		pr += `<w:u w:val="single"/>`
	}
	if st.sup > 0 {
		pr += `<w:vertAlign w:val="superscript"/>`
	} else if st.sub > 0 {
		pr += `<w:vertAlign w:val="subscript"/>`
	}
	if pr == "" {
		return ""
	}
	return "<w:rPr>" + pr + "</w:rPr>"
}

// clozeSlotRe adalah penanda titik kosong di teks soal: {{1}} atau [1].
var clozeSlotRe = regexp.MustCompile(`\{\{\s*\d+\s*\}\}|\[\d+\]`)

var mathSpanRe = regexp.MustCompile(`\\\((.+?)\\\)|\\\[(.+?)\\\]`)

// text menulis teks; rumus \( \) dan \[ \] menjadi Equation Word.
func (st *htmlState) text(s string) {
	if s == "" {
		return
	}
	last := 0
	for _, m := range mathSpanRe.FindAllStringSubmatchIndex(s, -1) {
		st.plain(s[last:m[0]])
		display := m[4] >= 0
		latex := ""
		if display {
			latex = s[m[4]:m[5]]
		} else {
			latex = s[m[2]:m[3]]
		}
		if omml, ok := latexToOMML(latex); ok {
			if display {
				st.runs.WriteString("<m:oMathPara><m:oMath>" + omml + "</m:oMath></m:oMathPara>")
			} else {
				st.runs.WriteString("<m:oMath>" + omml + "</m:oMath>")
			}
		} else {
			st.plain(s[m[0]:m[1]])
		}
		last = m[1]
	}
	st.plain(s[last:])
}

func (st *htmlState) plain(s string) {
	if s == "" {
		return
	}
	st.runs.WriteString("<w:r>" + st.rPr() + `<w:t xml:space="preserve">` + esc(s) + "</w:t></w:r>")
}

// newOrderedList membuat numId baru supaya setiap daftar bernomor mulai dari 1.
func (w *docWriter) newOrderedList() string {
	id := strconv.Itoa(10 + len(w.numbers))
	w.numbers = append(w.numbers, `<w:num w:numId="`+id+`"><w:abstractNumId w:val="2"/><w:lvlOverride w:ilvl="0"><w:startOverride w:val="1"/></w:lvlOverride></w:num>`)
	return id
}

// image menyisipkan gambar Media ke dokumen sebagai gambar inline.
func (w *docWriter) image(t xhtml.Token) string {
	var id, src, width string
	for _, a := range t.Attr {
		switch a.Key {
		case "data-media-id":
			id = a.Val
		case "src":
			src = a.Val
		case "width":
			width = a.Val
		}
	}
	if id == "" {
		if m := mediaSrcRe.FindStringSubmatch(src); m != nil {
			id = m[1]
		}
	}
	if id == "" || w.in.LoadImage == nil {
		return ""
	}
	data, mime, err := w.in.LoadImage(id)
	if err != nil || len(data) == 0 {
		return run("[gambar tidak ditemukan]", false, 0, "B91C1C")
	}
	ext := extForMime(mime)
	rid, ok := w.mediaRel[id]
	if !ok {
		n := len(w.media) + 1
		name := fmt.Sprintf("gambar%d.%s", n, ext)
		w.media = append(w.media, docMedia{name: name, data: data})
		rid = fmt.Sprintf("rIdImg%d", n)
		w.mediaRel[id] = rid
		w.rels = append(w.rels, `<Relationship Id="`+rid+`" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/image" Target="media/`+name+`"/>`)
	}
	px, py := 300, 200
	if cfg, _, err := image.DecodeConfig(bytes.NewReader(data)); err == nil && cfg.Width > 0 {
		px, py = cfg.Width, cfg.Height
	}
	if wv, err := strconv.Atoi(width); err == nil && wv > 0 && px > 0 {
		py = py * wv / px
		px = wv
	}
	if px > tplMaxImg {
		py = py * tplMaxImg / px
		px = tplMaxImg
	}
	cx, cy := px*emuPerPx, py*emuPerPx
	n := w.id()
	sum := sha256.Sum256(data)
	desc := mediaDescPrefix + id + ":" + hex.EncodeToString(sum[:4])
	return fmt.Sprintf(`<w:r><w:drawing><wp:inline distT="0" distB="0" distL="0" distR="0"><wp:extent cx="%d" cy="%d"/>`+
		`<wp:docPr id="%d" name="Gambar %d" descr="%s"/><a:graphic xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main">`+
		`<a:graphicData uri="http://schemas.openxmlformats.org/drawingml/2006/picture"><pic:pic xmlns:pic="http://schemas.openxmlformats.org/drawingml/2006/picture">`+
		`<pic:nvPicPr><pic:cNvPr id="%d" name="Gambar %d"/><pic:cNvPicPr/></pic:nvPicPr><pic:blipFill><a:blip r:embed="%s"/><a:stretch><a:fillRect/></a:stretch></pic:blipFill>`+
		`<pic:spPr><a:xfrm><a:off x="0" y="0"/><a:ext cx="%d" cy="%d"/></a:xfrm><a:prstGeom prst="rect"><a:avLst/></a:prstGeom></pic:spPr></pic:pic></a:graphicData></a:graphic></wp:inline></w:drawing></w:r>`,
		cx, cy, n, n, esc(desc), n, n, rid, cx, cy)
}

func extForMime(m string) string {
	switch m {
	case "image/jpeg":
		return "jpeg"
	case "image/gif":
		return "gif"
	case "image/bmp":
		return "bmp"
	case "image/webp":
		return "webp"
	}
	return "png"
}

// MediaRefFromDesc membaca penanda Media dari alt text gambar Word.
// Dipakai importer: gambar yang tidak diganti memakai ID Media lama.
func mediaRefFromDesc(desc string, data []byte) (string, bool) {
	return mediaRefFromSum(desc, imageSum(data))
}

// imageSum adalah sidik isi gambar yang ditulis di alt text templat.
func imageSum(data []byte) string {
	h := sha256.Sum256(data)
	return hex.EncodeToString(h[:4])
}

// mediaRefFromSum seperti mediaRefFromDesc dengan sidik yang sudah dihitung.
func mediaRefFromSum(desc, sum string) (string, bool) {
	rest, ok := strings.CutPrefix(desc, mediaDescPrefix)
	if !ok {
		return "", false
	}
	id, want, ok := strings.Cut(rest, ":")
	if !ok {
		return "", false
	}
	// ID wajib UUID: nilainya ditulis ke HTML soal.
	u, err := uuid.Parse(id)
	if err != nil {
		return "", false
	}
	return u.String(), want == sum
}

// Paket .docx.

const docNS = `xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main" ` +
	`xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships" ` +
	`xmlns:m="http://schemas.openxmlformats.org/officeDocument/2006/math" ` +
	`xmlns:wp="http://schemas.openxmlformats.org/drawingml/2006/wordprocessingDrawing" ` +
	`xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" ` +
	`xmlns:pic="http://schemas.openxmlformats.org/drawingml/2006/picture"`

func (w *docWriter) pack() ([]byte, error) {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	put := func(name, content string) error {
		f, err := zw.Create(name)
		if err != nil {
			return err
		}
		_, err = f.Write([]byte(content))
		return err
	}
	parts := map[string]string{
		"[Content_Types].xml": `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` +
			`<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">` +
			`<Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>` +
			`<Default Extension="xml" ContentType="application/xml"/>` +
			`<Default Extension="png" ContentType="image/png"/><Default Extension="jpeg" ContentType="image/jpeg"/>` +
			`<Default Extension="gif" ContentType="image/gif"/><Default Extension="bmp" ContentType="image/bmp"/>` +
			`<Default Extension="webp" ContentType="image/webp"/>` +
			`<Override PartName="/word/document.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.document.main+xml"/>` +
			`<Override PartName="/word/styles.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.styles+xml"/>` +
			`<Override PartName="/word/numbering.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.numbering+xml"/>` +
			`<Override PartName="/word/settings.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.settings+xml"/>` +
			`<Override PartName="/docProps/core.xml" ContentType="application/vnd.openxmlformats-package.core-properties+xml"/>` +
			`<Override PartName="/docProps/app.xml" ContentType="application/vnd.openxmlformats-officedocument.extended-properties+xml"/>` +
			`</Types>`,
		"_rels/.rels": `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` +
			`<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">` +
			`<Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="word/document.xml"/>` +
			`<Relationship Id="rId2" Type="http://schemas.openxmlformats.org/package/2006/relationships/metadata/core-properties" Target="docProps/core.xml"/>` +
			`<Relationship Id="rId3" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/extended-properties" Target="docProps/app.xml"/>` +
			`</Relationships>`,
		"docProps/core.xml": `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` +
			`<cp:coreProperties xmlns:cp="http://schemas.openxmlformats.org/package/2006/metadata/core-properties" xmlns:dc="http://purl.org/dc/elements/1.1/">` +
			`<dc:title>` + esc("Templat Soal: "+w.in.BankName) + `</dc:title><dc:creator>Nalar CBT</dc:creator></cp:coreProperties>`,
		"docProps/app.xml": `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` +
			`<Properties xmlns="http://schemas.openxmlformats.org/officeDocument/2006/extended-properties"><Application>Nalar CBT</Application></Properties>`,
		"word/_rels/document.xml.rels": `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` +
			`<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">` +
			`<Relationship Id="rIdStyles" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/styles" Target="styles.xml"/>` +
			`<Relationship Id="rIdNumbering" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/numbering" Target="numbering.xml"/>` +
			`<Relationship Id="rIdSettings" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/settings" Target="settings.xml"/>` +
			strings.Join(w.rels, "") + `</Relationships>`,
		"word/settings.xml": `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` +
			`<w:settings xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:defaultTabStop w:val="720"/>` +
			`<w:compat><w:compatSetting w:name="compatibilityMode" w:uri="http://schemas.microsoft.com/office/word" w:val="15"/></w:compat></w:settings>`,
		"word/styles.xml":    stylesXML,
		"word/numbering.xml": numberingXML(w.numbers),
		"word/document.xml": `<?xml version="1.0" encoding="UTF-8" standalone="yes"?><w:document ` + docNS + `><w:body>` +
			w.body.String() +
			`<w:p/><w:sectPr><w:pgSz w:w="11906" w:h="16838"/><w:pgMar w:top="1134" w:right="1134" w:bottom="1134" w:left="1134" w:header="567" w:footer="567" w:gutter="0"/></w:sectPr>` +
			`</w:body></w:document>`,
	}
	order := []string{"[Content_Types].xml", "_rels/.rels", "docProps/core.xml", "docProps/app.xml",
		"word/document.xml", "word/_rels/document.xml.rels", "word/styles.xml", "word/numbering.xml", "word/settings.xml"}
	for _, name := range order {
		if err := put(name, parts[name]); err != nil {
			return nil, err
		}
	}
	for _, m := range w.media {
		f, err := zw.Create("word/media/" + m.name)
		if err != nil {
			return nil, err
		}
		if _, err := f.Write(m.data); err != nil {
			return nil, err
		}
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

const stylesXML = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` +
	`<w:styles xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main">` +
	`<w:docDefaults><w:rPrDefault><w:rPr><w:rFonts w:ascii="Calibri" w:hAnsi="Calibri" w:eastAsia="Calibri" w:cs="Calibri"/><w:sz w:val="22"/><w:szCs w:val="22"/><w:lang w:val="id-ID"/></w:rPr></w:rPrDefault>` +
	`<w:pPrDefault><w:pPr><w:spacing w:after="0" w:line="264" w:lineRule="auto"/></w:pPr></w:pPrDefault></w:docDefaults>` +
	`<w:style w:type="paragraph" w:default="1" w:styleId="Normal"><w:name w:val="Normal"/></w:style>` +
	`<w:style w:type="paragraph" w:styleId="Title"><w:name w:val="Title"/><w:basedOn w:val="Normal"/><w:pPr><w:spacing w:after="120"/></w:pPr><w:rPr><w:b/><w:sz w:val="36"/><w:color w:val="0F172A"/></w:rPr></w:style>` +
	`<w:style w:type="paragraph" w:styleId="Heading1"><w:name w:val="heading 1"/><w:basedOn w:val="Normal"/><w:pPr><w:keepNext/><w:spacing w:before="240" w:after="80"/><w:outlineLvl w:val="0"/></w:pPr><w:rPr><w:b/><w:sz w:val="26"/><w:color w:val="1E3A8A"/></w:rPr></w:style>` +
	`</w:styles>`

func numberingXML(extra []string) string {
	return `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` +
		`<w:numbering xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main">` +
		`<w:abstractNum w:abstractNumId="1"><w:multiLevelType w:val="singleLevel"/><w:lvl w:ilvl="0"><w:start w:val="1"/><w:numFmt w:val="bullet"/><w:lvlText w:val="•"/><w:lvlJc w:val="left"/><w:pPr><w:ind w:left="360" w:hanging="360"/></w:pPr></w:lvl></w:abstractNum>` +
		`<w:abstractNum w:abstractNumId="2"><w:multiLevelType w:val="singleLevel"/><w:lvl w:ilvl="0"><w:start w:val="1"/><w:numFmt w:val="decimal"/><w:lvlText w:val="%1."/><w:lvlJc w:val="left"/><w:pPr><w:ind w:left="360" w:hanging="360"/></w:pPr></w:lvl></w:abstractNum>` +
		`<w:num w:numId="1"><w:abstractNumId w:val="1"/></w:num><w:num w:numId="2"><w:abstractNumId w:val="2"/></w:num>` +
		strings.Join(extra, "") + `</w:numbering>`
}
