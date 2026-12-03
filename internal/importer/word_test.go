package importer

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"fmt"
	"strings"
	"testing"

	"nalar/internal/domain/question"
)

const testNS = `xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main" ` +
	`xmlns:m="http://schemas.openxmlformats.org/officeDocument/2006/math" ` +
	`xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships" ` +
	`xmlns:wp="http://schemas.openxmlformats.org/drawingml/2006/wordprocessingDrawing" ` +
	`xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" ` +
	`xmlns:pic="http://schemas.openxmlformats.org/drawingml/2006/picture"`

// testDocx membuat berkas .docx minimal dari isi <w:body>.
func testDocx(t *testing.T, body string, media map[string][]byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	write := func(name, content string) {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(content)); err != nil {
			t.Fatal(err)
		}
	}
	write("word/document.xml", `<?xml version="1.0" encoding="UTF-8"?><w:document `+testNS+`><w:body>`+body+`</w:body></w:document>`)
	rels := `<?xml version="1.0"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">`
	i := 0
	for name, data := range media {
		i++
		rels += fmt.Sprintf(`<Relationship Id="rIdImg%d" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/image" Target="media/%s"/>`, i, name)
		w, _ := zw.Create("word/media/" + name)
		_, _ = w.Write(data)
	}
	rels += `</Relationships>`
	write("word/_rels/document.xml.rels", rels)
	write("word/numbering.xml", `<?xml version="1.0"?><w:numbering `+testNS+`>`+
		`<w:abstractNum w:abstractNumId="1"><w:lvl w:ilvl="0"><w:numFmt w:val="bullet"/></w:lvl></w:abstractNum>`+
		`<w:abstractNum w:abstractNumId="2"><w:lvl w:ilvl="0"><w:numFmt w:val="decimal"/></w:lvl></w:abstractNum>`+
		`<w:num w:numId="5"><w:abstractNumId w:val="1"/></w:num><w:num w:numId="6"><w:abstractNumId w:val="2"/></w:num></w:numbering>`)
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// p membuat paragraf satu run.
func p(text string) string {
	return `<w:p><w:r><w:t xml:space="preserve">` + text + `</w:t></w:r></w:p>`
}

// row membuat baris tabel dua kolom.
func row(left, right string) string {
	return `<w:tr><w:tc>` + p(left) + `</w:tc><w:tc>` + right + `</w:tc></w:tr>`
}

func tbl(rows ...string) string { return `<w:tbl>` + strings.Join(rows, "") + `</w:tbl>` }

func one(t *testing.T, body string) StagedQuestion {
	t.Helper()
	s := ParseWord(testDocx(t, body, nil))
	if len(s.Errors) > 0 {
		t.Fatalf("galat berkas: %+v", s.Errors)
	}
	if len(s.Questions) != 1 {
		t.Fatalf("soal = %d, ingin 1", len(s.Questions))
	}
	return s.Questions[0]
}

func TestWordChoice(t *testing.T) {
	q := one(t, p("Petunjuk diabaikan")+tbl(
		row("Tipe", p("PG")),
		row("Kunci", p("b")),
		row("7.", p("Ibu kota Indonesia adalah ...")),
		row("A", p("Bandung")),
		row("B", p("Jakarta")),
		row("C", p("")),
	))
	if len(q.Errors) > 0 {
		t.Fatalf("galat: %+v", q.Errors)
	}
	if q.Number != 7 || q.Question.Type != question.TypeSingleChoice {
		t.Fatalf("nomor=%d tipe=%v", q.Number, q.Question.Type)
	}
	if len(q.Question.Payload.Options) != 2 || q.Question.AnswerKey.Choice != "B" {
		t.Fatalf("opsi=%d kunci=%q", len(q.Question.Payload.Options), q.Question.AnswerKey.Choice)
	}
}

