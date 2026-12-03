package importer

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
	"path"
	"strings"
)

// docxDocument adalah akar document.xml.
type docxDocument struct {
	XMLName xml.Name `xml:"document"`
	Body    docxBody `xml:"body"`
}

// docxBody berisi paragraf dan tabel.
type docxBody struct {
	Paragraphs []docxParagraph `xml:"p"`
	Tables     []docxTable     `xml:"tbl"`
}

// docxParagraph adalah satu paragraf.
type docxParagraph struct {
	Runs []docxRun `xml:"r"`
}

// docxRun adalah potongan teks dalam paragraf.
type docxRun struct {
	Text string `xml:"t"`
	Tab  string `xml:"tab"`
	Br   string `xml:"br"`
}

// docxTable adalah tabel Word.
type docxTable struct {
	Rows []docxTableRow `xml:"tr"`
}

// docxTableRow adalah baris tabel.
type docxTableRow struct {
	Cells []docxTableCell `xml:"tc"`
}

// docxTableCell adalah sel tabel.
type docxTableCell struct {
	Paragraphs []docxParagraph `xml:"p"`
}

// ParseDocx membaca berkas .docx menjadi daftar soal.
//
// Teks diambil dari paragraf dan tabel, lalu diproses dengan parser teks yang
// sama seperti paste. Gambar di dalam dokumen tidak diimpor otomatis; pengguna
// mengisi ID media lewat penanda IMG:.
func ParseDocx(data []byte) Result {
	text, err := docxText(data)
	if err != nil {
		return Result{Errors: []Error{{Line: 0, Message: err.Error()}}}
	}
	return Parse(text)
}

// docxText mengekstrak teks dari document.xml.
func docxText(data []byte) (string, error) {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return "", fmt.Errorf("berkas bukan .docx yang valid")
	}
	var docFile *zip.File
	for _, f := range zr.File {
		if path.Clean(f.Name) == "word/document.xml" {
			docFile = f
			break
		}
	}
	if docFile == nil {
		return "", fmt.Errorf("berkas .docx tidak berisi word/document.xml")
	}
	rc, err := docFile.Open()
	if err != nil {
		return "", fmt.Errorf("gagal membuka document.xml: %w", err)
	}
	defer func() { _ = rc.Close() }()
	raw, err := io.ReadAll(io.LimitReader(rc, maxDocxPart+1))
	if err != nil {
		return "", fmt.Errorf("gagal membaca document.xml: %w", err)
	}
	if len(raw) > maxDocxPart {
		return "", fmt.Errorf("document.xml terlalu besar")
	}
	var doc docxDocument
	if err := xml.Unmarshal(raw, &doc); err != nil {
		return "", fmt.Errorf("document.xml tidak dapat dibaca: %w", err)
	}
	var sb strings.Builder
	for _, p := range doc.Body.Paragraphs {
		sb.WriteString(paragraphText(p))
		sb.WriteString("\n")
	}
	for _, tbl := range doc.Body.Tables {
		for _, row := range tbl.Rows {
			cells := make([]string, 0, len(row.Cells))
			for _, cell := range row.Cells {
				var parts []string
				for _, p := range cell.Paragraphs {
					parts = append(parts, paragraphText(p))
				}
				cells = append(cells, strings.TrimSpace(strings.Join(parts, " ")))
			}
			sb.WriteString(strings.Join(cells, " | "))
			sb.WriteString("\n")
		}
	}
	return sb.String(), nil
}

// paragraphText menggabungkan teks satu paragraf.
func paragraphText(p docxParagraph) string {
	var sb strings.Builder
	for _, r := range p.Runs {
		if r.Tab != "" {
			sb.WriteString("\t")
		}
		if r.Br != "" {
			sb.WriteString("\n")
		}
		sb.WriteString(r.Text)
	}
	return sb.String()
}
