package importer

import (
	"archive/zip"
	"bytes"
	"strings"
	"testing"

	"nalar/internal/domain/question"
)

// buildDocx membuat berkas .docx minimal dari daftar paragraf.
func buildDocx(t *testing.T, paragraphs []string) []byte {
	t.Helper()
	var body strings.Builder
	for _, p := range paragraphs {
		body.WriteString(`<w:p><w:r><w:t xml:space="preserve">`)
		body.WriteString(xmlEscape(p))
		body.WriteString(`</w:t></w:r></w:p>`)
	}
	doc := `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main">
<w:body>` + body.String() + `</w:body></w:document>`

	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	w, err := zw.Create("word/document.xml")
	if err != nil {
		t.Fatalf("zip: %v", err)
	}
	if _, err := w.Write([]byte(doc)); err != nil {
		t.Fatalf("tulis: %v", err)
	}
	if err := zw.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}
	return buf.Bytes()
}

// xmlEscape meng-escape karakter khusus XML.
func xmlEscape(s string) string {
	r := strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;")
	return r.Replace(s)
}

func TestParseDocxSingleChoice(t *testing.T) {
	data := buildDocx(t, []string{
		"S: 1 PG",
		"Ibu kota Indonesia adalah ...",
		"A:) Jakarta",
		"B:) Bandung",
		"JAWAB: A",
	})
	res := ParseDocx(data)
	if len(res.Errors) > 0 {
		t.Fatalf("error: %v", res.Errors)
	}
	if len(res.Questions) != 1 {
		t.Fatalf("soal = %d", len(res.Questions))
	}
	q := res.Questions[0]
	if q.Type != question.TypeSingleChoice || q.AnswerKey.Choice != "A" {
		t.Fatalf("tipe=%v kunci=%q", q.Type, q.AnswerKey.Choice)
	}
	if len(q.Payload.Options) != 2 {
		t.Fatalf("opsi = %d", len(q.Payload.Options))
	}
}

func TestParseDocxMultipleBlocks(t *testing.T) {
	data := buildDocx(t, []string{
		"S: 1 PG",
		"Soal satu.",
		"A:) Satu",
		"B:) Dua",
		"JAWAB: A",
		"S: 2 SKT",
		"Lambang natrium?",
		"JAWAB:",
		"Na",
	})
	res := ParseDocx(data)
	if len(res.Errors) > 0 {
		t.Fatalf("error: %v", res.Errors)
	}
	if len(res.Questions) != 2 {
		t.Fatalf("soal = %d", len(res.Questions))
	}
}

func TestParseDocxInvalidFile(t *testing.T) {
	res := ParseDocx([]byte("bukan docx"))
	if len(res.Errors) == 0 {
		t.Fatal("harus ada error berkas")
	}
}

func TestParseDocxMissingDocument(t *testing.T) {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	if _, err := zw.Create("word/other.xml"); err != nil {
		t.Fatalf("zip: %v", err)
	}
	if err := zw.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}
	res := ParseDocx(buf.Bytes())
	if len(res.Errors) == 0 {
		t.Fatal("harus ada error document.xml")
	}
	if !strings.Contains(res.Errors[0].Message, "document.xml") {
		t.Fatalf("pesan = %q", res.Errors[0].Message)
	}
}