func TestWordChoiceKeyMissing(t *testing.T) {
	q := one(t, tbl(
		row("Tipe", p("PG")),
		row("Kunci", p("F")),
		row("1.", p("Soal")),
		row("A", p("x")),
		row("B", p("y")),
	))
	if len(q.Errors) != 1 || !strings.Contains(q.Errors[0].Message, "huruf F tidak ada di opsi") || !strings.Contains(q.Errors[0].Where, "Kunci") {
		t.Fatalf("galat = %+v", q.Errors)
	}
}

func TestWordLegacyFormat(t *testing.T) {
	q := one(t, tbl(
		row("TS", p("JD")),
		row("KD", p("1.0.1")),
		row("KJ", p("A1-A2, B1-B2")),
		row("ABS", p("Y")),
		row("6.", p("Cocokkan")),
		row("A1", p("Eksekutif")),
		row("A2", p("Pelaksana")),
		row("B1", p("Legislatif")),
		row("B2", p("Pembuat UU")),
	))
	if len(q.Errors) > 0 {
		t.Fatalf("galat: %+v", q.Errors)
	}
	if len(q.Question.Payload.Pairs) != 2 || q.Question.Payload.Pairs[1].Right != "Pembuat UU" {
		t.Fatalf("pasangan = %+v", q.Question.Payload.Pairs)
	}
}

func TestWordMatchingMany(t *testing.T) {
	q := one(t, tbl(
		row("Tipe", p("JDX")),
		row("Kunci", p("1-b, 2-a")),
		row("3.", p("Jodohkan")),
		row("1", p("CPU")),
		row("2", p("RAM")),
		row("a", p("Memori")),
		row("b", p("Prosesor")),
		row("c", p("Monitor")),
		row("", p("Catu daya")),
	))
	if len(q.Errors) > 0 {
		t.Fatalf("galat: %+v", q.Errors)
	}
	if q.Question.Payload.Pairs[0].Right != "Prosesor" || len(q.Question.Payload.Distractors) != 2 {
		t.Fatalf("pasangan=%+v pengecoh=%v", q.Question.Payload.Pairs, q.Question.Payload.Distractors)
	}
}

func TestWordMatchingUnpairedLeft(t *testing.T) {
	q := one(t, tbl(
		row("Tipe", p("JD")),
		row("Kunci", p("1-a")),
		row("3.", p("Jodohkan")),
		row("1", p("CPU")),
		row("2", p("RAM")),
		row("a", p("Prosesor")),
	))
	if len(q.Errors) == 0 || !strings.Contains(q.Errors[0].Message, "item kiri 2 belum punya pasangan") {
		t.Fatalf("galat = %+v", q.Errors)
	}
}

func TestWordTrueFalseAndLegacyYN(t *testing.T) {
	q := one(t, tbl(
		row("Tipe", p("BNR")),
		row("Kunci", p("")),
		row("10.", p("Tentukan benar salah")),
		row("B", p("Air mendidih 100 C")),
		row("N", p("Matahari mengelilingi bumi")),
		row("", p("")),
		row("", p("")),
	))
	if len(q.Errors) > 0 {
		t.Fatalf("galat: %+v", q.Errors)
	}
	if got := q.Question.AnswerKey.Booleans; len(got) != 2 || !got[0] || got[1] {
		t.Fatalf("kunci = %v", got)
	}
}

func TestWordOrderingAndShortAnswer(t *testing.T) {
	s := ParseWord(testDocx(t, tbl(
		row("Tipe", p("URT")),
		row("Kunci", p("")),
		row("1.", p("Urutkan")),
		row("", p("Satu")),
		row("", p("Dua")),
	)+tbl(
		row("Tipe", p("SKT")),
		row("Kunci", p("1944; seribu sembilan ratus empat puluh empat")),
		row("2.", p("Tahun berdiri?")),
	), nil))
	if len(s.Questions) != 2 {
		t.Fatalf("soal = %d", len(s.Questions))
	}
	for _, q := range s.Questions {
		if len(q.Errors) > 0 {
			t.Fatalf("%s galat: %+v", q.Where, q.Errors)
		}
	}
	if got := s.Questions[0].Question.AnswerKey.Order; len(got) != 2 || got[0] != "Satu" {
		t.Fatalf("urutan = %v", got)
	}
	if got := s.Questions[1].Question.AnswerKey.Texts; len(got) != 2 {
		t.Fatalf("kunci SKT = %v", got)
	}
	if s.Questions[1].Where != "Tabel ke-2" {
		t.Fatalf("letak = %q", s.Questions[1].Where)
	}
}

