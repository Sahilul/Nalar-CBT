// Package excel menyediakan helper bersama untuk template, import, dan export
// Excel berbasis excelize. Dipakai oleh modul pengguna, peserta, mapel, dan
// anggota group agar format file konsisten.
package excel

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/xuri/excelize/v2"
)

// Column mendefinisikan satu kolom pada template/import.
type Column struct {
	// Key adalah nama kolom internal (dipakai di Row.Values).
	Key string
	// Header adalah teks judul kolom di baris pertama.
	Header string
	// Width adalah lebar kolom (default 20 bila 0).
	Width float64
	// Required menandai kolom wajib; baris tanpa nilai akan dilaporkan.
	Required bool
	// Example adalah contoh nilai pada baris kedua template.
	Example string
}

// Row adalah satu baris data hasil import.
type Row struct {
	// Number adalah nomor baris di file Excel (1-based, termasuk header).
	Number int
	// Values memetakan Key kolom ke nilai sel yang sudah di-trim.
	Values map[string]string
}

// Get mengambil nilai kolom berdasarkan Key.
func (r Row) Get(key string) string { return r.Values[key] }

// RowError adalah kesalahan pada satu baris.
type RowError struct {
	Row     int
	Message string
}

// Report merangkum hasil import.
type Report struct {
	Rows   []Row
	Errors []RowError
}

// Template membuat file Excel template dengan header dan baris contoh.
func Template(sheet string, cols []Column) ([]byte, error) {
	if sheet == "" {
		sheet = "Sheet1"
	}
	f := excelize.NewFile()
	defer func() { _ = f.Close() }()
	if err := f.SetSheetName("Sheet1", sheet); err != nil {
		return nil, err
	}
	headerStyle, err := f.NewStyle(&excelize.Style{
		Font: &excelize.Font{Bold: true},
		Fill: excelize.Fill{Type: "pattern", Pattern: 1, Color: []string{"E2E8F0"}},
	})
	if err != nil {
		return nil, err
	}
	for i, c := range cols {
		cell, err := excelize.CoordinatesToCellName(i+1, 1)
		if err != nil {
			return nil, err
		}
		if err := f.SetCellValue(sheet, cell, c.Header); err != nil {
			return nil, err
		}
		width := c.Width
		if width <= 0 {
			width = 20
		}
		colName, err := excelize.ColumnNumberToName(i + 1)
		if err != nil {
			return nil, err
		}
		if err := f.SetColWidth(sheet, colName, colName, width); err != nil {
			return nil, err
		}
		if c.Example != "" {
			exCell, err := excelize.CoordinatesToCellName(i+1, 2)
			if err != nil {
				return nil, err
			}
			if err := f.SetCellValue(sheet, exCell, c.Example); err != nil {
				return nil, err
			}
		}
	}
	if err := f.SetCellStyle(sheet, "A1", "A1", headerStyle); err != nil {
		return nil, err
	}
	last, err := excelize.ColumnNumberToName(len(cols))
	if err != nil {
		return nil, err
	}
	if err := f.SetCellStyle(sheet, "A1", last+"1", headerStyle); err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	if err := f.Write(&buf); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// isExampleRow melaporkan apakah baris sama dengan baris contoh template:
// setiap kolom yang punya Example berisi nilai contoh itu (tanpa membedakan
// huruf besar/kecil). Kolom tanpa Example tidak ikut dibandingkan, jadi baris
// contoh dari templat lama (yang masih memuat contoh password) tetap dikenali.
func isExampleRow(values map[string]string, cols []Column) bool {
	n := 0
	for _, c := range cols {
		if c.Example == "" {
			continue
		}
		if !strings.EqualFold(values[c.Key], c.Example) {
			return false
		}
		n++
	}
	return n > 0
}

// Parse membaca file Excel dan memetakan kolom sesuai urutan cols.
// Baris kosong dan baris contoh template (lihat isExampleRow) dilewati.
func Parse(r io.Reader, cols []Column) (*Report, error) {
	f, err := excelize.OpenReader(r)
	if err != nil {
		return nil, fmt.Errorf("file excel tidak valid: %w", err)
	}
	defer func() { _ = f.Close() }()
	sheets := f.GetSheetList()
	if len(sheets) == 0 {
		return nil, errors.New("sheet kosong")
	}
	all, err := f.GetRows(sheets[0])
	if err != nil {
		return nil, err
	}
	rep := &Report{}
	for i, raw := range all {
		if i == 0 {
			continue // header
		}
		values := make(map[string]string, len(cols))
		empty := true
		for j, c := range cols {
			v := ""
			if j < len(raw) {
				v = strings.TrimSpace(raw[j])
			}
			values[c.Key] = v
			if v != "" {
				empty = false
			}
		}
		if empty || isExampleRow(values, cols) {
			continue
		}
		row := Row{Number: i + 1, Values: values}
		missing := make([]string, 0, len(cols))
		for _, c := range cols {
			if c.Required && values[c.Key] == "" {
				missing = append(missing, c.Header)
			}
		}
		if len(missing) > 0 {
			rep.Errors = append(rep.Errors, RowError{
				Row:     row.Number,
				Message: "kolom wajib kosong: " + strings.Join(missing, ", "),
			})
			continue
		}
		rep.Rows = append(rep.Rows, row)
	}
	return rep, nil
}

// ParseBytes adalah varian Parse untuk []byte.
func ParseBytes(data []byte, cols []Column) (*Report, error) {
	return Parse(bytes.NewReader(data), cols)
}

// Export membuat file Excel dari header dan baris data.
func Export(sheet string, headers []string, rows [][]string) ([]byte, error) {
	if sheet == "" {
		sheet = "Sheet1"
	}
	f := excelize.NewFile()
	defer func() { _ = f.Close() }()
	if err := f.SetSheetName("Sheet1", sheet); err != nil {
		return nil, err
	}
	headerStyle, err := f.NewStyle(&excelize.Style{
		Font: &excelize.Font{Bold: true},
		Fill: excelize.Fill{Type: "pattern", Pattern: 1, Color: []string{"E2E8F0"}},
	})
	if err != nil {
		return nil, err
	}
	for i, h := range headers {
		cell, err := excelize.CoordinatesToCellName(i+1, 1)
		if err != nil {
			return nil, err
		}
		if err := f.SetCellValue(sheet, cell, h); err != nil {
			return nil, err
		}
		colName, err := excelize.ColumnNumberToName(i + 1)
		if err != nil {
			return nil, err
		}
		if err := f.SetColWidth(sheet, colName, colName, 22); err != nil {
			return nil, err
		}
	}
	if len(headers) > 0 {
		last, err := excelize.ColumnNumberToName(len(headers))
		if err != nil {
			return nil, err
		}
		if err := f.SetCellStyle(sheet, "A1", last+"1", headerStyle); err != nil {
			return nil, err
		}
	}
	for i, row := range rows {
		for j, v := range row {
			cell, err := excelize.CoordinatesToCellName(j+1, i+2)
			if err != nil {
				return nil, err
			}
			if err := f.SetCellValue(sheet, cell, v); err != nil {
				return nil, err
			}
		}
	}
	var buf bytes.Buffer
	if err := f.Write(&buf); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