func TestWordMatrixCategorizeCloze(t *testing.T) {
	s := ParseWord(testDocx(t, tbl(
		row("Tipe", p("MCK")),
		row("1.", p("Centang")),
		row("Kolom", p("Logam; Nonlogam")),
		row("a", p("Besi")),
		row("b", p("Oksigen")),
	)+tbl(
		row("Tipe", p("KLP")),
		row("2.", p("Kelompokkan")),
		row("Kelompok", p("Hewan; Tumbuhan")),
		row("a", p("Kucing")),
		row("b", p("Mawar")),
		row("a", p("Anjing")),
	)+tbl(
		row("Tipe", p("RPG")),
		row("3.", p("Ibu kota [[Indonesia]] adalah [[Jakarta]].")),
	)+tbl(
		row("Tipe", p("MTX")),
		row("4.", p("Isi tabel")),
		row("Kolom", p("Lambang; Nomor")),
		row("Natrium", p("Na; 11")),
	), nil))
	for _, q := range s.Questions {
		if len(q.Errors) > 0 {
			t.Fatalf("%s galat: %+v", q.Where, q.Errors)
		}
	}
	if got := s.Questions[0].Question.AnswerKey.Checks; len(got) != 4 || !got[0] || got[1] || got[2] || !got[3] {
		t.Fatalf("centang = %v", got)
	}
	cats := s.Questions[1].Question.Payload.Categories
	if len(cats) != 2 || len(cats[0].Items) != 2 || s.Questions[1].Question.AnswerKey.Groups[2] != "Tumbuhan" {
		t.Fatalf("kelompok = %+v kunci=%v", cats, s.Questions[1].Question.AnswerKey.Groups)
	}
	cz := s.Questions[2].Question
	if cz.Payload.ClozeText != "Ibu kota {{1}} adalah {{2}}." || cz.AnswerKey.Blanks[1] != "Jakarta" {
		t.Fatalf("rumpang = %q %v", cz.Payload.ClozeText, cz.AnswerKey.Blanks)
	}
	if got := s.Questions[3].Question.AnswerKey.Cells; len(got) != 2 || got[1] != "11" {
		t.Fatalf("sel = %v", got)
	}
}

func TestWordFormattingAndList(t *testing.T) {
	stem := `<w:p><w:r><w:rPr><w:b/></w:rPr><w:t>Tebal</w:t></w:r><w:r><w:rPr><w:b/></w:rPr><w:t xml:space="preserve"> sekali</w:t></w:r>` +
		`<w:r><w:t xml:space="preserve"> dan H</w:t></w:r><w:r><w:rPr><w:vertAlign w:val="subscript"/></w:rPr><w:t>2</w:t></w:r><w:r><w:t>O</w:t></w:r></w:p>` +
		`<w:p><w:pPr><w:numPr><w:ilvl w:val="0"/><w:numId w:val="5"/></w:numPr></w:pPr><w:r><w:t>poin satu</w:t></w:r></w:p>` +
		`<w:p><w:pPr><w:numPr><w:ilvl w:val="0"/><w:numId w:val="5"/></w:numPr></w:pPr><w:r><w:t>poin dua</w:t></w:r></w:p>`
	q := one(t, tbl(
		row("Tipe", p("ESY")),
		row("Kunci", p("Rujukan &amp; jawaban")),
		row("1.", stem),
	))
	want := `<p><b>Tebal sekali</b> dan H<sub>2</sub>O</p><ul><li>poin satu</li><li>poin dua</li></ul>`
	if q.Question.Payload.Text != want {
		t.Fatalf("html =\n%s\ningin\n%s", q.Question.Payload.Text, want)
	}
	if q.Question.AnswerKey.Reference != "Rujukan &amp; jawaban" {
		t.Fatalf("rujukan = %q", q.Question.AnswerKey.Reference)
	}
}

func TestWordImages(t *testing.T) {
	img := `<w:p><w:r><w:t xml:space="preserve">Lihat </w:t></w:r><w:r><w:drawing><wp:inline><wp:extent cx="952500" cy="952500"/>` +
		`<a:graphic><a:graphicData><pic:pic><pic:blipFill><a:blip r:embed="rIdImg1"/></pic:blipFill></pic:pic></a:graphicData></a:graphic></wp:inline></w:drawing></w:r></w:p>`
	floating := `<w:p><w:r><w:drawing><wp:anchor><a:graphic/></wp:anchor></w:drawing></w:r></w:p>`
	s := ParseWord(testDocx(t, tbl(
		row("Tipe", p("PG")),
		row("Kunci", p("A")),
		row("1.", img),
		row("A", p("Ya")),
		row("B", floating),
	), map[string][]byte{"gambar.png": []byte("png")}))
	q := s.Questions[0]
	if len(s.Images) != 1 || s.Images[0].Mime != "image/png" {
		t.Fatalf("gambar = %+v", s.Images)
	}
	if !strings.Contains(q.Question.Payload.Text, `<img data-word-img="0" alt="" width="100">`) {
		t.Fatalf("html = %q", q.Question.Payload.Text)
	}
	if len(q.Errors) == 0 || !strings.Contains(q.Errors[0].Message, "mengambang") || !strings.Contains(q.Errors[0].Where, "baris 5") {
		t.Fatalf("galat = %+v", q.Errors)
	}
}

func TestWordMath(t *testing.T) {
	math := `<w:p><w:r><w:t xml:space="preserve">Hitung </w:t></w:r><m:oMath>` +
		`<m:f><m:num><m:r><m:t>1</m:t></m:r></m:num><m:den><m:r><m:t>2</m:t></m:r></m:den></m:f>` +
		`<m:r><m:t>+</m:t></m:r>` +
		`<m:sSup><m:e><m:r><m:t>x</m:t></m:r></m:e><m:sup><m:r><m:t>2</m:t></m:r></m:sup></m:sSup>` +
		`<m:r><m:t>+</m:t></m:r>` +
		`<m:rad><m:radPr><m:degHide m:val="1"/></m:radPr><m:deg/><m:e><m:r><m:t>α</m:t></m:r></m:e></m:rad>` +
		`<m:nary><m:naryPr><m:chr m:val="∑"/></m:naryPr><m:sub><m:r><m:t>i=1</m:t></m:r></m:sub><m:sup><m:r><m:t>n</m:t></m:r></m:sup><m:e><m:r><m:t>i</m:t></m:r></m:e></m:nary>` +
		`</m:oMath></w:p>`
	q := one(t, tbl(row("Tipe", p("ESY")), row("1.", math)))
	want := `Hitung \(\frac{1}{2}+x^{2}+\sqrt{\alpha}\sum_{i=1}^{n} i\)`
	if q.Question.Payload.Text != want {
		t.Fatalf("latex =\n%s\ningin\n%s", q.Question.Payload.Text, want)
	}
}

func TestOMMLStructures(t *testing.T) {
	cases := []struct{ name, xml, want string }{
		{"kurung matriks", `<m:d><m:e><m:m><m:mr><m:e><m:r><m:t>a</m:t></m:r></m:e><m:e><m:r><m:t>b</m:t></m:r></m:e></m:mr><m:mr><m:e><m:r><m:t>c</m:t></m:r></m:e><m:e><m:r><m:t>d</m:t></m:r></m:e></m:mr></m:m></m:e></m:d>`, `\begin{pmatrix}a & b \\ c & d\end{pmatrix}`},
		{"limit", `<m:func><m:fName><m:limLow><m:e><m:r><m:t>lim</m:t></m:r></m:e><m:lim><m:r><m:t>x→0</m:t></m:r></m:lim></m:limLow></m:fName><m:e><m:r><m:t>x</m:t></m:r></m:e></m:func>`, `\lim_{x\to 0} x`},
		{"sin", `<m:func><m:fName><m:r><m:t>sin</m:t></m:r></m:fName><m:e><m:r><m:t>θ</m:t></m:r></m:e></m:func>`, `\sin \theta`},
		{"vektor", `<m:acc><m:accPr><m:chr m:val="⃗"/></m:accPr><m:e><m:r><m:t>v</m:t></m:r></m:e></m:acc>`, `\vec{v}`},
		{"kurung kurawal", `<m:d><m:dPr><m:begChr m:val="{"/><m:endChr m:val=""/></m:dPr><m:e><m:r><m:t>x</m:t></m:r></m:e></m:d>`, `\left\{x\right.`},
		{"akar pangkat", `<m:rad><m:deg><m:r><m:t>3</m:t></m:r></m:deg><m:e><m:r><m:t>8</m:t></m:r></m:e></m:rad>`, `\sqrt[3]{8}`},
		{"derajat", `<m:r><m:t>30°×2</m:t></m:r>`, `30^{\circ}\times 2`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var n xnode
			doc := `<m:oMath ` + testNS + `>` + tc.xml + `</m:oMath>`
			if err := xmlUnmarshal([]byte(doc), &n); err != nil {
				t.Fatal(err)
			}
			got, un := ommlToLatex(&n)
			if got != tc.want || len(un) > 0 {
				t.Fatalf("latex = %q (unsupported %v), ingin %q", got, un, tc.want)
			}
		})
	}
}

func TestWordErrors(t *testing.T) {
	s := ParseWord(testDocx(t, tbl(
		row("Tipe", p("XYZ")),
		row("1.", p("Soal")),
	)+tbl(
		row("Tipe", p("PG")),
		row("1.", p("Soal kedua bernomor sama")),
		row("A", p("a")),
		row("B", p("b")),
		row("Kunci", p("A")),
	)+tbl(
		row("Bukan", p("tabel soal")),
	), nil))
	if len(s.Questions) != 2 {
		t.Fatalf("soal = %d (tabel bukan soal harus dilewati)", len(s.Questions))
	}
	if !strings.Contains(s.Questions[0].Errors[0].Message, `kode tipe "XYZ" tidak dikenal`) {
		t.Fatalf("galat 1 = %+v", s.Questions[0].Errors)
	}
	if len(s.Questions[1].Errors) != 1 || !strings.Contains(s.Questions[1].Errors[0].Message, "nomor 1 sudah dipakai") {
		t.Fatalf("galat 2 = %+v", s.Questions[1].Errors)
	}
}

func TestWordNoTablesFallsBackToMarkers(t *testing.T) {
	s := ParseWord(testDocx(t, p("S: 1 PG")+p("Soal?")+p("A:) Ya")+p("B:) Tidak")+p("JAWAB: A"), nil))
	if len(s.Questions) != 1 || s.Questions[0].Question.AnswerKey.Choice != "A" {
		t.Fatalf("hasil = %+v", s)
	}
}

func TestWordListeningWithoutAudioIsWarning(t *testing.T) {
	q := one(t, tbl(
		row("Tipe", p("LST")),
		row("Kunci", p("A")),
		row("1.", p("Dengarkan")),
		row("A", p("a")),
		row("B", p("b")),
	))
	if len(q.Errors) > 0 || len(q.Warnings) == 0 {
		t.Fatalf("galat=%+v pengingat=%+v", q.Errors, q.Warnings)
	}
}

func xmlUnmarshal(b []byte, v any) error { return xml.Unmarshal(b, v) }
